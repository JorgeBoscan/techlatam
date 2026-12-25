"use client";

import { hashKey, type QueryClient, type QueryKey, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useEffect, useMemo, useState } from "react";

import { clearProfileDraft, dropLegacyDraft } from "@/app/[locale]/(app)/profile/profile-form-state";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import { ApiError, isMockMode, sentWithCurrentToken } from "@/lib/api-client";
import { endHostedSession } from "@/lib/auth/after-logout";
import { logoutUrl, readAuthConfig } from "@/lib/auth/config";
import { clearPending } from "@/lib/auth/pending";
import { clear, followOtherTabs, recoverFromUnauthorized, restore, setOnSessionLost } from "@/lib/auth/session-tokens";
import { keys } from "@/lib/queries/keys";
import { useSession as useSessionQuery } from "@/lib/queries/me";

import { PausedBanner } from "./paused-notice";
import { type AppSession, SessionContext, type SessionContextValue } from "./session-context";
import { SuspendedNotice } from "./suspended-notice";
import { WaitlistNotice } from "./waitlist-notice";

/** TanStack's own default (3 retries) for the session query's server and network errors. */
const MAX_SESSION_RETRIES = 3;

/**
 * The session is gone: end the hosted one too (otherwise its cookie signs the same account straight back in), and land
 * on sign-in, returning here afterwards. Not when already there: that would loop.
 */
function redirectToSignIn(locale: Locale): void {
  if (onSignInPage(locale)) return;
  const { pathname, search } = window.location;
  endHostedSession(locale, "sign-in", pathname + search);
}

function onSignInPage(locale: Locale): boolean {
  return window.location.pathname.startsWith(`${localePath(locale)}/sign-in`);
}

/**
 * Forgets the session here, then (real mode) ends it at the hosted sign-in too. The cache (none on a public page) and
 * the profile draft are
 * cleared first: the next person using this browser must not see the previous user's cached list (data-model.md,
 * T059) or their unsaved profile.
 */
export function signOutOf(queryClient: QueryClient | undefined, locale: Locale): void {
  queryClient?.clear();
  clear();
  clearPending();
  // The profile draft is the user's unsaved profile: the next person on this tab must not find it either.
  clearProfileDraft();
  const config = isMockMode() ? undefined : readAuthConfig();
  window.location.href = config === undefined ? localePath(locale) : logoutUrl(config);
}

function isUnauthorized(error: unknown): boolean {
  return error instanceof ApiError && error.status === 401;
}

/** 403 `account_suspended`: the account is banned (v0-25). The server answers it on every route. */
function isSuspended(error: unknown): boolean {
  return error instanceof ApiError && error.status === 403 && error.code === "account_suspended";
}

/**
 * 403 `waitlisted` or `account_inactive` from a route other than the session read: the account's status changed after
 * the session was cached (waitlisted, or paused in another tab or on another device), so the session is read again. On
 * the session read itself `account_inactive` is the answer already, and reading again would ask for it forever.
 */
function isStatusRefusal(error: unknown, fromSession: boolean): boolean {
  if (!(error instanceof ApiError) || error.status !== 403) return false;
  return error.code === "waitlisted" || (error.code === "account_inactive" && !fromSession);
}

/**
 * A banned account: forget this browser's sign-in (tokens, the profile draft, and every cached answer but the session
 * itself, which is what shows the notice), then end the hosted session too and land on the suspended page. The notice
 * stays on screen for the instant before the browser leaves.
 */
function forgetSuspendedAccount(queryClient: QueryClient, locale: Locale): void {
  const keep = hashKey(keys.me.session());
  queryClient.removeQueries({ predicate: (query) => hashKey(query.queryKey) !== keep });
  clear();
  clearProfileDraft();
  endHostedSession(locale, "account-suspended");
}

/**
 * Real mode only. Before the first `GET /v1/me`, a stored refresh token is turned into an ID token (`restore`), so
 * that call carries it; the returned flag says that has finished. Any 401 afterwards, from a query or a mutation,
 * means the token is no longer accepted: forget it and go to sign-in; a 403 `waitlisted`, `account_inactive` or `account_suspended` re-reads
 * the session. A refresh that fails does the same.
 */
function useRestoredSession(locale: Locale): boolean {
  const queryClient = useQueryClient();
  const [ready, setReady] = useState(isMockMode());

  useEffect(() => {
    if (isMockMode()) return;
    // A route other than GET /v1/me refusing with 403 `waitlisted` means the account was waitlisted after the session
    // was cached: read the status again, and the notice replaces the app.
    // The same for `account_suspended`, except when the session read itself is what was refused: that error is already
    // the answer, and reading again would ask for it forever.
    // A 401 signs out only if the request carried the token in use and the stored one is the one this tab used; a newer
    // one another tab stored is adopted and a query (GET) is asked once more (`retry`), never signed out (FR-012). Its
    // own 401 then signs out as usual. A 401 to a request sent with an older token (this tab has taken up a newer one
    // since) says nothing about the token in use: only the read is asked again, and that 401 decides.
    const react = (error: unknown, fromSession: boolean, retry?: () => void): void => {
      if (isUnauthorized(error) && !sentWithCurrentToken(error as ApiError)) {
        retry?.();
      } else if (isUnauthorized(error)) {
        void recoverFromUnauthorized().then((adopted) => {
          if (adopted) retry?.();
        });
      } else if ((isSuspended(error) && !fromSession) || isStatusRefusal(error, fromSession)) {
        void queryClient.invalidateQueries({ queryKey: keys.me.session() });
      }
    };
    setOnSessionLost(() => {
      redirectToSignIn(locale);
    });
    // The refresh token is shared by every tab (v0-29): when another tab signs out, this one follows.
    const stopFollowing = followOtherTabs();
    const stopQueries = queryClient.getQueryCache().subscribe((event) => {
      if (event.type === "updated" && event.action.type === "error") {
        const { query } = event;
        const error: unknown = event.action.error;
        // Only a read is asked again; a cached query of any other method is never sent twice. So a late stale-token 401
        // on such a query (one sent with the old token, answered after the hand-over) leaves it in error until its next
        // refetch (a focus, a remount or an invalidation); session-provider.test.tsx pins it (`query?.isError`).
        const replay =
          error instanceof ApiError && error.sent?.method === "GET"
            ? () => {
                void query.fetch().catch(() => undefined);
              }
            : undefined;
        react(error, hashKey(query.queryKey as QueryKey) === hashKey(keys.me.session()), replay);
      }
    });
    const stopMutations = queryClient.getMutationCache().subscribe((event) => {
      // Adopted, never replayed: its error has reached the screen, and a replay that then succeeded in the background
      // would apply the action twice once the person tries again. It fails as it does today; the next call is signed in.
      if (event.type === "updated" && event.action.type === "error") react(event.action.error, false);
    });
    void restore().then(() => {
      setReady(true);
    });
    return () => {
      setOnSessionLost(undefined);
      stopFollowing();
      stopQueries();
      stopMutations();
    };
  }, [queryClient, locale]);

  return ready;
}

function retryUnlessClientError(failureCount: number, error: Error): boolean {
  const clientError = error instanceof ApiError && error.status >= 400 && error.status < 500;
  return !clientError && failureCount < MAX_SESSION_RETRIES;
}

interface ProviderProps {
  readonly locale: Locale;
  /** True when a `<main>` already surrounds the provider (the sign-in page). Only the waitlist notice cares. */
  readonly insideMain?: boolean;
  readonly children: ReactNode;
}

/** Once the session query may run: resolves `GET /v1/me`, and shows the waitlist instead of the app for a waitlisted account. */
function ResolvedSessionProvider({ locale, insideMain = false, children }: ProviderProps): React.ReactElement {
  const queryClient = useQueryClient();
  // A 4xx here is an answer ("not signed in", "waitlisted"), not a hiccup: retrying it would hold the page blank for
  // several seconds before the sign-in redirect. Set before the query starts, real mode only; the e2e build of the
  // stand-in (in memory, nothing to retry) never retries, so the suspended notice does not wait for three retries.
  useState(() => {
    if (!isMockMode()) queryClient.setQueryDefaults(keys.me.session(), { retry: retryUnlessClientError });
    else if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD === "1")
      queryClient.setQueryDefaults(keys.me.session(), { retry: false });
  });
  const query = useSessionQuery();
  // An older build kept the profile draft in localStorage, readable by every tab and later visit: remove it at start.
  useEffect(dropLegacyDraft, []);

  const value = useMemo<SessionContextValue>(() => {
    const session: AppSession | undefined = query.data
      ? {
          identity: { id: query.data.id, email: query.data.email, name: query.data.display_name },
          role: query.data.role,
        }
      : undefined;
    // A refused session (real mode, off the sign-in page) is already on its way to the hosted sign-out (`react`).
    // The signed-in shell's own guard on a 401 would replace that navigation with a plain redirect to sign-in, which
    // leaves the hosted session open, so until the browser leaves the context stays "loading", with no error.
    const leaving = !isMockMode() && isUnauthorized(query.error) && !onSignInPage(locale);
    return {
      session,
      isLoading: query.isLoading || leaving,
      error: query.error instanceof ApiError && !leaving ? query.error : undefined,
      signOut: () => {
        signOutOf(queryClient, locale);
      },
    };
  }, [query.data, query.isLoading, query.error, queryClient, locale]);

  const suspended = isSuspended(query.error);
  useEffect(() => {
    if (suspended) forgetSuspendedAccount(queryClient, locale);
  }, [suspended, queryClient, locale]);

  // A paused account keeps the app, under a banner with Resume; the pages the server refuses it show their own notice
  // (`PausedGate`, inside the shell). The sign-in page has no banner: signing in never resumes. The children keep their
  // place in the tree either way, so pausing or resuming never remounts the page.
  const paused = query.data?.status === "paused" && !insideMain;
  let body: ReactNode = (
    <>
      {paused ? <PausedBanner locale={locale} /> : null}
      {children}
    </>
  );
  if (query.data?.status === "waitlist") {
    body = (
      <WaitlistNotice
        locale={locale}
        email={query.data.email}
        position={query.data.waitlist_position}
        onSignOut={value.signOut}
        insideMain={insideMain}
      />
    );
  }
  // A banned account shows the notice and nothing else, whatever else the session says.
  if (suspended) body = <SuspendedNotice locale={locale} insideMain={insideMain} />;
  return <SessionContext.Provider value={value}>{body}</SessionContext.Provider>;
}

export function SessionProvider(props: ProviderProps): React.ReactElement {
  const ready = useRestoredSession(props.locale);
  const queryClient = useQueryClient();
  const pending = useMemo<SessionContextValue>(
    () => ({
      session: undefined,
      isLoading: true,
      error: undefined,
      signOut: () => {
        signOutOf(queryClient, props.locale);
      },
    }),
    [queryClient, props.locale],
  );

  if (!ready) {
    return <SessionContext.Provider value={pending}>{props.children}</SessionContext.Provider>;
  }
  return <ResolvedSessionProvider {...props} />;
}

// The context itself lives in session-context.ts (no token or API code); it is re-exported so app pages keep their imports.
export {
  type AppSession,
  type Identity,
  SessionContext,
  type SessionContextValue,
  useAppSession,
} from "./session-context";

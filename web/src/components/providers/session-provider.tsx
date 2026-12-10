"use client";

import { hashKey, type QueryClient, type QueryKey, useQueryClient } from "@tanstack/react-query";
import { createContext, type ReactNode, useContext, useEffect, useMemo, useState } from "react";

import { clearProfileDraft, dropLegacyDraft } from "@/app/[locale]/(app)/profile/profile-form-state";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import { ApiError, isMockMode } from "@/lib/api-client";
import { endHostedSession } from "@/lib/auth/after-logout";
import { logoutUrl, readAuthConfig } from "@/lib/auth/config";
import { clearPending } from "@/lib/auth/pending";
import { clear, followOtherTabs, restore, setOnSessionLost } from "@/lib/auth/session-tokens";
import { keys } from "@/lib/queries/keys";
import { useSession as useSessionQuery } from "@/lib/queries/me";
import type { components } from "@/types/api";

import { SuspendedNotice } from "./suspended-notice";
import { WaitlistNotice } from "./waitlist-notice";

type Role = components["schemas"]["Session"]["role"];

/** Identity plus role and nothing else (data-model.md: Session). */
export interface Identity {
  readonly id: string;
  readonly email: string;
  /** Set only on a public page while the session is verified from the display hint (the email is not known yet). */
  readonly initial?: string | undefined;
}

/**
 * The shape every signed-in component may read (T059). Deliberately
 * thinner than the API contract's `Session` (which also carries
 * `locale`/`theme`/`onboarding` for the WPs that own those screens,
 * via `useSession` in `@/lib/queries/me`) — every field added here is a
 * field the real identity provider (Cognito) must supply later, so this
 * stays minimal even though a richer shape already exists one import
 * away. No component may branch rendering on `role`: see
 * `nav-items.test.ts`'s equality assertion (FR-053).
 */
export interface AppSession {
  readonly identity: Identity;
  readonly role: Role;
}

export interface SessionContextValue {
  readonly session: AppSession | undefined;
  readonly isLoading: boolean;
  /** `undefined` when there is no error. Check `.status` to tell "signed out" (401) from a real service error (e.g. 503 under the kill switch). */
  readonly error: ApiError | undefined;
  /** Clears the query cache and returns to the public landing page (T059: a stale cache after sign-out is a data-leak shape). */
  readonly signOut: () => void;
}

/** TanStack's own default (3 retries) for the session query's server and network errors. */
const MAX_SESSION_RETRIES = 3;

// Exported (not just the hook) so tests can supply a session directly —
// `<SessionContext.Provider value={...}>` — without going through the
// mock API's role switch at all. See nav-items.test.ts.
export const SessionContext = createContext<SessionContextValue | undefined>(undefined);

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
 * means the token is no longer accepted: forget it and go to sign-in; a 403 `waitlisted` or `account_suspended` re-reads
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
    const react = (error: unknown, fromSession = false): void => {
      if (isUnauthorized(error)) {
        clear();
        redirectToSignIn(locale);
      } else if (
        (isSuspended(error) && !fromSession) ||
        (error instanceof ApiError && error.status === 403 && error.code === "waitlisted")
      ) {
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
        react(event.action.error, hashKey(event.query.queryKey as QueryKey) === hashKey(keys.me.session()));
      }
    });
    const stopMutations = queryClient.getMutationCache().subscribe((event) => {
      if (event.type === "updated" && event.action.type === "error") react(event.action.error);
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
      ? { identity: { id: query.data.id, email: query.data.email }, role: query.data.role }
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

  let body: ReactNode = children;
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

export function useAppSession(): SessionContextValue {
  const ctx = useContext(SessionContext);
  if (ctx === undefined) {
    throw new Error("useAppSession must be used within a SessionProvider");
  }
  return ctx;
}

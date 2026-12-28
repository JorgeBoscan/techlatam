"use client";

import { useQueryClient } from "@tanstack/react-query";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

import { AdminLoading } from "@/app/[locale]/(app)/admin/admin-frame";
import { signInLanding, stepPath, todayPath } from "@/components/app/forms/onboarding-steps";
import { useAppSession } from "@/components/providers/session-provider";
import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { PublicFooter } from "@/components/public/footer";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { hasSignedInMark, takeSignedInMark } from "@/lib/auth/landing";
import { useProfile, useSession } from "@/lib/queries/me";

import { AppHeader } from "./app-header";
import { BottomTabBar } from "./bottom-tab-bar";
import { DevRoleSwitch } from "./dev-role-switch";
import { MobileMenuPanel } from "./mobile-menu-panel";
import { routeTitle } from "./nav-items";
import { ConnectLoading, PageLoading, TodayLoading } from "./page-loading";

/**
 * The signed-in route guard (T062). **This is a user-experience
 * convenience, not authorisation.** The server authorises every request
 * (ARCHITECTURE §16: every API route needs a Cognito JWT or a personal
 * token, checked there, not here); this component only avoids showing
 * an empty or broken shell to a visitor with no session. A static
 * export has no server to redirect from, so the redirect below is
 * necessarily client-side — which makes this easy to mistake for a
 * security boundary. It is not one: a visitor who disables JavaScript
 * or edits this component out entirely gains nothing, because every
 * `/v1/*` route still rejects a request with no valid session.
 *
 * `error?.status === 401` is how WP06's stand-in represents "signed
 * out" (there is no separate login call in the contract — see
 * sign-in-card.tsx's comment): the mock always has a seeded session at
 * `GET /v1/me` unless a test forces a 401 via `setMockRouteFailure`, or
 * the account was deleted. Any other error (e.g. a 503 under the kill
 * switch) is a real service error, not "signed out", and is explained
 * in place instead of redirected (T059 edge case). The one exception is the manual pause: a 503 `service_paused`
 * (from this request or any other, see `useMaintenanceRedirect`) sends the browser to the maintenance page.
 */
const PAUSED_CODE = "service_paused";

function isPaused(error: unknown): boolean {
  return error instanceof ApiError && error.status === 503 && error.code === PAUSED_CODE;
}

/** The Privacy center stays on screen while the service is paused: withdrawing a consent is a data right (v1-46). */
function isPrivacyCenter(pathname: string, locale: Locale): boolean {
  return pathname.replace(/\/$/, "") === `${localePath(locale)}/privacy-center`;
}

/**
 * While the service is paused every route but the users' data rights, the consent withdrawals and reads, and the admin's
 * way back answers 503 `service_paused`. Watching the query and mutation caches catches it from whichever request
 * fails first, on any page except the Privacy center, which shows what still works and what the pause refuses in place.
 */
function useMaintenanceRedirect(locale: Locale, pathname: string): void {
  const client = useQueryClient();
  const exempt = isPrivacyCenter(pathname, locale);
  useEffect(() => {
    const onEvent = (event: { type: string; action?: { type: string; error?: unknown } }): void => {
      if (!exempt && event.type === "updated" && event.action?.type === "error" && isPaused(event.action.error)) {
        window.location.replace(`${localePath(locale)}/maintenance`);
      }
    };
    const stopQueries = client.getQueryCache().subscribe(onEvent);
    const stopMutations = client.getMutationCache().subscribe(onEvent);
    return () => {
      stopQueries();
      stopMutations();
    };
  }, [client, locale, exempt]);
}

/** The routes under `/admin` paint the admin menu around their loading line, as the settled page has it. */
function isAdminRoute(pathname: string, locale: Locale): boolean {
  const admin = `${localePath(locale)}/admin`;
  return pathname === admin || pathname.startsWith(`${admin}/`);
}

/** The content area while the session loads: never an empty area, never anything from the session (v1-28). */
function Waiting({ locale, pathname }: { readonly locale: Locale; readonly pathname: string }): React.ReactElement {
  if (isAdminRoute(pathname, locale)) return <AdminLoading locale={locale} pathname={pathname} />;
  const title = routeTitle(locale, pathname);
  const root = localePath(locale);
  const here = pathname.replace(/\/$/, "");
  // Today and Connect have a side column: their loading frames keep it, so the title does not move when the page shows.
  if (title !== undefined && here === `${root}/today`) return <TodayLoading locale={locale} title={title} />;
  if (title !== undefined && here === `${root}/connect`) return <ConnectLoading locale={locale} title={title} />;
  return <PageLoading locale={locale} title={title} />;
}

/**
 * v1-28: the frame (header, footer, tab bar) is painted from the first frame, in the markup as built, and only the
 * content area waits for `GET /v1/me`: a route's page mounts, and fetches, only once the session is confirmed. On a 401
 * the frame stays up while the redirect is in flight, with no page and nothing from the session; a browser with no
 * stored session (`data-session`, theme-init.js) shows nothing until the session answers, as before (`tl-when-in`).
 */
function SignedInGate({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement {
  const { session, isLoading, error } = useAppSession();
  const pathname = usePathname();
  useMaintenanceRedirect(locale, pathname);

  useEffect(() => {
    if (!isLoading && error?.status === 401) {
      // The query string comes along: a page like /oauth?request=… is useless without it after sign-in.
      const target = `${localePath(locale)}/sign-in?return=${encodeURIComponent(pathname + window.location.search)}`;
      window.location.replace(target);
    }
  }, [isLoading, error, locale, pathname]);

  if (error && error.status !== 401) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-2 bg-bg p-8 text-center text-text">
        <h1 className="font-display text-xl font-bold">{t(locale, "account", "sessionError.heading")}</h1>
        <p className="text-muted">{t(locale, "account", "sessionError.body")}</p>
      </div>
    );
  }

  const waiting = <Waiting locale={locale} pathname={pathname} />;
  const settled = !isLoading && !error && session !== undefined;
  return (
    <Frame locale={locale} settled={settled}>
      {settled ? (
        <SignInLanding locale={locale} waiting={waiting}>
          {children}
        </SignInLanding>
      ) : (
        waiting
      )}
    </Frame>
  );
}

/**
 * Right after sign-in, a user who lands on Today without a complete profile goes to the first incomplete step instead,
 * once (signInLanding). A deep link the user signed in for is kept. Every later visit to Today without a complete
 * profile is sent to onboarding by the page itself (useProfileRedirect), so nothing here can loop: the mark is taken
 * once, and onboarding never sends an incomplete profile back to Today.
 */
function SignInLanding({
  locale,
  waiting,
  children,
}: {
  readonly locale: Locale;
  readonly waiting: React.ReactNode;
  readonly children: React.ReactNode;
}): React.ReactElement {
  const onboarding = useSession().data?.onboarding;
  // Which step is first incomplete needs the stored profile, but only for an account that is not complete yet: it is
  // read only then, so a complete account's page load sends no profile request.
  const profile = useProfile(onboarding?.profile_complete === false);
  const waitingForProfile = onboarding?.profile_complete === false && profile.isLoading;
  const pathname = usePathname();
  // While a fresh sign-in's mark is pending, show the loading line, so Today never flashes before the redirect.
  const [deciding, setDeciding] = useState(hasSignedInMark);

  useEffect(() => {
    if (onboarding === undefined || waitingForProfile || !takeSignedInMark()) return;
    const step = signInLanding(onboarding, profile.data);
    if (step !== undefined && pathname === todayPath(locale)) {
      window.location.replace(stepPath(locale, step));
      return;
    }
    setDeciding(false);
  }, [onboarding, waitingForProfile, profile.data, pathname, locale]);

  return <>{deciding ? waiting : children}</>;
}

// The design shows the footer under the page on a phone everywhere except Today
// and the job page (Today.dc.html and JobDetail.dc.html put it in their desktop
// block only), so on a phone those two routes have none.
function hasPhoneFooter(pathname: string, locale: Locale): boolean {
  const root = localePath(locale);
  return pathname !== `${root}/today` && !pathname.startsWith(`${root}/jobs`);
}

/**
 * The signed-in shell (docs/design: the header, the page, the footer, and on a
 * phone the bottom tab bar): desktop header or phone bar and tab bar (never
 * both: one 640 px breakpoint), the account menu / drawer, and a breadcrumb
 * slot (FR-041) immediately under the header. Nested pages render their own
 * trail into `Breadcrumbs`; an empty trail renders nothing.
 */
function Frame({
  locale,
  settled,
  children,
}: {
  readonly locale: Locale;
  /** The session is confirmed: until then a browser with no stored session (no `data-session`) is shown nothing. */
  readonly settled: boolean;
  readonly children: React.ReactNode;
}): React.ReactElement {
  const pathname = usePathname();
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <div className={cn("flex min-h-screen flex-col bg-bg text-text", !settled && "tl-when-in")}>
      <AppHeader
        locale={locale}
        menuOpen={menuOpen}
        onToggleMenu={() => {
          setMenuOpen((open) => !open);
        }}
      />
      <Breadcrumbs locale={locale} trail={[]} />
      <main id="main-content" className="flex-1">
        {children}
      </main>
      <div className={hasPhoneFooter(pathname, locale) ? "mt-auto" : "mt-auto hidden min-[641px]:block"}>
        <PublicFooter locale={locale} />
      </div>
      <BottomTabBar locale={locale} />
      <MobileMenuPanel locale={locale} open={menuOpen} onOpenChange={setMenuOpen} />
      <DevRoleSwitch locale={locale} />
    </div>
  );
}

export function AppShell({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement {
  return <SignedInGate locale={locale}>{children}</SignedInGate>;
}

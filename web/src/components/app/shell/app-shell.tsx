"use client";

import { useQueryClient } from "@tanstack/react-query";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

import { signInLanding, stepPath, todayPath } from "@/components/app/forms/onboarding-steps";
import { useAppSession } from "@/components/providers/session-provider";
import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { PublicFooter } from "@/components/public/footer";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { hasSignedInMark, takeSignedInMark } from "@/lib/auth/landing";
import { useProfile, useSession } from "@/lib/queries/me";

import { AppHeader } from "./app-header";
import { BottomTabBar } from "./bottom-tab-bar";
import { DevRoleSwitch } from "./dev-role-switch";
import { MobileMenuPanel } from "./mobile-menu-panel";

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

/**
 * While the service is paused every route but the users' data rights and the admin's way back answers 503
 * `service_paused`. Watching the query and mutation caches catches it from whichever request fails first, on any page.
 */
function useMaintenanceRedirect(locale: Locale): void {
  const client = useQueryClient();
  useEffect(() => {
    const onEvent = (event: { type: string; action?: { type: string; error?: unknown } }): void => {
      if (event.type === "updated" && event.action?.type === "error" && isPaused(event.action.error)) {
        window.location.replace(`${localePath(locale)}/maintenance`);
      }
    };
    const stopQueries = client.getQueryCache().subscribe(onEvent);
    const stopMutations = client.getMutationCache().subscribe(onEvent);
    return () => {
      stopQueries();
      stopMutations();
    };
  }, [client, locale]);
}

function SignedInGate({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement | null {
  const { session, isLoading, error } = useAppSession();
  const pathname = usePathname();
  useMaintenanceRedirect(locale);

  useEffect(() => {
    if (!isLoading && error?.status === 401) {
      // The query string comes along: a page like /oauth?request=… is useless without it after sign-in.
      const target = `${localePath(locale)}/sign-in?return=${encodeURIComponent(pathname + window.location.search)}`;
      window.location.replace(target);
    }
  }, [isLoading, error, locale, pathname]);

  if (isLoading || error?.status === 401) {
    // Renders nothing user-specific while the session resolves, and
    // nothing at all while the redirect above is in flight (T059/T062
    // edge case: no flash of a signed-out layout, no page-wide spinner
    // either — an empty shell for a moment is less disruptive).
    return null;
  }

  if (error) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-2 bg-bg p-8 text-center text-text">
        <h1 className="font-display text-xl font-bold">{t(locale, "account", "sessionError.heading")}</h1>
        <p className="text-muted">{t(locale, "account", "sessionError.body")}</p>
      </div>
    );
  }

  if (!session) {
    return null;
  }

  return <SignInLanding locale={locale}>{children}</SignInLanding>;
}

/**
 * Right after sign-in, a user who lands on Today without a complete profile goes to the first incomplete step instead,
 * once (signInLanding). A deep link the user signed in for is kept. Every later visit to Today without a complete
 * profile is sent to onboarding by the page itself (useProfileRedirect), so nothing here can loop: the mark is taken
 * once, and onboarding never sends an incomplete profile back to Today.
 */
function SignInLanding({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement | null {
  const onboarding = useSession().data?.onboarding;
  const profile = useProfile();
  // Which step is first incomplete needs the stored profile, but only for an account that is not complete yet.
  const waitingForProfile = onboarding?.profile_complete === false && profile.isLoading;
  const pathname = usePathname();
  // While a fresh sign-in's mark is pending, show nothing, so Today never flashes before the redirect.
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

  return deciding ? null : <>{children}</>;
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
export function AppShell({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement {
  const pathname = usePathname();
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <SignedInGate locale={locale}>
      <div className="flex min-h-screen flex-col bg-bg text-text">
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
        <BottomTabBar
          locale={locale}
          menuOpen={menuOpen}
          onOpenMenu={() => {
            setMenuOpen(true);
          }}
        />
        <MobileMenuPanel locale={locale} open={menuOpen} onOpenChange={setMenuOpen} />
        <DevRoleSwitch locale={locale} />
      </div>
    </SignedInGate>
  );
}

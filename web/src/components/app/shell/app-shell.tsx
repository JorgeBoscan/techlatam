"use client";

import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";

import { useAppSession } from "@/components/providers/session-provider";
import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { readStoredTheme, resolveThemePreference, type ThemePreference } from "@/i18n/theme";

import { AppHeader } from "./app-header";
import { BottomTabBar } from "./bottom-tab-bar";
import { DevRoleSwitch } from "./dev-role-switch";
import { MobileMenuPanel } from "./mobile-menu-panel";

/**
 * Same local pattern as `public/header.tsx`'s `useThemePreference`
 * (duplicated rather than shared: `header.tsx` is WP21's file right
 * now, not editable from here — see this WP's handover note on the
 * "signed-in user on a public page" question).
 */
function useThemePreference(): [ThemePreference, (next: ThemePreference) => void] {
  const [preference, setPreference] = useState<ThemePreference>("system");
  useEffect(() => {
    const storedTheme = readStoredTheme();
    setPreference(resolveThemePreference({ ...(storedTheme !== undefined && { storedTheme }) }));
  }, []);
  return [preference, setPreference];
}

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
 * in place instead of redirected (T059 edge case) — WP08 owns a proper
 * maintenance page; this is a minimal stand-in until it exists.
 */
function SignedInGate({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement | null {
  const { session, isLoading, error } = useAppSession();
  const pathname = usePathname();

  useEffect(() => {
    if (!isLoading && error?.status === 401) {
      const target = `${localePath(locale)}/sign-in?return=${encodeURIComponent(pathname)}`;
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

  return <>{children}</>;
}

/**
 * The signed-in shell (T060/T061): desktop header or phone tab bar
 * (never both — one shared `md` breakpoint), the account menu / menu
 * panel, and a breadcrumb slot (FR-041) immediately under the header.
 * Nested pages (WP13 onward) render their own trail into `Breadcrumbs`
 * from wherever they need it; an empty trail here renders nothing
 * (`breadcrumbs.tsx`: "a one-item trail is not a trail").
 */
export function AppShell({
  locale,
  children,
}: {
  readonly locale: Locale;
  readonly children: React.ReactNode;
}): React.ReactElement {
  const [themePreference, setThemePreference] = useThemePreference();
  const [menuOpen, setMenuOpen] = useState(false);

  return (
    <SignedInGate locale={locale}>
      <div className="flex min-h-screen flex-col bg-bg text-text">
        <AppHeader locale={locale} themePreference={themePreference} onThemeChange={setThemePreference} />
        <Breadcrumbs locale={locale} trail={[]} />
        {/* Bottom padding on the scroll container, not a per-page margin
            (T061 edge case): the tab bar is `min-h-14` (56px) plus the
            safe-area inset, so content never ends up hidden behind it,
            including at the end of a long scroll. */}
        <main id="main-content" className="flex-1 pb-[calc(3.5rem+env(safe-area-inset-bottom))] md:pb-0">
          {children}
        </main>
        <BottomTabBar
          locale={locale}
          menuOpen={menuOpen}
          onOpenMenu={() => {
            setMenuOpen(true);
          }}
        />
        <MobileMenuPanel
          locale={locale}
          open={menuOpen}
          onOpenChange={setMenuOpen}
          themePreference={themePreference}
          onThemeChange={setThemePreference}
        />
        <DevRoleSwitch locale={locale} />
      </div>
    </SignedInGate>
  );
}

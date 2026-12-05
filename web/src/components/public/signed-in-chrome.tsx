"use client";

import { useMemo } from "react";

import { AppHeader } from "@/components/app/shell/app-header";
import { BottomTabBar } from "@/components/app/shell/bottom-tab-bar";
import { MobileMenuPanel } from "@/components/app/shell/mobile-menu-panel";
import { SessionContext, type SessionContextValue, signOutOf } from "@/components/providers/session-provider";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

type Session = components["schemas"]["Session"];

interface MenuProps {
  readonly locale: Locale;
  readonly menuOpen: boolean;
  readonly setMenuOpen: (open: boolean) => void;
}

/**
 * The app's own header (Today.dc.html) on a public page, for a signed-in visitor, with its phone menu. The session it
 * shows is the one the page read (usePublicSession); no SessionProvider, so nothing here redirects. Loaded only for a
 * tab that holds a session.
 */
export function SignedInHeader({
  locale,
  session,
  menuOpen,
  setMenuOpen,
  barClassName,
}: MenuProps & { readonly session: Session; readonly barClassName: string }): React.ReactElement {
  const value = useMemo<SessionContextValue>(
    () => ({
      session: { identity: { id: session.id, email: session.email }, role: session.role },
      isLoading: false,
      error: undefined,
      signOut: () => {
        signOutOf(undefined, locale);
      },
    }),
    [session, locale],
  );
  return (
    <SessionContext.Provider value={value}>
      <AppHeader
        locale={locale}
        menuOpen={menuOpen}
        onToggleMenu={() => {
          setMenuOpen(!menuOpen);
        }}
        barClassName={barClassName}
      />
      <MobileMenuPanel locale={locale} open={menuOpen} onOpenChange={setMenuOpen} />
    </SessionContext.Provider>
  );
}

/** The app's phone tab bar, under the page as in the app. */
export function SignedInTabBar({ locale, menuOpen, setMenuOpen }: MenuProps): React.ReactElement {
  return (
    <BottomTabBar
      locale={locale}
      menuOpen={menuOpen}
      onOpenMenu={() => {
        setMenuOpen(true);
      }}
    />
  );
}

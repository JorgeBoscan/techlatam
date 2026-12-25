"use client";

import { useMemo } from "react";

import { AppHeader } from "@/components/app/shell/app-header";
import { BottomTabBar } from "@/components/app/shell/bottom-tab-bar";
import { MobileMenuPanel } from "@/components/app/shell/mobile-menu-panel";
import { SessionContext, type SessionContextValue } from "@/components/providers/session-context";
import type { Locale } from "@/i18n/locales";

import type { HeaderSession } from "./public-session";

interface MenuProps {
  readonly locale: Locale;
  readonly menuOpen: boolean;
  readonly setMenuOpen: (open: boolean) => void;
}

/**
 * The app's own header (Today.dc.html) on a public page, with its phone menu: it is in the page as built, next to the
 * public header, and CSS shows it from the first paint when the browser holds a stored session (`tl-when-in`,
 * globals.css, v1-27). The session it reads is the one the page read (usePublicSession), none while that is still
 * being read: the avatar then shows the profile icon, or draws the display hint's initial (`--tl-initial`).
 * Everything here comes through `providers/session-context`, which carries no token or API code, so a signed-out
 * visitor's first-load scripts stay as light as before; signing out loads the provider's code on the click.
 */
export function SignedInHeader({
  locale,
  session,
  menuOpen,
  setMenuOpen,
  barClassName,
}: MenuProps & {
  readonly session: HeaderSession | undefined;
  readonly barClassName: string;
}): React.ReactElement {
  const value = useMemo<SessionContextValue>(
    () => ({
      session:
        session === undefined
          ? undefined
          : {
              identity: { id: session.id, email: session.email, name: session.display_name, initial: session.initial },
              role: session.role,
            },
      isLoading: session === undefined,
      error: undefined,
      signOut: () => {
        void import("@/components/providers/session-provider").then(({ signOutOf }) => {
          signOutOf(undefined, locale);
        });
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
        className="tl-when-in"
      />
      <MobileMenuPanel locale={locale} open={menuOpen} onOpenChange={setMenuOpen} />
    </SessionContext.Provider>
  );
}

/** The app's phone tab bar, under the page as in the app; `contents` keeps the bar itself where it was (sticky, last). */
export function SignedInTabBar({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <div className="tl-when-in contents">
      <BottomTabBar locale={locale} />
    </div>
  );
}

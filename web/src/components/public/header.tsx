"use client";

import { usePathname } from "next/navigation";
import { useState } from "react";

import { LandingMenu, PublicDrawer } from "@/components/shell/public-menus";
import { ThemeKeeper } from "@/components/shell/theme-toggle";
import { Wordmark } from "@/components/shell/wordmark";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

import { BAR, HeaderActions, LocaleFallbackLinks, NavFallbackLinks } from "./header-actions";
import { activeNavKey, DesktopNav, isLandingPath, navItems } from "./header-nav";

/**
 * The public header (docs/design/pages/NotFound.dc.html and Main.dc.html):
 * sticky, a `line` bottom border, the logo, the nav, then the language button,
 * the theme toggle and Sign in. At 640 px and below it is the phone bar (logo,
 * theme, Sign in, menu button) and the menu button opens a drawer. The landing
 * is its own markup in the design: it switches at 820 px and its menu is a
 * panel under the bar.
 */
export function PublicHeader({
  locale,
  pending = false,
}: {
  readonly locale: Locale;
  /** While a stored session is read (SiteChrome): the logo stays, the links and buttons keep their room unseen. */
  readonly pending?: boolean;
}): React.ReactElement {
  const pathname = usePathname();
  const landing = isLandingPath(pathname, locale);
  const bar = landing ? BAR.landing : BAR.page;
  const [menuOpen, setMenuOpen] = useState(false);
  const items = navItems(locale, landing);
  const closeMenu = (): void => {
    setMenuOpen(false);
  };

  return (
    <header className="sticky top-0 z-50 border-b border-border bg-bg">
      <ThemeKeeper />
      {/* Keyboard skip link (T032 edge case): the design has no skip link
          of its own, so this header adds one rather than leaving every
          keyboard visitor to tab through the whole nav on every page. */}
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-[60] focus:rounded-[8px] focus:bg-surface focus:px-4 focus:py-2 focus:text-sm focus:font-semibold focus:text-text focus:shadow-menu"
      >
        {t(locale, "nav", "header.skipToContent")}
      </a>
      {/* The design's inner box is content-box: 1200 px of content plus the
          24 px padding each side, so the logo sits at x=120 at 1440 px. */}
      <div
        className={cn(
          "mx-auto box-content flex max-w-[1200px] items-center justify-between",
          landing
            ? "flex-wrap gap-4 px-6 py-3.5"
            : "gap-2 px-4 py-3 min-[641px]:flex-wrap min-[641px]:gap-4 min-[641px]:px-6 min-[641px]:py-3.5",
        )}
      >
        <Wordmark href={localePath(locale)} label={t(locale, "nav", "home")} />
        <DesktopNav
          locale={locale}
          items={items}
          activeKey={activeNavKey(pathname, locale)}
          className={cn(bar.nav, pending && "invisible")}
        />
        <HeaderActions
          locale={locale}
          landing={landing}
          pending={pending}
          menuOpen={menuOpen}
          onOpenMenu={() => {
            setMenuOpen((open) => !open);
          }}
        />
      </div>
      {/* With JavaScript off the language button and the phone menu are out of reach, so every width gets the plain
          links here (FR-008, NFR-010); on a phone the nav links join them, as the menu button that holds them is hidden
          too (v1-23). */}
      <noscript>
        <div className={cn("mx-auto box-content max-w-[1200px] pb-2", landing ? "px-6" : "px-4 min-[641px]:px-6")}>
          <NavFallbackLinks locale={locale} items={items} phoneOnly={bar.phoneOnly} />
          <LocaleFallbackLinks locale={locale} />
        </div>
      </noscript>
      {landing ? (
        menuOpen && <LandingMenu locale={locale} items={items} onClose={closeMenu} />
      ) : (
        <PublicDrawer locale={locale} items={items} open={menuOpen} onClose={closeMenu} />
      )}
    </header>
  );
}

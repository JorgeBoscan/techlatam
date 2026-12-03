"use client";

import { useEffect, useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import { readStoredTheme, resolveThemePreference, type ThemePreference } from "@/i18n/theme";

import { HeaderActions } from "./header-actions";
import { DesktopNav, MobileMenuPanel, navItems } from "./header-nav";

function useThemePreference(): [ThemePreference, (next: ThemePreference) => void] {
  const [preference, setPreference] = useState<ThemePreference>("system");
  useEffect(() => {
    const storedTheme = readStoredTheme();
    setPreference(resolveThemePreference({ ...(storedTheme !== undefined && { storedTheme }) }));
  }, []);
  return [preference, setPreference];
}

/**
 * The public header (T032): wordmark, the one nav item list (header-nav.tsx),
 * the locale/theme menus and sign-in (header-actions.tsx), sticky at the top.
 */
export function PublicHeader({ locale }: { readonly locale: Locale }): React.ReactElement {
  const [menuOpen, setMenuOpen] = useState(false);
  const [themePreference, setThemePreference] = useThemePreference();
  const items = navItems(locale);

  return (
    <header className="sticky top-0 z-50 border-b border-border bg-bg">
      {/* Keyboard skip link (T032 edge case): the design has no skip link
          of its own, so this header adds one rather than leaving every
          keyboard visitor to tab through the whole nav on every page. */}
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-[60] focus:rounded-[8px] focus:bg-surface focus:px-4 focus:py-2 focus:text-sm focus:font-semibold focus:text-text focus:shadow-menu"
      >
        {t(locale, "nav", "header.skipToContent")}
      </a>
      <div className="mx-auto flex max-w-[1200px] flex-wrap items-center justify-between gap-4 px-5 py-3.5 sm:px-6">
        {/* min-h-11: WP23's tail sweep measured this wordmark link at
            33px tall (below NFR-003's 44px floor) — the same finding and
            fix as app-header.tsx's own wordmark link (the signed-in
            header's sibling component). */}
        <a
          href={localePath(locale)}
          aria-label={t(locale, "nav", "home")}
          className="flex min-h-11 items-center gap-2.5 font-display text-[22px] font-bold tracking-tight text-text"
        >
          <span>
            Tech<span className="text-accent-text">Latam</span>
          </span>
        </a>

        <DesktopNav locale={locale} items={items} />

        <HeaderActions
          locale={locale}
          themePreference={themePreference}
          onThemeChange={setThemePreference}
          menuOpen={menuOpen}
          onToggleMenu={() => {
            setMenuOpen((open) => !open);
          }}
        />
      </div>

      {menuOpen && (
        <MobileMenuPanel
          locale={locale}
          items={items}
          onNavigate={() => {
            setMenuOpen(false);
          }}
        />
      )}
    </header>
  );
}

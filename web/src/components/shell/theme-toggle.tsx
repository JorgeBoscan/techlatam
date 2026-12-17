"use client";

import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import {
  applyTheme,
  readStoredTheme,
  storeTheme,
  syncStoredThemeToAccount,
  type ThemePreference,
  useAccountTheme,
} from "@/i18n/theme";

import { MoonIcon, SunIcon } from "./icons";

/** What the page shows right now: an explicit class wins, otherwise the system setting. */
function isDark(): boolean {
  const root = document.documentElement.classList;
  if (root.contains("dark")) {
    return true;
  }
  return !root.contains("light") && window.matchMedia("(prefers-color-scheme: dark)").matches;
}

interface AccountThemeSyncOptions {
  readonly accountTheme: ThemePreference | undefined;
  /**
   * False while pending AND false forever on a failed or garbled read: only a
   * confirmed, successful "the account has none" may adopt (review cycle 1,
   * finding 1 of the original header). `accountTheme` stays `undefined` in all
   * three cases, so it alone cannot tell them apart.
   */
  readonly canAdopt: boolean;
  readonly current: ThemePreference;
  readonly applyAndStore: (preference: ThemePreference) => void;
  readonly writeToAccount: (preference: ThemePreference) => void;
}

/**
 * ARCHITECTURE §12: the account wins over `localStorage` for a signed-in user;
 * `localStorage` (plus the pre-paint `theme-init.js`, which cannot see the
 * account) is the fallback for an anonymous visitor. Once per sign-in this
 * either corrects the on-screen theme to a differing account value or adopts
 * the stored choice into the account (`syncStoredThemeToAccount`).
 *
 * Exported so a `renderHook` test can compose it with `useAccountTheme` the
 * way `ThemeKeeper` does.
 */
export function useAccountThemeSync(options: AccountThemeSyncOptions): void {
  const { accountTheme, canAdopt, current, applyAndStore, writeToAccount } = options;
  const synced = useRef(false);
  useEffect(() => {
    if (accountTheme !== undefined) {
      if (accountTheme !== current) {
        applyAndStore(accountTheme);
      }
      return;
    }
    if (!canAdopt || synced.current) {
      return;
    }
    synced.current = true;
    syncStoredThemeToAccount(accountTheme, readStoredTheme(), writeToAccount);
  }, [accountTheme, canAdopt, current, applyAndStore, writeToAccount]);
}

/**
 * Mounted once by each header. Two jobs the one-click toggle itself cannot do:
 *
 * 1. Put the stored theme back on `<html>` when the header mounts. Switching
 *    language navigates to the other locale's `<html>`, which arrives without
 *    the `light`/`dark` class `theme-init.js` set on first load, so the page
 *    rendered light while the stored theme was dark (found by v0-10's reviewer).
 * 2. The account sync above.
 *
 * It also puts the `data-js` mark back (see `theme-init.js`), for the same reason as the theme class: the new
 * locale's `<html>` does not have it, and the header's language button is hidden without it.
 */
export function ThemeKeeper(): null {
  const { accountTheme, canAdopt, writeAccountTheme } = useAccountTheme();
  const [current, setCurrent] = useState<ThemePreference>("system");
  useLayoutEffect(() => {
    document.documentElement.setAttribute("data-js", "");
    const stored = readStoredTheme();
    if (stored !== undefined) {
      applyTheme(stored);
      setCurrent(stored);
    }
  }, []);
  const applyAndStore = useCallback((preference: ThemePreference) => {
    storeTheme(preference);
    applyTheme(preference);
    setCurrent(preference);
  }, []);
  useAccountThemeSync({ accountTheme, canAdopt, current, applyAndStore, writeToAccount: writeAccountTheme });
  return null;
}

/**
 * The design's theme control: one 44 px icon button that flips light and dark.
 * It starts from the system setting (no stored choice means the page follows
 * `prefers-color-scheme`), so the first click goes to the opposite of what is
 * showing. Maintainer decision 2026-12-04; the Settings page still offers
 * System.
 */
export function ThemeToggle({ locale }: { readonly locale: Locale }): React.ReactElement {
  const { writeAccountTheme } = useAccountTheme();
  return (
    <button
      type="button"
      aria-label={t(locale, "nav", "header.themeToggle")}
      onClick={() => {
        const next: ThemePreference = isDark() ? "light" : "dark";
        storeTheme(next);
        applyTheme(next);
        writeAccountTheme(next);
      }}
      className="tl-needs-js tl-needs-js-collapse flex h-11 w-11 flex-none items-center justify-center rounded-[10px] border border-border bg-surface text-text"
    >
      {/* Both icons in the markup; CSS shows the one for the theme on screen (globals.css), so there is no flash. */}
      <span className="theme-icon-light">
        <SunIcon />
      </span>
      <span className="theme-icon-dark">
        <MoonIcon />
      </span>
    </button>
  );
}

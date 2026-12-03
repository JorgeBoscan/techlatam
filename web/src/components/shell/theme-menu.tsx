"use client";

import { useEffect, useRef } from "react";

import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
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

const OPTIONS: readonly ThemePreference[] = ["system", "light", "dark"];

// A dynamic template-literal key (`themeMenu.${current}`) can't satisfy
// the typed dictionary's literal key union — the point of that typing
// is to reject exactly that kind of "probably fine" dynamic lookup — so
// the three valid keys are spelled out here instead.
const LABEL_KEY = {
  system: "themeMenu.system",
  light: "themeMenu.light",
  dark: "themeMenu.dark",
} as const satisfies Record<ThemePreference, string>;

function labelKey(preference: ThemePreference): (typeof LABEL_KEY)[ThemePreference] {
  // eslint-disable-next-line security/detect-object-injection -- preference: ThemePreference is a closed three-member union, never external input.
  return LABEL_KEY[preference];
}

/**
 * ARCHITECTURE §12: the account wins over `localStorage` for a signed-in
 * user; `localStorage` (plus the pre-paint `theme-init.js`, which cannot
 * see the account at all — T111) is the fallback for an anonymous
 * visitor. Once per sign-in, this either corrects the on-screen theme to
 * match a differing account value (one visible flip at most, the same
 * trade every account-backed theme preference makes, since
 * `theme-init.js` already painted from storage before any fetch could
 * start), or — if the account has none yet — adopts the stored choice
 * into the account (`syncStoredThemeToAccount`, mirroring
 * `locale-env.ts`'s rule; see its comment for the four cases).
 */
interface AccountThemeSyncOptions {
  readonly accountTheme: ThemePreference | undefined;
  /**
   * False while pending AND false forever on a failed or garbled read
   * — only a confirmed, successful "the account has none" may adopt
   * (review cycle 1, finding 1). `accountTheme` already stays
   * `undefined` in all three cases, so it alone cannot distinguish
   * "still finding out"/"failed" from "truly has none"; this flag can.
   */
  readonly canAdopt: boolean;
  readonly current: ThemePreference;
  readonly applyAndStore: (preference: ThemePreference) => void;
  readonly writeToAccount: (preference: ThemePreference) => void;
}

/**
 * Exported so review cycle 2's finding 1 can be closed from outside this
 * file without reaching into `ThemeMenu`'s private closure: a
 * `renderHook` test composes this with `useAccountTheme` the same way
 * `ThemeMenu` below does, which is what actually proves the account's
 * value reaches `applyAndStore` in production, not just that the two
 * inputs this hook is handed produce the right output.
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

export function ThemeMenu({
  locale,
  current,
  onChange,
}: {
  readonly locale: Locale;
  readonly current: ThemePreference;
  readonly onChange: (preference: ThemePreference) => void;
}): React.ReactElement {
  const { accountTheme, canAdopt, writeAccountTheme } = useAccountTheme();

  function applyAndStore(preference: ThemePreference): void {
    storeTheme(preference);
    applyTheme(preference);
    onChange(preference);
  }
  useAccountThemeSync({ accountTheme, canAdopt, current, applyAndStore, writeToAccount: writeAccountTheme });

  // Both menus already persist to storage — extend, not replace (T109):
  // a signed-in choice also reaches the account; `writeAccountTheme` is
  // a safe no-op for an anonymous visitor. A failed `PATCH` is not
  // rolled back — the visible choice (storage, the applied class) stands
  // regardless, so a flaky write never silently reverts what the user
  // just picked. No cross-tab sync in v0 (T109 edge case): a second tab
  // only picks up the account's value on its own next load.
  function select(preference: ThemePreference): void {
    applyAndStore(preference);
    writeAccountTheme(preference);
  }

  return (
    <DropdownMenuRoot>
      {/* inline-flex min-h-11 items-center: WP23's tail sweep measured
          this trigger at 24px tall (below NFR-003's 44px floor) — same
          finding and fix as locale-menu.tsx's own trigger. */}
      <DropdownMenuTrigger
        aria-label={t(locale, "common", "themeMenu.label")}
        className="inline-flex min-h-11 items-center text-text"
      >
        {t(locale, "common", labelKey(current))}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {OPTIONS.map((option) => (
          <DropdownMenuItem
            key={option}
            aria-current={option === current}
            onSelect={() => {
              select(option);
            }}
          >
            {t(locale, "common", labelKey(option))}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}

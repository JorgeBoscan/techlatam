"use client";

import { Suspense } from "react";

import { useAppSession } from "@/components/providers/session-provider";
import { LocaleMenu } from "@/components/shell/locale-menu";
import { ThemeMenu } from "@/components/shell/theme-menu";
import { DialogClose, DialogContent, DialogRoot, DialogTitle } from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { ThemePreference } from "@/i18n/theme";

import { accountMenuLinks } from "./nav-items";

/**
 * The phone "Menu" panel (F9, T061): the account menu's contents —
 * Settings, Privacy centre, language, theme, Sign out — opened by the
 * tab bar's fifth item. Built on the Dialog primitive (full screen
 * below 640 px, same as every other dialog in this codebase), which
 * supplies the focus trap, Escape-to-close and body scroll lock T061's
 * "keyboard operable and dismissible" validation needs.
 */
export function MobileMenuPanel({
  locale,
  open,
  onOpenChange,
  themePreference,
  onThemeChange,
}: {
  readonly locale: Locale;
  readonly open: boolean;
  readonly onOpenChange: (open: boolean) => void;
  readonly themePreference: ThemePreference;
  readonly onThemeChange: (preference: ThemePreference) => void;
}): React.ReactElement {
  const { signOut } = useAppSession();
  const links = accountMenuLinks(locale);

  return (
    <DialogRoot open={open} onOpenChange={onOpenChange}>
      <DialogContent aria-describedby={undefined}>
        <div className="flex items-center justify-between pb-4">
          <DialogTitle className="font-display text-lg font-semibold text-text">
            {t(locale, "account", "menuPanel.title")}
          </DialogTitle>
          <DialogClose
            aria-label={t(locale, "account", "menuPanel.close")}
            className="flex h-11 w-11 items-center justify-center rounded-[8px] border border-border bg-surface text-text"
          >
            <svg
              aria-hidden="true"
              width="18"
              height="18"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth="2.2"
              strokeLinecap="round"
            >
              <path d="M6 6l12 12M18 6L6 18" />
            </svg>
          </DialogClose>
        </div>

        <nav aria-label={t(locale, "account", "menuPanel.title")} className="flex flex-col gap-1">
          {links.map((item) => (
            <a
              key={item.key}
              href={item.href}
              className="flex min-h-11 items-center rounded-[8px] px-3 text-[15px] font-medium text-text"
            >
              {item.label}
            </a>
          ))}
        </nav>

        <div className="mt-4 flex items-center gap-2 border-t border-border pt-4">
          <Suspense fallback={null}>
            <LocaleMenu locale={locale} />
          </Suspense>
          <ThemeMenu locale={locale} current={themePreference} onChange={onThemeChange} />
        </div>

        <button
          type="button"
          onClick={() => {
            onOpenChange(false);
            signOut();
          }}
          className="mt-4 min-h-11 rounded-[8px] border border-border px-4 text-[15px] font-medium text-text"
        >
          {t(locale, "account", "accountMenu.signOut")}
        </button>
      </DialogContent>
    </DialogRoot>
  );
}

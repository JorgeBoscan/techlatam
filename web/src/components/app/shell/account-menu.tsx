"use client";

import { Suspense } from "react";

import { useAppSession } from "@/components/providers/session-provider";
import { LocaleMenu } from "@/components/shell/locale-menu";
import { ThemeMenu } from "@/components/shell/theme-menu";
import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { ThemePreference } from "@/i18n/theme";

import { accountMenuLinks } from "./nav-items";

/**
 * The account menu (F9, T060): Settings, Privacy centre (see
 * nav-items.ts's `accountMenuLinks` comment for the documented
 * divergence — it links to Settings' data-rights section rather than a
 * standalone page that doesn't exist yet), language, theme, and Sign
 * out. Built on the same `DropdownMenu*` primitive the language and
 * theme menus already use (dropdown-menu.tsx's own comment names
 * "account menu" as an intended consumer).
 *
 * Reads the session itself (rather than taking identity as a prop) so
 * callers don't have to thread it through.
 */
export function AccountMenu({
  locale,
  themePreference,
  onThemeChange,
}: {
  readonly locale: Locale;
  readonly themePreference: ThemePreference;
  readonly onThemeChange: (preference: ThemePreference) => void;
}): React.ReactElement {
  const { session, signOut } = useAppSession();
  const links = accountMenuLinks(locale);

  return (
    <DropdownMenuRoot>
      <DropdownMenuTrigger
        aria-label={t(locale, "account", "nav.accountMenuLabel")}
        // min-h-11: WP23's tail sweep measured this trigger at 40px tall
        // (below NFR-003's 44px floor); min-h-10 was the pre-existing
        // class, likely copied from this same string before the 44px
        // floor was enforced elsewhere in this file's sibling components.
        className="flex min-h-11 items-center gap-2 rounded-[8px] border border-border bg-surface px-3 text-sm font-medium text-text"
      >
        <span className="max-w-[160px] truncate">{session?.identity.email}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {links.map((item) => (
          <DropdownMenuItem key={item.key} asChild>
            <a href={item.href}>{item.label}</a>
          </DropdownMenuItem>
        ))}
        <DropdownMenuSeparator />
        {/* LocaleMenu calls useSearchParams, which static export requires
            inside a Suspense boundary at prerender time — same reason as
            header-actions.tsx's boundary. `null` is an acceptable
            fallback here (unlike that file's), since this whole menu is
            closed by default and only visible after a user opens it
            post-hydration. */}
        <div className="px-1 py-1">
          <Suspense fallback={null}>
            <LocaleMenu locale={locale} />
          </Suspense>
        </div>
        <div className="px-1 py-1">
          <ThemeMenu locale={locale} current={themePreference} onChange={onThemeChange} />
        </div>
        <DropdownMenuSeparator />
        <DropdownMenuItem onSelect={signOut}>{t(locale, "account", "accountMenu.signOut")}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}

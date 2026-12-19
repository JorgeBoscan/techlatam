"use client";

import { ThemeKeeper } from "@/components/shell/theme-toggle";
import { Wordmark } from "@/components/shell/wordmark";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import { AccountMenu } from "./account-menu";

/**
 * The header of the maintenance page (docs/design/pages/Maintenance.dc.html):
 * the logo and the avatar menu only, padding 12/24 at every width, no nav, no
 * language or theme control (it still mounts `ThemeKeeper`, so a stored dark
 * theme survives a language switch). The maintenance page (owned by WP06) renders this.
 */
export function MinimalHeader({ locale }: { readonly locale: Locale }): React.ReactElement {
  return (
    <header className="sticky top-[var(--tl-banner-h,0px)] z-50 border-b border-border bg-bg">
      <ThemeKeeper />
      <div className="mx-auto box-content flex max-w-[1200px] items-center justify-between gap-4 px-6 py-3">
        <Wordmark href={localePath(locale)} label={t(locale, "nav", "home")} />
        <AccountMenu locale={locale} />
      </div>
    </header>
  );
}

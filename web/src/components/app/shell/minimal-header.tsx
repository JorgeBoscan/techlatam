"use client";

import { useEffect, useMemo, useState } from "react";

import { SessionContext, type SessionContextValue } from "@/components/providers/session-context";
import { ThemeKeeper } from "@/components/shell/theme-toggle";
import { Wordmark } from "@/components/shell/wordmark";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { readSessionHint, type SessionHint } from "@/lib/auth/session-hint";
import { hasStoredSession } from "@/lib/auth/stored-session";

import { AccountMenu } from "./account-menu";
import { maintenanceMenuLinks } from "./nav-items";

/** `undefined` until the browser's saved sign-in is read; `null` when there is none. */
type Saved = SessionHint | null | undefined;

/**
 * The header of the maintenance page (docs/design/pages/Maintenance.dc.html): the logo and the avatar menu for a browser
 * that holds a saved sign-in, "Sign in" otherwise; padding 12/24 at every width, no nav, no language or theme control (it
 * still mounts `ThemeKeeper`, so a stored dark theme survives a language switch).
 *
 * The page must make no request to the techlatam API (DECISIONS 2026-12-02), so the signed-in state is the saved one:
 * the stored session and the display hint written at the last sign-in, both read here, never the API. Before the
 * browser's storage is read both variants are in the page, and CSS shows one from the first paint by the same rule as
 * below: the avatar under `html[data-session][data-initial]` (theme-init.js sets `data-session` from the stored session
 * and `data-initial` from a valid hint), "Sign in" otherwise (`tl-maint-in` / `tl-maint-out`, globals.css). Once the
 * storage is read only the variant that applies is rendered. A session revoked elsewhere shows its avatar until the
 * next sign-in or sign-out (accepted, DECISIONS 2026-12-20).
 */
export function MinimalHeader({ locale }: { readonly locale: Locale }): React.ReactElement {
  const [saved, setSaved] = useState<Saved>(undefined);
  useEffect(() => {
    const hint = hasStoredSession() ? readSessionHint() : undefined;
    // An empty initial is signed out, as theme-init.js sees it (it sets no `data-initial` for one), so the first paint and
    // this agree. writeSessionHint writes "" only for an empty email, which a verified session never has.
    setSaved(hint !== undefined && hint.initials !== "" ? hint : null);
  }, []);
  const value = useMemo<SessionContextValue>(
    () => ({
      session: saved ? { identity: { id: "", email: "", initial: saved.initials }, role: saved.role } : undefined,
      isLoading: false,
      error: undefined,
      signOut: () => {
        void import("@/components/providers/session-provider").then(({ signOutOf }) => {
          signOutOf(undefined, locale);
        });
      },
    }),
    [saved, locale],
  );
  return (
    <header className="sticky top-[var(--tl-banner-h,0px)] z-50 border-b border-border bg-bg">
      <ThemeKeeper />
      <div className="mx-auto box-content flex max-w-[1200px] items-center justify-between gap-4 px-6 py-3">
        <Wordmark href={localePath(locale)} label={t(locale, "nav", "home")} />
        {saved !== null && (
          <div className={saved === undefined ? "tl-maint-in" : undefined}>
            <SessionContext.Provider value={value}>
              <AccountMenu locale={locale} links={maintenanceMenuLinks} identity={false} />
            </SessionContext.Provider>
          </div>
        )}
        {saved === undefined || saved === null ? (
          <a
            href={`${localePath(locale)}/sign-in`}
            className={`${saved === undefined ? "tl-maint-out " : ""}inline-flex min-h-11 min-w-11 items-center text-[15px] font-medium text-muted hover:text-text`}
          >
            {t(locale, "nav", "header.signIn")}
          </a>
        ) : null}
      </div>
    </header>
  );
}

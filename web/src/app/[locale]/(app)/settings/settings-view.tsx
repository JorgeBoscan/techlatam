"use client";

import type { ReactElement } from "react";

import { DeleteAccount } from "@/components/app/account/delete-account";
import { ExportMyData } from "@/components/app/account/export";
import { Field } from "@/components/ui/field";
import { Select } from "@/components/ui/select";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath, SUPPORTED_LOCALES } from "@/i18n/locales";
import { applyTheme, type ThemePreference } from "@/i18n/theme";
import { useSession, useUpdateSettings } from "@/lib/queries/me";
import type { components } from "@/types/api";

type Session = components["schemas"]["Session"];

const THEME_OPTIONS: readonly ThemePreference[] = ["system", "light", "dark"];

/**
 * Language and theme (T094, §12): both are the signed-in **account**
 * value here, saved through `useUpdateSettings` (`PATCH
 * /v1/me/settings`) — allowlisted under the kill switch (T097) — so this
 * card never blocks on anything a paused service would reject. Changing
 * the language navigates to the same page under the new locale prefix
 * (this static site has no other way to re-render a page in a different
 * language); changing the theme also applies it immediately via
 * `theme.ts`'s existing `applyTheme`, for visual feedback while the
 * change is in flight. Neither reaches into `locale-env.ts`/`theme.ts`'s
 * `readAccountLocale`/`readAccountTheme` seams or the two menu
 * components in `components/shell/` — those are WP22's, per this WP's
 * instructions.
 */
function LanguageThemeCard({ locale, session }: { readonly locale: Locale; readonly session: Session }): ReactElement {
  const mutation = useUpdateSettings();

  function handleLocaleChange(next: Locale): void {
    mutation.mutate(
      { locale: next },
      {
        onSuccess: () => {
          window.location.href = `${localePath(next)}/settings`;
        },
      },
    );
  }

  function handleThemeChange(next: ThemePreference): void {
    applyTheme(next);
    mutation.mutate({ theme: next });
  }

  return (
    <section className="flex flex-col gap-4 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-xl font-bold text-text">
        {t(locale, "settings", "settings.languageTheme.heading")}
      </h2>
      <div className="flex flex-wrap gap-6">
        <Field label={t(locale, "settings", "settings.languageTheme.languageLabel")} className="min-w-[160px]">
          <Select
            value={session.locale}
            disabled={mutation.isPending}
            onChange={(event) => {
              handleLocaleChange(event.target.value as Locale);
            }}
          >
            {SUPPORTED_LOCALES.map((option) => (
              <option key={option} value={option}>
                {t(locale, "settings", `settings.languageTheme.languageOptions.${option}`)}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t(locale, "settings", "settings.languageTheme.themeLabel")} className="min-w-[160px]">
          <Select
            value={session.theme}
            disabled={mutation.isPending}
            onChange={(event) => {
              handleThemeChange(event.target.value as ThemePreference);
            }}
          >
            {THEME_OPTIONS.map((option) => (
              <option key={option} value={option}>
                {t(locale, "settings", `settings.languageTheme.themeOptions.${option}`)}
              </option>
            ))}
          </Select>
        </Field>
      </div>
      <p className="text-sm text-muted">{t(locale, "settings", "settings.languageTheme.hint")}</p>
      {mutation.isError && (
        <p role="alert" className="text-sm text-danger">
          {t(locale, "settings", "settings.languageTheme.errorNotice")}
        </p>
      )}
    </section>
  );
}

/** Tokens (T094): a route to WP17's Connect-your-AI page, never a second token UI. */
function TokensCard({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section className="flex flex-col gap-2 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-lg font-bold text-text">{t(locale, "settings", "settings.tokens.heading")}</h2>
      <p className="text-sm text-muted">{t(locale, "settings", "settings.tokens.body")}</p>
      {/* inline-flex min-h-11 items-center: WP23's tail sweep measured
          this at ~20px tall (below NFR-003's 44px floor). */}
      <a
        href={`${localePath(locale)}/connect`}
        className="inline-flex min-h-11 items-center text-sm font-medium text-accent-text"
      >
        {t(locale, "settings", "settings.tokens.link")}
      </a>
    </section>
  );
}

/**
 * Data rights (T094/T097): exactly two controls — download and delete,
 * nothing else. No consent toggles, pause control, forget-on-this-device
 * or consent history: all four are in `Privacy.dc.html` but out of scope
 * for v0 (PRD §12.1) — each would be a promise this release cannot keep,
 * since the data behind a consent doesn't exist yet. `id="data-rights"`
 * is WP12's account menu's anchor target (`nav-items.ts`'s
 * `accountMenuLinks` comment) — load-bearing, do not rename.
 */
function DataRightsSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section id="data-rights" className="flex flex-col gap-4 rounded-[18px] border border-border bg-surface p-6">
      <div className="flex flex-col gap-1">
        <h2 className="font-display text-xl font-bold text-text">
          {t(locale, "settings", "settings.dataRights.heading")}
        </h2>
        <p className="text-sm text-muted">{t(locale, "settings", "settings.dataRights.intro")}</p>
      </div>
      <ExportMyData locale={locale} />
      <div className="border-t border-border pt-4">
        <div className="flex flex-col gap-2">
          <h3 className="font-display text-lg font-semibold text-text">
            {t(locale, "settings", "settings.delete.heading")}
          </h3>
          <p className="text-sm text-muted">{t(locale, "settings", "settings.delete.body")}</p>
          <div>
            <DeleteAccount locale={locale} />
          </div>
        </div>
      </div>
    </section>
  );
}

/**
 * `useSession` (`GET /v1/me`) is itself allowlisted under the kill
 * switch (T097: it is sign-in's own route) and already cached by
 * `SessionProvider` above this page, so reading it here costs no extra
 * request and introduces no non-allowlisted dependency. While it is
 * still loading (normal first paint, not a kill-switch effect —
 * `AppShell`'s `SignedInGate` already blanks the whole shell for that
 * window), this renders only the heading rather than inventing a second
 * loading UI.
 */
export function SettingsView({ locale }: { readonly locale: Locale }): ReactElement {
  const session = useSession();

  if (!session.data) {
    return <h1 className="font-display text-3xl font-bold text-text">{t(locale, "settings", "settings.title")}</h1>;
  }

  return (
    <>
      <h1 className="font-display text-3xl font-bold text-text">{t(locale, "settings", "settings.title")}</h1>
      <LanguageThemeCard locale={locale} session={session.data} />
      <TokensCard locale={locale} />
      <DataRightsSection locale={locale} />
    </>
  );
}

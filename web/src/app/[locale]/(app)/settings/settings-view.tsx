"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { useSession } from "@/lib/queries/me";

import { AccountCard, H1, LanguageThemeCard, LinkCard, Page } from "./settings-cards";

/**
 * `useSession` (`GET /v1/me`) is itself allowlisted under the kill
 * switch (T097: it is sign-in's own route) and already cached by
 * `SessionProvider` above this page, so reading it here costs no extra
 * request and introduces no non-allowlisted dependency. While it is
 * still loading (normal first paint, not a kill-switch effect —
 * `AppShell`'s `SignedInGate` already blanks the whole shell for that
 * window), this renders only the heading rather than inventing a second
 * loading UI.
 *
 * The Privacy card carries `id="data-rights"`: before v1-33 the data rights lived on this page, so every old
 * `/settings#data-rights` link lands here and the card sends it on to the Privacy center (`/privacy-center`).
 *
 * The design's "Email" card (daily digest and its minimum score) is not built: the API has no field for either
 * (`PATCH /v1/me/settings` takes only locale and theme) and the digest is F10, outside v0.
 */
export function SettingsView({ locale }: { readonly locale: Locale }): ReactElement {
  const session = useSession();
  const title = <h1 className={H1}>{t(locale, "settings", "settings.title")}</h1>;

  if (!session.data) return <Page>{title}</Page>;

  return (
    <Page>
      {title}
      <AccountCard locale={locale} session={session.data} />
      <LanguageThemeCard locale={locale} session={session.data} />
      <div className="flex flex-wrap gap-4">
        <LinkCard
          id="data-rights"
          heading={t(locale, "settings", "settings.privacy.heading")}
          body={t(locale, "pause", "settingsPrivacyBody")}
          href={`${localePath(locale)}/privacy-center`}
          link={t(locale, "settings", "settings.privacy.link")}
        />
        <LinkCard
          heading={t(locale, "settings", "settings.tokens.heading")}
          body={t(locale, "settings", "settings.tokens.body")}
          href={`${localePath(locale)}/connect`}
          link={t(locale, "settings", "settings.tokens.link")}
        />
      </div>
    </Page>
  );
}

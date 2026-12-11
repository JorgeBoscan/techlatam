"use client";

import type { ReactElement, ReactNode } from "react";

import { DeleteAccount } from "@/components/app/account/delete-account";
import { ExportMyData } from "@/components/app/account/export";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { useSession } from "@/lib/queries/me";

import { AccountCard, CARD, ConsentsCard, DeviceContactCard, H2, LanguageThemeCard, LinkCard } from "./settings-cards";

/** Settings.dc.html `h1.tl-h1`: Space Grotesk 700, 34 px (30 on a phone), line height 1.1, -0.02em. */
const H1 = "m-0 font-display text-[30px] leading-[1.1] font-bold tracking-[-0.02em] text-text min-[641px]:text-[34px]";

/**
 * The page column (Settings.dc.html `main.tl-main` and its 20 px column): 1200 px wide, padding 32 / 24
 * (24 / 16 on a phone). The app shell's `<main>` has no container of its own.
 */
function Page({ children }: { readonly children: ReactNode }): ReactElement {
  return (
    <div className="mx-auto box-border w-full max-w-[1200px] px-4 py-6 min-[641px]:px-6 min-[641px]:py-8">
      <div className="flex flex-col gap-5">{children}</div>
    </div>
  );
}

/** One right with its sentence on the left and its control on the right (the Email card's row layout). */
function RightRow({
  title,
  body,
  last = false,
  children,
}: {
  readonly title: string;
  readonly body: string;
  readonly last?: boolean;
  readonly children: ReactNode;
}): ReactElement {
  return (
    <div
      className={`flex flex-wrap items-start justify-between gap-4 pt-4 ${last ? "" : "border-b border-border pb-4"}`}
    >
      <div className="flex min-w-[220px] flex-1 flex-col gap-1">
        <h3 className="m-0 text-[15px] font-semibold text-text">{title}</h3>
        <p className="m-0 text-[13px] leading-[1.6] text-muted">{body}</p>
      </div>
      {children}
    </div>
  );
}

/**
 * Data rights (T094/T097): exactly two controls — download and delete,
 * nothing else. No consent toggles, pause control, forget-on-this-device
 * or consent history: all four are in `Privacy.dc.html` but out of scope
 * for v0 (PRD §12.1) — each would be a promise this release cannot keep,
 * since the data behind a consent doesn't exist yet. `id="data-rights"`
 * is the account menu's "Privacy center" anchor and the Privacy card's target
 * (`nav-items.ts`'s `accountMenuLinks` comment) — load-bearing, do not rename.
 */
function DataRightsSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section id="data-rights" className={`${CARD} scroll-mt-[84px]`}>
      <div className="flex flex-col">
        <h2 className={`${H2} text-[20px]`}>{t(locale, "settings", "settings.dataRights.heading")}</h2>
        <p className="m-0 pt-2 text-sm leading-[1.6] text-muted">
          {t(locale, "settings", "settings.dataRights.intro")}
        </p>
        <RightRow
          title={t(locale, "settings", "settings.export.heading")}
          body={t(locale, "settings", "settings.export.body")}
        >
          <ExportMyData locale={locale} />
        </RightRow>
        <RightRow
          title={t(locale, "settings", "settings.delete.heading")}
          body={t(locale, "settings", "settings.delete.body")}
          last
        >
          <DeleteAccount locale={locale} />
        </RightRow>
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
          heading={t(locale, "settings", "settings.privacy.heading")}
          body={t(locale, "settings", "settings.privacy.body")}
          href={`${localePath(locale)}/settings#data-rights`}
          link={t(locale, "settings", "settings.privacy.link")}
        />
        <LinkCard
          heading={t(locale, "settings", "settings.tokens.heading")}
          body={t(locale, "settings", "settings.tokens.body")}
          href={`${localePath(locale)}/connect`}
          link={t(locale, "settings", "settings.tokens.link")}
        />
      </div>
      <ConsentsCard locale={locale} />
      <DeviceContactCard locale={locale} />
      <DataRightsSection locale={locale} />
    </Page>
  );
}

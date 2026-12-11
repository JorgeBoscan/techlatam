"use client";

import type { ReactElement, ReactNode } from "react";
import { useEffect, useState } from "react";

import { CheckboxRow } from "@/components/app/list/filters/checkbox-group";
import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { Field } from "@/components/ui/field";
import { Select } from "@/components/ui/select";
import { SwitchRow } from "@/components/ui/switch-row";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath, SUPPORTED_LOCALES } from "@/i18n/locales";
import { applyTheme, type ThemePreference } from "@/i18n/theme";
import { contactStore } from "@/lib/contact-store";
import { consentIsCurrent, useAIRunState, useGrantConsent, useWithdrawConsent } from "@/lib/queries/ai-run";
import { useUpdateSettings } from "@/lib/queries/me";
import type { components } from "@/types/api";

type Session = components["schemas"]["Session"];

const THEME_OPTIONS: readonly ThemePreference[] = ["system", "light", "dark"];

/** Settings.dc.html `.tl-card`: radius 18, `line` border, `surface` fill, padding 24 (16 on a phone). */
export const CARD = "box-border rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6";

/** The card heading: Space Grotesk 700, 1.2, -0.01em; 20 px, or 18 px on the two link cards. */
export const H2 = "m-0 font-display font-bold leading-[1.2] tracking-[-0.01em] text-text";

/** A card with its 14 px column of heading, content and notes (Settings.dc.html, first three cards). */
export function SettingsCard({
  heading,
  children,
}: {
  readonly heading: string;
  readonly children: ReactNode;
}): ReactElement {
  return (
    <section className={CARD}>
      <div className="flex flex-col gap-[14px]">
        <h2 className={`${H2} text-[20px]`}>{heading}</h2>
        {children}
      </div>
    </section>
  );
}

/**
 * Account (Settings.dc.html the `acc-email` input): the sign-in email, shown disabled with a lock. It is the Google
 * account's, so there is nothing to save here.
 */
export function AccountCard({ locale, session }: { readonly locale: Locale; readonly session: Session }): ReactElement {
  const hintId = "acc-email-hint";
  return (
    <SettingsCard heading={t(locale, "settings", "settings.account.heading")}>
      <div className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-4">
        <div className="flex min-w-0 flex-col gap-1.5">
          <label htmlFor="acc-email" className="text-[13px] font-semibold text-text">
            {t(locale, "settings", "settings.account.emailLabel")}
          </label>
          <span className="relative flex">
            <input
              id="acc-email"
              type="email"
              value={session.email}
              disabled
              readOnly
              aria-describedby={hintId}
              className="box-border h-[46px] min-w-0 flex-auto cursor-not-allowed rounded-[10px] border border-border bg-panel pr-10 pl-[14px] text-[15px] text-muted opacity-100"
            />
            <svg
              aria-hidden="true"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              strokeWidth={2}
              strokeLinecap="round"
              strokeLinejoin="round"
              className="pointer-events-none absolute top-1/2 right-[14px] -mt-2 size-4 text-muted"
            >
              <rect x="5" y="11" width="14" height="10" rx="2" />
              <path d="M8 11V7a4 4 0 0 1 8 0v4" />
            </svg>
          </span>
        </div>
      </div>
      <p id={hintId} className="m-0 text-[13px] leading-[1.55] text-muted">
        {t(locale, "settings", "settings.account.emailHint")}
      </p>
    </SettingsCard>
  );
}

/**
 * Language and theme (T094, §12): both are the signed-in **account**
 * value here, saved through `useUpdateSettings` (`PATCH
 * /v1/me/settings`) — allowlisted under the kill switch (T097) — so this
 * card never blocks on anything a paused service would reject. Changing
 * the language navigates to the same page under the new locale prefix
 * (this static site has no other way to re-render a page in a different
 * language); changing the theme also applies it immediately via
 * `theme.ts`'s existing `applyTheme`, for visual feedback while the
 * change is in flight.
 *
 * The selects are never `disabled` while a save is in flight (a disabled control drops keyboard focus);
 * a change made meanwhile is ignored, and the controlled value stays the saved one.
 */
export function LanguageThemeCard({
  locale,
  session,
}: {
  readonly locale: Locale;
  readonly session: Session;
}): ReactElement {
  const mutation = useUpdateSettings();
  const pending = mutation.isPending;

  function handleLocaleChange(next: Locale): void {
    if (pending) return;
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
    if (pending) return;
    applyTheme(next);
    mutation.mutate({ theme: next });
  }

  return (
    <SettingsCard heading={t(locale, "settings", "settings.languageTheme.heading")}>
      <div className="flex flex-wrap gap-6">
        <Field label={t(locale, "settings", "settings.languageTheme.languageLabel")}>
          <Select
            value={session.locale}
            aria-disabled={pending || undefined}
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
        <Field label={t(locale, "settings", "settings.languageTheme.themeLabel")}>
          <Select
            value={session.theme}
            aria-disabled={pending || undefined}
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
      <p className="m-0 text-[13px] leading-[1.6] text-muted">{t(locale, "settings", "settings.languageTheme.hint")}</p>
      {mutation.isError && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t(locale, "settings", "settings.languageTheme.errorNotice")}
        </p>
      )}
    </SettingsCard>
  );
}

/**
 * The link's look (`font-size: 14px`, `accent-text`, no underline: decided with the maintainer, 2026-12-05). Its tap area
 * is 44 px high without moving the layout. On desktop an invisible ::after grows it; on a phone the box itself is 44 px
 * (the repo's touch-target check measures boxes) and a 12 px negative margin above and below gives back the 24 px, so
 * the link takes one line in the flow as the design draws it. `relative` paints the box over the sentence above it,
 * which holds no control.
 */
const LINK = [
  "relative text-sm text-accent-text max-[640px]:-my-3 max-[640px]:inline-flex max-[640px]:min-h-11 max-[640px]:items-center",
  "min-[641px]:after:absolute min-[641px]:after:inset-x-0 min-[641px]:after:-inset-y-[14px] min-[641px]:after:content-['']",
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text",
].join(" ");

/**
 * One of the two link cards (Settings.dc.html, the last row): heading 18, a 14 px sentence and a 14 px link.
 */
export function LinkCard({
  heading,
  body,
  href,
  link,
}: {
  readonly heading: string;
  readonly body: string;
  readonly href: string;
  readonly link: string;
}): ReactElement {
  return (
    <section className={`${CARD} min-w-0 flex-[1_1_260px]`}>
      <div className="flex flex-col gap-2">
        <h2 className={`${H2} text-[18px]`}>{heading}</h2>
        <p className="m-0 text-sm leading-[1.6] text-muted">{body}</p>
        <a href={href} className={LINK}>
          {link}
        </a>
      </div>
    </section>
  );
}

/**
 * Consents (Privacy.dc.html:45): the monthly AI run, off until the person turns it on from the AI run page or here.
 * Turning it off deletes the stored CV content (`DELETE /v1/ai-run/consent`). The row is left out when the state can't
 * be read, so a switch never shows a consent it doesn't know.
 */
export function ConsentsCard({ locale }: { readonly locale: Locale }): ReactElement | null {
  const state = useAIRunState();
  const grant = useGrantConsent();
  const withdraw = useWithdrawConsent();
  if (!state.data) return null;
  const pending = grant.isPending || withdraw.isPending;
  return (
    <section className={CARD} data-testid="settings-consents">
      <div className="flex flex-col">
        <h2 className={`${H2} text-[20px]`}>{t(locale, "ai-run", "settings.consentsHeading")}</h2>
        <SwitchRow
          id="consent-ai-run"
          label={t(locale, "ai-run", "settings.aiRunLabel")}
          description={t(locale, "ai-run", "settings.aiRunBody")}
          checked={consentIsCurrent(state.data)}
          aria-disabled={pending || undefined}
          onCheckedChange={(on) => {
            if (pending) return;
            if (on) grant.mutate();
            else withdraw.mutate();
          }}
        />
        {(grant.isError || withdraw.isError) && (
          <p role="alert" className="m-0 text-sm text-danger">
            {t(locale, "ai-run", "settings.aiRunError")}
          </p>
        )}
      </div>
    </section>
  );
}

/**
 * Contact details on this device (Privacy.dc.html:46): where the contact details from a CV live (IndexedDB, encrypted)
 * and the two things a person can do about it: keep them only for this session, or forget them now.
 */
export function DeviceContactCard({ locale }: { readonly locale: Locale }): ReactElement {
  const [sessionOnly, setSessionOnly] = useState(false);
  const [forgotten, setForgotten] = useState(false);
  useEffect(() => {
    setSessionOnly(contactStore().getSessionOnly());
  }, []);
  return (
    <SettingsCard heading={t(locale, "ai-run", "settings.deviceHeading")}>
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "ai-run", "settings.deviceBody")}</p>
      <CheckboxRow
        compact={false}
        label={t(locale, "ai-run", "settings.sessionOnly")}
        checked={sessionOnly}
        onChange={(on) => {
          contactStore().setSessionOnly(on);
          setSessionOnly(on);
        }}
      />
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          className={PAGE_SECONDARY_BUTTON}
          onClick={() => {
            void contactStore()
              .forget()
              .then(() => {
                setForgotten(true);
              });
          }}
        >
          {t(locale, "ai-run", "settings.forget")}
        </button>
        <p role="status" className="m-0 text-sm text-muted">
          {forgotten ? t(locale, "ai-run", "settings.forgotten") : ""}
        </p>
      </div>
    </SettingsCard>
  );
}

"use client";

import type { ReactElement, ReactNode } from "react";
import { useEffect, useState } from "react";

import { DeleteAccount } from "@/components/app/account/delete-account";
import { ExportMyData } from "@/components/app/account/export";
import { CheckboxRow } from "@/components/app/list/filters/checkbox-group";
import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { SwitchRow } from "@/components/ui/switch-row";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { contactStore } from "@/lib/contact-store";
import { consentIsCurrent, useAIRunState, useGrantConsent, useWithdrawConsent } from "@/lib/queries/ai-run";

import { CARD, H1, H2, Page } from "../settings/settings-cards";
import { ConsentHistoryCard } from "./consent-history-card";
import { PauseSlot } from "./pause-slot";

/**
 * Consents (Privacy.dc.html:45): the monthly AI run, off until the person turns it on from the AI run page or here.
 * Turning it off deletes the stored CV content (`DELETE /v1/ai-run/consent`). The row is left out when the state can't
 * be read, so a switch never shows a consent it doesn't know. CV tailoring and CV statistics have no switch yet: those
 * features aren't built, so there is nothing to consent to (they show in the Consent history as "Not granted").
 */
function ConsentsCard({ locale }: { readonly locale: Locale }): ReactElement | null {
  const state = useAIRunState();
  const grant = useGrantConsent();
  const withdraw = useWithdrawConsent();
  if (!state.data) return null;
  const pending = grant.isPending || withdraw.isPending;
  return (
    <section className={CARD} data-testid="settings-consents">
      <div className="flex flex-col">
        <h2 className={`${H2} text-[20px]`}>{t(locale, "ai-run", "settings.consentsHeading")}</h2>
        {/* Privacy.dc.html draws a `line` rule under every consent row, the last one too. */}
        <div className="border-b border-border">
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
        </div>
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
function DeviceContactCard({ locale }: { readonly locale: Locale }): ReactElement {
  const [sessionOnly, setSessionOnly] = useState(false);
  const [forgotten, setForgotten] = useState(false);
  useEffect(() => {
    setSessionOnly(contactStore().getSessionOnly());
  }, []);
  return (
    <section className={CARD}>
      <div className="flex flex-col gap-3">
        <h2 className={`${H2} text-[20px]`}>{t(locale, "ai-run", "settings.deviceHeading")}</h2>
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
      </div>
    </section>
  );
}

/** A 18 px card of the drawn row: heading, a 14 px sentence and one control (Privacy.dc.html:48, `flex: 1 1 260px`). */
function ActionCard({
  heading,
  body,
  children,
}: {
  readonly heading: string;
  readonly body: string;
  readonly children: ReactNode;
}): ReactElement {
  return (
    <section className={`${CARD} min-w-0 flex-[1_1_260px]`}>
      <div className="flex flex-col gap-[10px]">
        <h2 className={`${H2} text-[18px]`}>{heading}</h2>
        <p className="m-0 text-sm leading-[1.6] text-muted">{body}</p>
        <div className="flex flex-wrap items-center gap-3">{children}</div>
      </div>
    </section>
  );
}

/** Delete my account (Privacy.dc.html:52): a section with a `danger` border, radius 18, padding 20, and no fill. */
function DeleteSection({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <section className="box-border flex flex-col gap-[10px] rounded-[18px] border border-danger p-5">
      <h2 className={`${H2} text-[18px]`}>{t(locale, "settings", "settings.delete.heading")}</h2>
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "settings", "settings.delete.body")}</p>
      <div>
        <DeleteAccount locale={locale} />
      </div>
    </section>
  );
}

/**
 * The Privacy center (Privacy.dc.html, F21): every right a person has over their data, in the drawn order. The reads it
 * makes (`GET /v1/me`, `/v1/me/consents`) and the two actions (export, delete) are the account's own data rights, so
 * they keep working while the service is paused; the Consents switch reads `GET /v1/ai-run`, which isn't allowlisted,
 * so it is left out then.
 */
export function PrivacyCenterView({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <Page>
      <div className="flex flex-col gap-1.5">
        <h1 className={H1}>{t(locale, "privacy", "privacy.title")}</h1>
        <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(locale, "privacy", "privacy.intro")}</p>
      </div>
      <ConsentsCard locale={locale} />
      <DeviceContactCard locale={locale} />
      <div className="flex flex-wrap gap-4">
        <ActionCard
          heading={t(locale, "settings", "settings.export.heading")}
          body={t(locale, "settings", "settings.export.body")}
        >
          <ExportMyData locale={locale} />
        </ActionCard>
        <PauseSlot />
      </div>
      <ConsentHistoryCard locale={locale} />
      <DeleteSection locale={locale} />
      <p className="m-0 text-[13px] leading-[1.6] text-muted">
        {t(locale, "privacy", "privacy.footer.before")}
        <a href={`mailto:${t(locale, "privacy", "privacy.footer.email")}`} className="text-accent-text underline">
          {t(locale, "privacy", "privacy.footer.email")}
        </a>
        {t(locale, "privacy", "privacy.footer.after")}
      </p>
    </Page>
  );
}

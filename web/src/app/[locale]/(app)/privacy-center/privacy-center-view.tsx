"use client";

import type { ReactElement, ReactNode } from "react";

import { DeleteAccount } from "@/components/app/account/delete-account";
import { ExportMyData } from "@/components/app/account/export";
import { SwitchRow } from "@/components/ui/switch-row";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import {
  type AIRunState,
  consentIsCurrent,
  useAIRunState,
  useGrantConsent,
  useWithdrawConsent,
} from "@/lib/queries/ai-run";
import {
  type CVStatisticsConsent,
  cvStatisticsConsentIsCurrent,
  useCVStatisticsState,
  useGrantCVStatisticsConsent,
  useWithdrawCVStatisticsConsent,
} from "@/lib/queries/cv-statistics";
import {
  tailoringConsentIsCurrent,
  type TailoringState,
  useGrantTailoringConsent,
  useTailoringState,
  useWithdrawTailoringConsent,
} from "@/lib/queries/tailor";

import { CARD, H1, H2, Page } from "../settings/settings-cards";
import { ConsentHistoryCard } from "./consent-history-card";
import { DeviceContactCard } from "./device-contact-card";
import { PauseSlot } from "./pause-slot";

interface ConsentRowProps {
  readonly id: string;
  readonly label: string;
  readonly description: string;
  readonly checked: boolean;
  readonly pending: boolean;
  readonly onChange: (on: boolean) => void;
}

/** One drawn consent row (Privacy.dc.html:45): a `line` rule under it, the last one too. */
function ConsentRow({ id, label, description, checked, pending, onChange }: ConsentRowProps): ReactElement {
  return (
    <div className="border-b border-border">
      <SwitchRow
        id={id}
        label={label}
        description={description}
        checked={checked}
        aria-disabled={pending || undefined}
        onCheckedChange={(on) => {
          if (!pending) onChange(on);
        }}
      />
    </div>
  );
}

const TAILOR_NS = "tailor-consent";
const ROW_ERROR = "m-0 text-sm text-danger";

/** The monthly AI run row. Its state comes from the card (one read per state); the row keeps its own mutations. */
function AiRunRow({ locale, state }: { readonly locale: Locale; readonly state: AIRunState }): ReactElement {
  const grant = useGrantConsent();
  const withdraw = useWithdrawConsent();
  return (
    <>
      <ConsentRow
        id="consent-ai-run"
        label={t(locale, "ai-run", "settings.aiRunLabel")}
        description={t(locale, "ai-run", "settings.aiRunBody")}
        checked={consentIsCurrent(state)}
        pending={grant.isPending || withdraw.isPending}
        onChange={(on) => {
          if (on) grant.mutate();
          else withdraw.mutate();
        }}
      />
      {(grant.isError || withdraw.isError) && (
        <p role="alert" className={ROW_ERROR}>
          {t(locale, "ai-run", "settings.aiRunError")}
        </p>
      )}
    </>
  );
}

/** The CV tailoring row (v1-37): on only while the consent is granted at the current text version. */
function TailoringRow({ locale, state }: { readonly locale: Locale; readonly state: TailoringState }): ReactElement {
  const grant = useGrantTailoringConsent();
  const withdraw = useWithdrawTailoringConsent();
  return (
    <>
      <ConsentRow
        id="consent-tailoring"
        label={t(locale, TAILOR_NS, "switch.label")}
        description={t(locale, TAILOR_NS, "switch.description")}
        checked={tailoringConsentIsCurrent(state)}
        pending={grant.isPending || withdraw.isPending}
        onChange={(on) => {
          if (on) grant.mutate();
          else withdraw.mutate();
        }}
      />
      {(grant.isError || withdraw.isError) && (
        <p role="alert" className={ROW_ERROR}>
          {t(locale, TAILOR_NS, "error")}
        </p>
      )}
    </>
  );
}

/** The CV statistics row (v1-45, `t3`): on only while the consent is granted at the current text version. */
function CvStatisticsRow({
  locale,
  state,
}: {
  readonly locale: Locale;
  readonly state: CVStatisticsConsent;
}): ReactElement {
  const grant = useGrantCVStatisticsConsent();
  const withdraw = useWithdrawCVStatisticsConsent();
  return (
    <>
      <ConsentRow
        id="consent-cv-statistics"
        label={t(locale, "privacy", "privacy.cvStatistics.label")}
        description={t(locale, "privacy", "privacy.cvStatistics.description")}
        checked={cvStatisticsConsentIsCurrent(state)}
        pending={grant.isPending || withdraw.isPending}
        onChange={(on) => {
          if (on) grant.mutate();
          else withdraw.mutate();
        }}
      />
      {(grant.isError || withdraw.isError) && (
        <p role="alert" className={ROW_ERROR}>
          {t(locale, "privacy", "privacy.cvStatistics.error")}
        </p>
      )}
    </>
  );
}

/**
 * Consents (Privacy.dc.html:45): the monthly AI run, CV tailoring and CV statistics, each off until the person turns it
 * on (the first two also from the AI run and Tailoring pages). Turning the AI run off deletes the stored CV content
 * (`DELETE /v1/ai-run/consent`); turning tailoring or CV statistics off withdraws that consent. A row is left out when
 * its state can't be read, so a switch never shows a consent it doesn't know.
 */
function ConsentsCard({ locale }: { readonly locale: Locale }): ReactElement | null {
  const aiRun = useAIRunState();
  const tailoring = useTailoringState();
  const cvStatistics = useCVStatisticsState();
  if (!aiRun.data && !tailoring.data && !cvStatistics.data) return null;
  return (
    <section className={CARD} data-testid="settings-consents">
      <div className="flex flex-col">
        <h2 className={`${H2} text-[20px]`}>{t(locale, "ai-run", "settings.consentsHeading")}</h2>
        {aiRun.data ? <AiRunRow locale={locale} state={aiRun.data} /> : null}
        {tailoring.data ? <TailoringRow locale={locale} state={tailoring.data} /> : null}
        {cvStatistics.data ? <CvStatisticsRow locale={locale} state={cvStatistics.data} /> : null}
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
 * The Privacy center (Privacy.dc.html, F21): every right a person has over their data, in the drawn order. While the
 * service is paused it still works (v1-46): the reads (`GET /v1/me`, `/v1/me/consents` and the three consent states),
 * the three withdrawals and the actions (export, delete, pause) are allowlisted, and the app shell does not send this
 * page to the maintenance page. A grant is refused with 503 `service_paused`: its row shows its usual error and the
 * switch stays off. `GET /v1/me/profile`, read by the shell for the sign-in landing, is refused too and nothing shows it.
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

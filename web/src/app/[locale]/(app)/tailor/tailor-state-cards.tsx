"use client";

import type { ReactElement } from "react";

import { FormCard } from "@/components/app/forms/form-kit";
import { CheckboxRow } from "@/components/app/list/filters/checkbox-group";
import { PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { formatDate } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { useAIRunState } from "@/lib/queries/ai-run";
import { useGrantTailoringConsent } from "@/lib/queries/tailor";

import { joinNames } from "../ai-run/ai-run-format";
import { LABEL, LINK } from "./tailor-cards";
import type { TailorCard } from "./tailor-state";

const H2 = "m-0 font-display text-lg font-bold leading-[1.2] tracking-[-0.01em] text-text";

type Key = Parameters<typeof t<"tailor">>[2];
type ConsentKey = Parameters<typeof t<"tailor-consent">>[2];

/** What a state card's action does: a link, or a button that tries again. */
export type CardAction =
  { readonly kind: "link"; readonly href: string } | { readonly kind: "retry"; readonly onClick: () => void };

/** Where each card's action leads; the job's own page for the ones that only wait for next month. */
export function actionFor(
  locale: Locale,
  card: TailorCard,
  jobId: string | undefined,
  retry: () => void,
): CardAction | undefined {
  const job = jobId ? `${localePath(locale)}/jobs?id=${encodeURIComponent(jobId)}` : `${localePath(locale)}/today`;
  const actions: Partial<Record<TailorCard, CardAction>> = {
    noCv: { kind: "link", href: `${localePath(locale)}/ai-run` },
    used: { kind: "link", href: job },
    budget: { kind: "link", href: job },
    paused: { kind: "link", href: job },
    unavailable: { kind: "retry", onClick: retry },
    error: { kind: "retry", onClick: retry },
    running: { kind: "retry", onClick: retry },
    notFound: { kind: "link", href: `${localePath(locale)}/today` },
  };
  // eslint-disable-next-line security/detect-object-injection -- `card` is this module's closed union.
  return actions[card];
}

/**
 * Built from the AI run's state cards (AIRunStates.dc.html:44-49), which is the nearest drawn pattern: a small accent
 * label, then a card whose text block is `flex 1 1 360px` and whose action sits at its right, wrapping below at 390 px.
 */
export function TailorStateCard({
  locale,
  card,
  action,
  date,
}: Readonly<{
  locale: Locale;
  card: TailorCard;
  action?: CardAction | undefined;
  date?: string | undefined;
}>): ReactElement {
  const key = (name: string): Key => `states.${card}.${name}` as Key;
  return (
    <div
      className="flex flex-col gap-4"
      data-testid={`tailor-card-${card}`}
      role={card === "loading" ? "status" : undefined}
    >
      <span className={LABEL}>{t(locale, "tailor", key("label"))}</span>
      <FormCard>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex min-w-0 flex-[1_1_360px] flex-col gap-1">
            <strong className="text-text">{t(locale, "tailor", key("title"))}</strong>
            <p className="m-0 text-sm leading-[1.6] text-muted">
              {t(locale, "tailor", key("body"), { date: date ?? "" })}
            </p>
          </div>
          {action?.kind === "link" && (
            <a href={action.href} className={`${PAGE_SECONDARY_BUTTON} no-underline`}>
              {t(locale, "tailor", key("action"))}
            </a>
          )}
          {action?.kind === "retry" && (
            <button type="button" className={PAGE_SECONDARY_BUTTON} onClick={action.onClick}>
              {t(locale, "tailor", key("action"))}
            </button>
          )}
        </div>
      </FormCard>
    </div>
  );
}

/** The day the allowance comes back, in the viewer's language; the server names the instant (the 1st, UTC). */
export function resetDay(locale: Locale, instant: string): string {
  return formatDate(locale, new Date(instant), { dateStyle: "medium", timeZone: "UTC" });
}

/**
 * The consent to CV tailoring, built from the AI run's consent card (AIRun.dc.html:45): the box is never ticked for the
 * person, and ticking it is what records the consent (one consent per purpose). The text names who processes the CV.
 */
export function TailorConsentCard({ locale }: Readonly<{ locale: Locale }>): ReactElement {
  const grant = useGrantTailoringConsent();
  const names = useAIRunState().data?.processor.hosts.map((host) => host.name) ?? [];
  const text = (key: ConsentKey, params?: { hosts: string }): string => t(locale, "tailor-consent", key, params);
  const hosts = names.length > 0 ? joinNames(locale, names) : text("hostsFallback");
  return (
    <FormCard data-testid="tailor-consent">
      <div className="flex flex-col gap-3">
        <h2 className={H2}>{text("heading")}</h2>
        <p className="m-0 text-sm leading-[1.6] text-muted">{text("body", { hosts })}</p>
        <CheckboxRow
          compact={false}
          label={text("checkbox")}
          checked={grant.isPending}
          onChange={(checked) => {
            if (checked && !grant.isPending) grant.mutate();
          }}
        />
        {grant.isError && (
          <p role="alert" className="m-0 text-sm text-danger">
            {text("error")}
          </p>
        )}
        <a href={`${localePath(locale)}/privacy`} className={LINK}>
          {text("policy")}
        </a>
      </div>
    </FormCard>
  );
}

"use client";

import type { ReactElement, ReactNode } from "react";
import { useId } from "react";

import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { type ApplyKit, useApplyKit } from "@/lib/queries/reports";
import type { components } from "@/types/api";

import { buttonClass, OpenPostingLink, SetStatusButton } from "./job-detail-parts";
import { kitLabel } from "./kit-label";

type Job = components["schemas"]["Job"];
type KitItem = components["schemas"]["KitItem"];

/** One column of the card (JobDetail.dc.html: `flex: 1 1 260px`, a 14 / 600 heading and its rows). */
function Column({
  title,
  gap,
  children,
}: {
  readonly title: string;
  readonly gap: string;
  readonly children: ReactNode;
}): ReactElement {
  const id = useId();
  return (
    <div role="group" aria-labelledby={id} className={`flex min-w-0 flex-[1_1_260px] flex-col ${gap}`}>
      <strong id={id} className="text-sm text-text">
        {title}
      </strong>
      {children}
    </div>
  );
}

/** The render's rows are plain checkboxes (36 px high; 44 on a phone, where every target is built at 44 or more): ticked for what the person meets, unticked for the rest. */
function Items({
  items,
  checked,
  locale,
}: {
  readonly items: readonly KitItem[];
  readonly checked: boolean;
  readonly locale: Locale;
}): ReactElement {
  return (
    <>
      {items.map((item) => (
        <label
          key={`${item.kind}:${item.label}`}
          className="flex min-h-11 cursor-pointer min-[641px]:min-h-9 items-center gap-2.5 text-sm text-text"
        >
          <input
            type="checkbox"
            defaultChecked={checked}
            className="m-0 size-[18px] flex-none cursor-pointer accent-accent"
          />
          <span className="min-w-0 wrap-anywhere">{kitLabel(locale, item)}</span>
        </label>
      ))}
    </>
  );
}

/**
 * The Apply kit's three lists (F13), in the render's order: what the person meets, what is missing or to confirm, and
 * the questions the source asks. A list with nothing in it is not drawn. Every label is plain text (job text is
 * untrusted); the `checklist` steps are not part of the render and are not shown.
 */
export function ApplyKitSections({
  kit,
  locale,
}: {
  readonly kit: ApplyKit;
  readonly locale: Locale;
}): ReactElement | null {
  if (kit.meets.length + kit.to_confirm.length + kit.questions.length === 0) return null;
  return (
    <div className="flex flex-wrap gap-6">
      {kit.meets.length > 0 && (
        <Column title={t(locale, "job", "detail.applyKitMeets")} gap="gap-1">
          <Items items={kit.meets} checked locale={locale} />
        </Column>
      )}
      {kit.to_confirm.length > 0 && (
        <Column title={t(locale, "job", "detail.applyKitToConfirm")} gap="gap-1">
          <Items items={kit.to_confirm} checked={false} locale={locale} />
        </Column>
      )}
      {kit.questions.length > 0 && (
        <Column title={t(locale, "job", "detail.applyKitQuestions")} gap="gap-1.5">
          <ol className="m-0 flex list-none flex-col gap-1.5 p-0">
            {kit.questions.map((question, index) => (
              <li key={`${String(index)}:${question.label}`} className="text-sm leading-[1.6] wrap-anywhere text-text">
                {`${String(index + 1)}. ${question.label}`}
              </li>
            ))}
          </ol>
        </Column>
      )}
    </div>
  );
}

/**
 * The Apply kit card's content: the intro, the kit's lists, then the actions. techlatam never submits an application,
 * so every action only prepares. If the kit can't be loaded the intro and the actions stay: they need nothing from it.
 */
export function ApplyKitBody({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  const kit = useApplyKit(job.id);
  return (
    <>
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "job", "detail.applyKitIntro")}</p>
      {kit.data && <ApplyKitSections kit={kit.data} locale={locale} />}
      {kit.isError && (
        <p role="alert" className="m-0 text-sm text-danger">
          {t(locale, "job", "detail.applyKitError")}
        </p>
      )}
      <div className="flex flex-wrap gap-3">
        <OpenPostingLink job={job} label={t(locale, "job", "detail.openOfficialPosting")} size="large" />
        <a
          href={`${localePath(locale)}/tailor?id=${encodeURIComponent(job.id)}`}
          className={buttonClass("large", "secondary")}
        >
          {t(locale, "tailor", "entry.link")}
        </a>
        <SetStatusButton
          job={job}
          target="applied"
          label={t(locale, "job", "detail.markApplied")}
          size="large"
          locale={locale}
        />
      </div>
    </>
  );
}

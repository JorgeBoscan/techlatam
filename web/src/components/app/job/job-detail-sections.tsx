"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { OpenPostingLink, SetStatusButton } from "./job-detail-parts";
import { JobScore } from "./job-score";

type Job = components["schemas"]["Job"];
type Analysis = components["schemas"]["Analysis"];

/** The posting's 500-character summary, as plain text only (job text is untrusted: no markup, ever). */
export function PostingSummary({ summary }: { readonly summary: string }): ReactElement {
  return <p className="m-0 text-sm leading-[1.6] text-muted">{summary}</p>;
}

/** The score ring with its Confidence line, beside the reason (JobDetail.dc.html, both widths). */
export function AnalysisHeadline({
  analysis,
  locale,
  gap = "gap-4",
}: {
  readonly analysis: Analysis;
  readonly locale: Locale;
  readonly gap?: string;
}): ReactElement {
  return (
    <div className={`flex items-center ${gap}`}>
      <JobScore analysis={analysis} locale={locale} />
      <p className="m-0 min-w-0 text-sm leading-[1.6] wrap-anywhere text-text">{analysis.why}</p>
    </div>
  );
}

/** The Apply kit's intro and actions: TechLatam never submits an application, so every action only prepares. */
export function ApplyKitBody({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  return (
    <>
      <p className="m-0 text-sm leading-[1.6] text-muted">{t(locale, "job", "detail.applyKitIntro")}</p>
      <div className="flex flex-wrap gap-3">
        <OpenPostingLink job={job} label={t(locale, "job", "detail.openOfficialPosting")} size="large" />
        <SetStatusButton
          jobId={job.id}
          target="applied"
          label={t(locale, "job", "detail.markApplied")}
          size="large"
          locale={locale}
        />
      </div>
    </>
  );
}

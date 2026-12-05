"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobAnalysisBreakdown } from "./job-analysis-breakdown";
import { BackLink, DetailCard, Eyebrow, JobSourceTag, OpenPostingLink } from "./job-detail-parts";
import { AnalysisHeadline, ApplyKitBody, PostingSummary } from "./job-detail-sections";
import { companyLine, hasFacts, JobFactRows } from "./job-facts";
import { JobStatusSelect } from "./job-status-select";

type Job = components["schemas"]["Job"];

/**
 * The desktop layout of `docs/design/pages/JobDetail.dc.html` (`tl-only-d`): the back link, the header row, two cards
 * ("From the posting", "Our analysis") and the Apply kit.
 *
 * The render also lists posting facts (location, work mode, salary, hiring model, languages, seniority, skills,
 * posted date), the Apply kit's "You meet" / "Missing" lists and its application questions, and a "Tailor my CV" link.
 * The contract's `Job` carries none of them and the CV tailoring page is not built, so none is drawn here (reported
 * as backend gaps in the checklist) rather than invented.
 */
export function JobDetailDesktop({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  return (
    <div className="mx-auto box-border flex w-full max-w-[1200px] flex-col gap-5 px-6 py-8">
      <BackLink locale={locale} label={t(locale, "job", "detail.backLink")} />
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-2">
          <h1 className="m-0 font-display text-[36px] leading-[1.1] font-bold tracking-[-0.02em] wrap-anywhere text-text">
            {job.title}
          </h1>
          <p className="m-0 text-base leading-[1.6] wrap-anywhere text-muted">{companyLine(job, locale)}</p>
          <JobSourceTag source={job.source} locale={locale} />
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <JobStatusSelect job={job} locale={locale} />
          <OpenPostingLink job={job} label={t(locale, "job", "detail.openPosting")} size="small" />
        </div>
      </div>
      <div className="flex flex-wrap items-start gap-4">
        {(job.summary ?? hasFacts(job)) && (
          <DetailCard className="flex-[1_1_460px]">
            <div className="flex flex-col gap-4">
              <Eyebrow>{t(locale, "job", "detail.fromPosting")}</Eyebrow>
              <JobFactRows job={job} locale={locale} />
              {job.summary && <PostingSummary summary={job.summary} />}
            </div>
          </DetailCard>
        )}
        {job.analysis && (
          <DetailCard className="flex-[1_1_400px]">
            <div className="flex flex-col gap-3.5">
              <Eyebrow>{t(locale, "job", "analysis.heading")}</Eyebrow>
              <AnalysisHeadline analysis={job.analysis} locale={locale} />
              <JobAnalysisBreakdown analysis={job.analysis} locale={locale} />
            </div>
          </DetailCard>
        )}
      </div>
      <DetailCard>
        <div className="flex flex-col gap-3.5">
          <h2 className="m-0 font-display text-xl leading-[1.2] font-bold tracking-[-0.01em] text-text">
            {t(locale, "job", "detail.applyKit")}
          </h2>
          <ApplyKitBody job={job} locale={locale} />
        </div>
      </DetailCard>
    </div>
  );
}

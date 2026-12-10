"use client";

import type { ReactElement, ReactNode } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { ApplyKitBody } from "./apply-kit";
import { JobAnalysisBreakdown } from "./job-analysis-breakdown";
import { BackLink, JobSourceTag, OpenPostingLink, SetStatusButton } from "./job-detail-parts";
import { AnalysisHeadline, PostingSummary } from "./job-detail-sections";
import { companyLine, hasFacts, JobFactRows } from "./job-facts";
import { JobStatusSelect } from "./job-status-select";
import { ReportJob } from "./report-dialog";

type Job = components["schemas"]["Job"];

/**
 * One collapsible section (`details`/`summary`, the design's accordion). The summary is drawn 32 px high; it is built 44 px
 * high with a -6 px margin on each side, so its tap area is 44 and nothing moves. `relative` paints it above the
 * content, which the bottom margin pulls 6 px up under it.
 */
function Section({
  title,
  open = false,
  children,
}: {
  readonly title: string;
  readonly open?: boolean;
  readonly children: ReactNode;
}): ReactElement {
  return (
    <details open={open} className="border-t border-border pt-2.5">
      <summary className="relative -my-1.5 flex min-h-11 cursor-pointer list-none items-center font-semibold marker:content-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text [&::-webkit-details-marker]:hidden">
        {title}
      </summary>
      <div className="flex flex-col gap-3.5 pt-3">{children}</div>
    </details>
  );
}

/**
 * The phone layout of `docs/design/pages/JobDetail.dc.html` (`tl-only-p`): back link, title, company, source tag, the
 * score ring beside its reason, three accordions (Score breakdown open) and a sticky bar with Open posting and Save.
 * The render draws placeholder boxes inside the accordions ("Breakdown bars", "Posting details", "Checklist and
 * questions"); they hold the same content as the desktop cards, and the Status control, which the phone render does not
 * show, is kept so a phone user can still set every status (built from the same select as the desktop's).
 */
export function JobDetailPhone({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  return (
    <div className="flex flex-col gap-3.5 p-4">
      <BackLink locale={locale} label={t(locale, "account", "nav.today")} />
      <h1 className="m-0 font-display text-[26px] leading-[1.1] font-bold tracking-[-0.02em] wrap-anywhere text-text">
        {job.title}
      </h1>
      <p className="m-0 text-sm leading-[1.6] wrap-anywhere text-muted">{companyLine(job, locale)}</p>
      <JobSourceTag source={job.source} locale={locale} company={job.company} fill />
      <div className="flex flex-wrap items-center gap-2">
        <JobStatusSelect job={job} locale={locale} />
      </div>
      {job.analysis && <AnalysisHeadline analysis={job.analysis} locale={locale} gap="gap-3" />}
      {job.analysis && (
        <Section title={t(locale, "job", "analysis.breakdownHeading")} open>
          <JobAnalysisBreakdown analysis={job.analysis} locale={locale} />
        </Section>
      )}
      {(job.summary ?? hasFacts(job)) && (
        <Section title={t(locale, "job", "detail.fromPosting")}>
          <JobFactRows job={job} locale={locale} />
          {job.summary && <PostingSummary summary={job.summary} />}
        </Section>
      )}
      <Section title={t(locale, "job", "detail.applyKit")}>
        <ApplyKitBody job={job} locale={locale} />
      </Section>
      <ReportJob jobId={job.id} locale={locale} reportedAt={job.reported_at} />
      <div className="sticky bottom-[calc(4rem+1px+env(safe-area-inset-bottom))] flex gap-2 border-t border-border bg-surface py-3">
        <OpenPostingLink job={job} label={t(locale, "job", "detail.openPosting")} size="large" tone="primary" />
        <SetStatusButton
          job={job}
          target="saved"
          label={t(locale, "job", "card.save")}
          doneLabel={t(locale, "job", "status.saved")}
          size="large"
          locale={locale}
        />
      </div>
    </div>
  );
}

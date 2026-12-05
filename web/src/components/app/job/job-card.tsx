import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobCardActions } from "./job-card-actions";
import { cardCompanyLine, JobPills } from "./job-facts";
import { JobScore } from "./job-score";
import { SourceTag } from "./source-badge";

type Job = components["schemas"]["Job"];

/**
 * The one job card, from `docs/design/pages/Today.dc.html`: the desktop card (radius 18, padding 24: title and
 * company, the "Why:" line, the source tag; the score ring; the action column) or, with `phone`, the phone card
 * (radius 16, padding 14: title, company and a 52 px ring; the why line; a footer with the source tag and the icon
 * actions). Today picks `phone` from the viewport; the layouts are separate trees, so only one is ever mounted.
 *
 * The design's pills (work mode and place, eligibility, salary) and the phone's "Company · mode" line come from the
 * job's own facts; a fact the job lacks is not drawn. Skills have no field, so those pills stay undrawn.
 *
 * Every other screen that needs a job card (applications) takes this one, so the source disclosure (FR-035) holds
 * everywhere a card appears: `job.source` is required by the contract and `SourceTag` takes it as a required prop,
 * so no path through here renders a job without its source.
 *
 * The title is a plain `<a href>`, never `next/link`: a full-document navigation is what makes Today's scroll
 * restoration `pagehide` listener fire (`use-scroll-restoration.ts`).
 */
export function JobCard({
  job,
  locale,
  phone = false,
  country,
}: {
  readonly job: Job;
  readonly locale: Locale;
  readonly phone?: boolean;
  /** The list response's country, for the "[Country] eligible" pill. */
  readonly country?: string | undefined;
}): ReactElement {
  const detailHref = `${localePath(locale)}/jobs?id=${encodeURIComponent(job.id)}`;
  const analysis = job.analysis;

  if (phone) {
    return (
      <article className="flex flex-col gap-2.5 rounded-2xl border border-border bg-surface p-3.5">
        <div className="flex items-start gap-3">
          {/* min-h-11: the design's title block is about 40 px; this is the one tap target of the job, so it is 44. */}
          <a
            href={detailHref}
            className="flex min-h-11 min-w-0 flex-1 flex-col justify-center gap-0.5 text-[16px] leading-[1.3] font-semibold wrap-anywhere text-text no-underline"
          >
            {job.title}
            <span className="text-[13px] leading-normal font-normal text-muted">{cardCompanyLine(job, locale)}</span>
          </a>
          {analysis && <JobScore analysis={analysis} locale={locale} compact />}
        </div>
        {analysis && <p className="m-0 text-[13px] leading-normal text-text">{analysis.why}</p>}
        <div className="flex items-center justify-between gap-2 border-t border-border pt-2.5">
          <SourceTag source={job.source} locale={locale} compact />
          <JobCardActions job={job} locale={locale} phone />
        </div>
      </article>
    );
  }

  return (
    <article className="flex flex-wrap items-start gap-5 rounded-[18px] border border-border bg-surface p-6">
      <div className="flex min-w-0 flex-[999_1_420px] flex-col gap-2.5">
        <div className="flex flex-wrap items-baseline gap-2">
          {/*
            Padding grows the link's own box to 49.5 px; the negative margin cancels it, so the design's layout is
            untouched. The extra overlaps only the "Why" line below, which is not interactive.
          */}
          <a href={detailHref} className="-my-3 py-3 text-[17px] font-semibold wrap-anywhere text-text hover:underline">
            {job.title}
          </a>
          <span className="text-sm text-muted">{job.company}</span>
        </div>
        <JobPills job={job} locale={locale} country={country} />
        {analysis && (
          <p className="m-0 text-sm leading-[1.6] text-muted">
            {t(locale, "job", "analysis.why", { why: analysis.why })}
          </p>
        )}
        <SourceTag source={job.source} locale={locale} />
      </div>
      {analysis && <JobScore analysis={analysis} locale={locale} />}
      <JobCardActions job={job} locale={locale} />
    </article>
  );
}

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobCardActions } from "./job-card-actions";
import { JobScore } from "./job-score";
import { SourceBadge } from "./source-badge";

type Job = components["schemas"]["Job"];

/**
 * The one job card (T077), built from the card in
 * `docs/design/pages/Today.dc.html`. Today (`job-list-body.tsx`, WP14's
 * file — this WP's review cycle 2 swapped WP14's placeholder
 * `JobCardSeam` for this component and deleted the seam; see this WP's
 * handover note) renders jobs through this component. There is no
 * second card implementation anywhere in this lane; any later screen
 * that needs a job card (onboarding, My applications) should import
 * this one rather than build a second, so the source-disclosure
 * guarantee (FR-035) stays true everywhere a job card appears instead
 * of only on Today.
 *
 * The title is a plain `<a href>`, never `next/link`: a full-document
 * navigation is what makes Today's scroll-restoration `pagehide`
 * listener fire at all (`use-scroll-restoration.ts`'s own comment to
 * this WP) — swapping this for a client-side transition would make that
 * feature go silently inert.
 *
 * `job.source` is required by the contract and `SourceBadge` takes it
 * as a required prop, so there is no code path through this component
 * that can render a job without disclosing its source.
 */
export function JobCard({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  const detailHref = `${localePath(locale)}/jobs?id=${encodeURIComponent(job.id)}`;

  return (
    <article className="flex flex-wrap items-start gap-5 rounded-[18px] border border-border bg-surface p-6">
      <div className="flex min-w-0 flex-[999_1_320px] flex-col gap-2.5">
        <div className="flex flex-wrap items-baseline gap-2">
          {/* min-h-11: WP23 FIX 2 — measured at 24px tall before this fix (touch.ts /
              e2e/specs/applications.spec.ts's touch-target sweep). WCAG 2.2 SC 2.5.5
              Target Size (Enhanced)'s "Inline" exception (a target inside a sentence
              or block of text) does not cover this link: it is a card's standalone
              title/heading-level link, not a run of hyperlinked text inside flowing
              prose, so enlarging it costs nothing adjacent the way enlarging an inline
              hyperlink would. This `<a>` is a flex item of its parent (`flex
              flex-wrap items-baseline gap-2`), which blockifies it per the flexbox
              spec, so `min-height` takes effect here exactly as it already does on
              `source-badge.tsx`'s own link. */}
          <a href={detailHref} className="wrap-anywhere min-h-11 font-semibold text-text hover:underline">
            {job.title}
          </a>
          <span className="text-sm text-muted">{job.company}</span>
        </div>
        {job.summary && <p className="line-clamp-3 text-sm text-muted">{job.summary}</p>}
        {job.analysis && (
          <p className="text-sm text-text">{t(locale, "job", "analysis.why", { why: job.analysis.why })}</p>
        )}
        <SourceBadge source={job.source} locale={locale} />
      </div>
      {job.analysis && <JobScore analysis={job.analysis} locale={locale} />}
      <JobCardActions job={job} locale={locale} />
    </article>
  );
}

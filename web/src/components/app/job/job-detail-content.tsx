import type { ReactElement } from "react";

import { Breadcrumbs } from "@/components/public/breadcrumbs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobAnalysisBreakdown } from "./job-analysis-breakdown";
import { JobScore } from "./job-score";
import { JobStatusSelect } from "./job-status-select";
import { SourceBadge } from "./source-badge";

type Job = components["schemas"]["Job"];

// The breadcrumb's last crumb (`components/public/breadcrumbs.tsx`,
// WP07-owned) is a flex item with no wrap of its own — `min-width: auto`,
// no `overflow-wrap`, so a single long, space-less string (the long-title
// fixture: 300 `"X"`s) overflows the page width on its own even once the
// `<h1>` below wraps (review cycle 5, finding 2). Bounded here, on this
// side, rather than in that shared component: the full title is already
// fully visible, wrapped and legible in the `<h1>` immediately below the
// breadcrumb, so truncating only the crumb loses nothing a user can't
// already read on the same page.
const BREADCRUMB_TITLE_MAX_LENGTH = 20;

function breadcrumbLabel(title: string): string {
  if (title.length <= BREADCRUMB_TITLE_MAX_LENGTH) return title;
  return `${title.slice(0, BREADCRUMB_TITLE_MAX_LENGTH)}…`;
}

/**
 * The loaded job detail (T078), built from
 * `docs/design/pages/JobDetail.dc.html`. The design also shows posting
 * fields (location, salary range, required skills, posted date) that
 * have no counterpart on the contract's `Job` schema (`api.d.ts`: only
 * `id`/`title`/`company`/`summary`/`source`/`analysis`/`status`) — this
 * renders only what the contract actually carries, per "types come from
 * the contract" (`web/AGENTS.md`); the gap is recorded as a
 * design-vs-contract divergence in `docs/DECISIONS.md` for the
 * maintainer rather than invented here.
 *
 * No apply-on-behalf action anywhere on this page: "Open posting" is a
 * link to `job.source.url`, the only outbound action (F13 is out of
 * scope; auto-apply is a charter prohibition).
 */
export function JobDetailContent({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement {
  return (
    <div className="mx-auto flex max-w-[1200px] flex-col gap-6 px-5 py-8 sm:px-6">
      <Breadcrumbs
        locale={locale}
        trail={[
          { label: t(locale, "account", "nav.today"), href: `${localePath(locale)}/today` },
          { label: breadcrumbLabel(job.title) },
        ]}
      />
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex min-w-0 flex-col gap-2">
          <h1 className="wrap-anywhere font-display text-2xl font-bold text-text">{job.title}</h1>
          <p className="text-sm text-muted">{job.company}</p>
          <SourceBadge source={job.source} locale={locale} />
        </div>
        <div className="flex flex-wrap items-end gap-3">
          <JobStatusSelect job={job} locale={locale} />
          <a
            href={job.source.url}
            target="_blank"
            rel="noopener noreferrer"
            className="min-h-11 rounded-[8px] border border-accent bg-accent px-4 py-2.5 text-sm font-semibold text-inverse-text"
          >
            {t(locale, "job", "detail.openPosting")}
          </a>
        </div>
      </div>
      <div className="flex flex-wrap items-start gap-4">
        {job.summary && (
          <section className="min-w-0 flex-[1_1_380px] rounded-[18px] border border-border bg-surface p-6">
            <h2 className="mb-3 text-xs font-bold tracking-wide text-accent-text uppercase">
              {t(locale, "job", "detail.fromPosting")}
            </h2>
            <p className="text-sm text-text">{job.summary}</p>
          </section>
        )}
        {job.analysis && (
          <section className="min-w-0 flex-[1_1_380px] rounded-[18px] border border-border bg-surface p-6">
            <h2 className="mb-3 text-xs font-bold tracking-wide text-accent-text uppercase">
              {t(locale, "job", "analysis.heading")}
            </h2>
            <div className="mb-4 flex items-center gap-4">
              <JobScore analysis={job.analysis} locale={locale} />
              <p className="text-sm text-text">{t(locale, "job", "analysis.why", { why: job.analysis.why })}</p>
            </div>
            <JobAnalysisBreakdown analysis={job.analysis} locale={locale} />
          </section>
        )}
      </div>
    </div>
  );
}

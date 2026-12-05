import type { ReactElement } from "react";

import { ApplicationChip } from "@/components/app/applications/application-chip";
import { ApplicationStatusMenu } from "@/components/app/applications/application-status-menu";
import type { ApplicationStatus } from "@/components/app/applications/status";
import { SourceTag } from "@/components/app/job/source-badge";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import type { components } from "@/types/api";

type Job = components["schemas"]["Job"];

/**
 * One application on the board (Applications.dc.html: a `surface` card, radius 10, 12 px padding, 6 px gap): the title
 * link, the company, a "Score N" chip and the status menu drawn as a chip. The design has no source line; the source
 * is disclosed anyway (AGENTS.md "Always disclose the source", FR-035), by the same `SourceTag` Today's card uses.
 *
 * The title link and the menu are drawn at the design's 14 px / 26 px height but are 44 px tall: the extra height is
 * negative margin into the card's own padding and gaps, so the tap area is as large as fits and the layout is the
 * design's.
 */
export function ApplicationMiniCard({
  job,
  status,
  locale,
}: {
  readonly job: Job;
  readonly status: ApplicationStatus;
  readonly locale: Locale;
}): ReactElement {
  const detailHref = `${localePath(locale)}/jobs?id=${encodeURIComponent(job.id)}`;
  return (
    <article className="flex flex-col gap-1.5 rounded-[10px] border border-border bg-surface p-3">
      <a
        href={detailHref}
        className="relative -my-3 flex min-h-11 items-center py-3 text-[14px] font-semibold wrap-anywhere text-text hover:underline"
      >
        {job.title}
      </a>
      <span className="text-[13px] text-muted">{job.company}</span>
      <div className="flex flex-wrap items-center gap-1.5">
        {job.analysis && (
          <ApplicationChip>{t(locale, "applications", "card.score", { score: job.analysis.score })}</ApplicationChip>
        )}
        <ApplicationStatusMenu job={job} status={status} locale={locale} />
      </div>
      {/* 4 px clear of the status trigger's 44 px tap area, so neither covers the other */}
      <div className="mt-1">
        <SourceTag source={job.source} locale={locale} compact />
      </div>
    </article>
  );
}

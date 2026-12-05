import type { ReactElement } from "react";

import { ApplicationStatusMenu } from "@/components/app/applications/application-status-menu";
import type { ApplicationStatus } from "@/components/app/applications/status";
import { SourceTag } from "@/components/app/job/source-badge";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import type { components } from "@/types/api";

type Job = components["schemas"]["Job"];

/**
 * One application row (Applications.dc.html list view and phone layout): a `surface` row, radius 12, 12 / 14 px
 * padding, the title (15 px, 600) over "Company · score N" (13 px, `muted`) on the left and the status chip on the
 * right. In the design the whole row is the link and the chip is a label; here the chip is the status menu (the
 * move control no render shows), so the link is the text block. The design has no source line; the source is
 * disclosed anyway (AGENTS.md "Always disclose the source", FR-035).
 *
 * The link and the menu are 44 px tall through negative margin into the row's padding, so the row keeps the
 * design's height around them.
 */
export function ApplicationRow({
  job,
  status,
  locale,
}: {
  readonly job: Job;
  readonly status: ApplicationStatus;
  readonly locale: Locale;
}): ReactElement {
  const detailHref = `${localePath(locale)}/jobs?id=${encodeURIComponent(job.id)}`;
  const meta = job.analysis
    ? t(locale, "applications", "card.meta", { company: job.company, score: job.analysis.score })
    : job.company;
  return (
    <article className="flex items-center justify-between gap-3 rounded-[12px] border border-border bg-surface px-3.5 py-3">
      <div className="flex min-w-0 flex-col">
        <a
          href={detailHref}
          className="relative -my-[3px] flex min-h-11 min-w-0 flex-col justify-center gap-0.5 py-[3px] text-text"
        >
          <strong className="text-[15px] wrap-anywhere">{job.title}</strong>
          <span className="text-[13px] wrap-anywhere text-muted">{meta}</span>
        </a>
        {/* 3 px clear of the link's 44 px tap area, so neither covers the other */}
        <div className="mt-[3px]">
          <SourceTag source={job.source} locale={locale} />
        </div>
      </div>
      <ApplicationStatusMenu job={job} status={status} locale={locale} />
    </article>
  );
}

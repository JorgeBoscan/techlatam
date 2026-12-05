import type { ReactElement } from "react";

import { ApplicationMiniCard } from "@/components/app/applications/board/application-mini-card";
import { APPLICATION_GROUP_ORDER, groupOf } from "@/components/app/applications/status";
import type { ApplicationEntry } from "@/components/app/applications/types";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The desktop board (T082, F9; Applications.dc.html `vBoard`, `tl-only-d`). Five columns in the shared order
 * (`status.ts`), each a `panel` section (radius 12, 12 px padding, 10 px gap, 420 px minimum height) that grows from
 * 200 px (`flex: 1 1 200px`); the row scrolls inside its own `overflow-x-auto` container, never the page (NFR-002).
 * An empty column shows the design's dotted "Drag a job here" tile.
 *
 * No drag handler anywhere: moving a card is its own menu (`ApplicationStatusMenu`) only, R8's recorded decision.
 *
 * Column counts come from `column.length`, the actually-rendered set for that column, so a count disagreeing with its
 * column's contents after a move cannot happen by construction.
 */
export function ApplicationBoard({
  applications,
  locale,
}: {
  readonly applications: readonly ApplicationEntry[];
  readonly locale: Locale;
}): ReactElement {
  return (
    <div className="flex gap-3 overflow-x-auto pb-2">
      {APPLICATION_GROUP_ORDER.map((status) => {
        const column = applications.filter((entry) => groupOf(entry.status) === status);
        const headingId = `application-board-column-${status}`;
        return (
          <section
            key={status}
            aria-labelledby={headingId}
            className="flex min-h-[420px] min-w-[200px] flex-[1_1_200px] flex-col gap-2.5 rounded-[12px] bg-panel p-3"
          >
            <h2 id={headingId} className="flex items-center justify-between gap-2 text-[14px] font-bold text-text">
              <span>{t(locale, "job", `status.${status}`)}</span>
              <span className="text-[13px] font-normal text-muted">{column.length}</span>
            </h2>
            {column.length === 0 ? (
              <div className="box-border flex h-20 items-center justify-center rounded-[12px] border border-border bg-panel bg-[radial-gradient(var(--color-pattern-line)_1.3px,transparent_1.6px)] bg-[length:16px_16px] p-3">
                <span className="rounded-[10px] border border-border bg-surface px-3 py-2 text-center text-[13px] text-muted">
                  {t(locale, "applications", "board.empty")}
                </span>
              </div>
            ) : (
              column.map((entry) => (
                <ApplicationMiniCard key={entry.job.id} job={entry.job} status={entry.status} locale={locale} />
              ))
            )}
          </section>
        );
      })}
    </div>
  );
}

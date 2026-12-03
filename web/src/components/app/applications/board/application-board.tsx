import type { ReactElement } from "react";

import { ApplicationCard } from "@/components/app/applications/application-card";
import { APPLICATION_STATUS_ORDER } from "@/components/app/applications/status";
import type { ApplicationEntry } from "@/components/app/applications/types";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The desktop default view (T082, F9). Five columns in the shared order
 * (`status.ts`), each holding WP15's cards via `ApplicationCard`. The
 * whole row scrolls inside its own `overflow-x-auto` container — the
 * page itself never scrolls horizontally (NFR-002); WP02's
 * `expectNoHorizontalPageScroll` measures `document.documentElement`,
 * which this container is never a descendant-overflow case of.
 *
 * No drag handler anywhere: moving a card is its own menu
 * (`ApplicationStatusMenu`) only — R8's recorded decision.
 *
 * Column counts come from `column.length`, the actually-rendered set for
 * that column — never a separate query — so a count disagreeing with
 * its column's contents after a move cannot happen by construction.
 */
export function ApplicationBoard({
  applications,
  locale,
}: {
  readonly applications: readonly ApplicationEntry[];
  readonly locale: Locale;
}): ReactElement {
  return (
    <div className="overflow-x-auto">
      <div className="flex min-w-max gap-4 pb-2">
        {APPLICATION_STATUS_ORDER.map((status) => {
          const column = applications.filter((entry) => entry.status === status);
          const headingId = `application-board-column-${status}`;
          return (
            <section key={status} aria-labelledby={headingId} className="flex w-72 shrink-0 flex-col gap-3">
              <h2
                id={headingId}
                className="flex items-baseline justify-between gap-2 font-display text-sm font-semibold text-text"
              >
                <span>{t(locale, "job", `status.${status}`)}</span>
                <span className="text-xs font-normal text-muted">
                  {t(locale, "applications", "board.columnCount", { count: column.length })}
                </span>
              </h2>
              <div className="flex max-h-[70vh] flex-col gap-3 overflow-y-auto">
                {column.length === 0 ? (
                  <p className="text-sm text-muted">{t(locale, "applications", "board.empty")}</p>
                ) : (
                  column.map((entry) => (
                    <ApplicationCard key={entry.job.id} job={entry.job} status={entry.status} locale={locale} />
                  ))
                )}
              </div>
            </section>
          );
        })}
      </div>
    </div>
  );
}

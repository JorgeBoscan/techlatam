import type { ReactElement } from "react";

import { ApplicationCard } from "@/components/app/applications/application-card";
import { APPLICATION_STATUS_ORDER } from "@/components/app/applications/status";
import type { ApplicationEntry } from "@/components/app/applications/types";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The alternative desktop view, and the only phone view (T083, F9: "on
 * phones it shows the list grouped by status"). This component has no
 * viewport logic of its own — `use-applications-view.ts`'s
 * `effectiveView` is what decides phone-forces-list; this is simply the
 * list, rendered whenever that decision lands here.
 *
 * Groups in the same shared order the board's columns use
 * (`status.ts`), each a real `<h2>` in document order so a screen-reader
 * user can navigate by status. An empty group is hidden rather than
 * shown empty (deliberately different from the board's "show the empty
 * column" choice, stated here per T083's own instruction to decide and
 * record it): a phone screen full of empty headings is noise the board's
 * wider desktop layout doesn't have the same problem with.
 */
export function ApplicationList({
  applications,
  locale,
}: {
  readonly applications: readonly ApplicationEntry[];
  readonly locale: Locale;
}): ReactElement {
  return (
    <div className="flex flex-col gap-6">
      {APPLICATION_STATUS_ORDER.map((status) => {
        const group = applications.filter((entry) => entry.status === status);
        if (group.length === 0) return null;
        const headingId = `application-list-group-${status}`;
        return (
          <section key={status} aria-labelledby={headingId} className="flex flex-col gap-3">
            <h2
              id={headingId}
              className="flex items-baseline justify-between gap-2 font-display text-base font-semibold text-text"
            >
              <span>{t(locale, "job", `status.${status}`)}</span>
              <span className="text-sm font-normal text-muted">
                {t(locale, "applications", "list.groupCount", { count: group.length })}
              </span>
            </h2>
            <div className="flex flex-col gap-3">
              {group.map((entry) => (
                <ApplicationCard key={entry.job.id} job={entry.job} status={entry.status} locale={locale} />
              ))}
            </div>
          </section>
        );
      })}
    </div>
  );
}

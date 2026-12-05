import type { ReactElement } from "react";

import { ApplicationRow } from "@/components/app/applications/list/application-row";
import { APPLICATION_GROUP_ORDER, groupOf } from "@/components/app/applications/status";
import type { ApplicationEntry } from "@/components/app/applications/types";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * The list view, and the phone layout of both views (T083, F9: "on phones it shows the list grouped by status";
 * Applications.dc.html `vList` and the `tl-only-p` half of `vBoard` draw the same sections). No viewport logic here:
 * `use-applications-view.ts`'s `effectiveView` decides which tree mounts.
 *
 * Groups in the same shared order the board's columns use (`status.ts`), each a real `<h2>` in document order so a
 * screen-reader user can navigate by status. An empty group is hidden, as the design draws it (no "Offer 0" section).
 */
export function ApplicationList({
  applications,
  locale,
}: {
  readonly applications: readonly ApplicationEntry[];
  readonly locale: Locale;
}): ReactElement {
  return (
    <div className="flex flex-col gap-5">
      {APPLICATION_GROUP_ORDER.map((status) => {
        const group = applications.filter((entry) => groupOf(entry.status) === status);
        if (group.length === 0) return null;
        const headingId = `application-list-group-${status}`;
        return (
          <section key={status} aria-labelledby={headingId} className="flex flex-col gap-2">
            <h2 id={headingId} className="flex justify-between text-[14px] font-normal text-text">
              <strong>{t(locale, "job", `status.${status}`)}</strong>
              <span className="text-muted">{group.length}</span>
            </h2>
            {group.map((entry) => (
              <ApplicationRow key={entry.job.id} job={entry.job} status={entry.status} locale={locale} />
            ))}
          </section>
        );
      })}
    </div>
  );
}

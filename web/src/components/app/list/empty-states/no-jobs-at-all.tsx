import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

/**
 * `TodayEmpty.dc.html`'s "no new matches" card, repurposed for the
 * empty-source-set case (T075): nothing has been ingested for this user
 * yet. Distinct from "no matches for the current filters" — see
 * `derive-list-state.ts`'s precedence comment — this one never mentions
 * filters, because filters are not why the list is empty.
 */
export function NoJobsAtAll({ locale }: { readonly locale: Locale }): ReactElement {
  const root = localePath(locale);
  return (
    <div className="flex flex-col items-start gap-3 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-lg font-semibold text-text">
        {t(locale, "today", "empty.noJobsAtAll.heading")}
      </h2>
      <p className="text-sm text-muted">{t(locale, "today", "empty.noJobsAtAll.body")}</p>
      <a href={`${root}/connect`} className="min-h-11 py-2 text-sm font-semibold text-accent-text">
        {t(locale, "today", "empty.noJobsAtAll.connectAi")}
      </a>
    </div>
  );
}

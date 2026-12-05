import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatDate, formatNumber, formatRegion } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { localeToBcp47 } from "@/i18n/locales";
import type { JobListMeta } from "@/lib/queries/jobs";

/** The site's `t` has no plural categories, so the one/other message is picked here with the locale's own rules. */
function newJobsKey(locale: Locale, count: number): "summary.newJobsOne" | "summary.newJobsOther" {
  return new Intl.PluralRules(localeToBcp47(locale)).select(count) === "one"
    ? "summary.newJobsOne"
    : "summary.newJobsOther";
}

/**
 * Today.dc.html's summary line under the title (desktop): "[N] new jobs for you · updated [time] · eligibility checked
 * for [country]". Each part comes from the list response and is left out when the response lacks it.
 */
export function TodaySummary({
  locale,
  meta,
}: {
  readonly locale: Locale;
  readonly meta: JobListMeta;
}): ReactElement | null {
  const parts = [
    meta.counts &&
      t(locale, "today", newJobsKey(locale, meta.counts.new), { count: formatNumber(locale, meta.counts.new) }),
    meta.updated_at &&
      t(locale, "today", "summary.updated", {
        time: formatDate(locale, new Date(meta.updated_at), { dateStyle: "medium", timeStyle: "short" }),
      }),
    meta.country && t(locale, "today", "summary.eligibility", { country: formatRegion(locale, meta.country) }),
  ].filter(Boolean);
  if (parts.length === 0) return null;
  return <p className="m-0 text-sm leading-[1.6] text-muted">{parts.join(" · ")}</p>;
}

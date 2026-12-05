import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber, formatRegion } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

type Job = components["schemas"]["Job"];
type Salary = NonNullable<Job["salary"]>;

const PILL =
  "inline-flex items-center gap-1.5 rounded-full bg-accent-soft px-2.5 py-1 text-xs font-semibold text-accent-text";
const ROW = "flex gap-3 border-b border-border py-2.5 text-sm";

function modeLabel(job: Job, locale: Locale): string | undefined {
  return job.work_mode && t(locale, "job", `facts.mode.${job.work_mode}`);
}

function bound(locale: Locale, value: number | null | undefined): string {
  return value === null || value === undefined ? "" : formatNumber(locale, value);
}

/** "USD 3,000–4,000/mo"; one missing bound reads "USD 3,000+" or "Up to USD 4,000"; no bound at all draws nothing. */
export function salaryLabel(salary: Salary | undefined, locale: Locale): string | undefined {
  if (!salary) return undefined;
  const { currency, period } = salary;
  const min = bound(locale, salary.min);
  const max = bound(locale, salary.max);
  let text: string;
  if (min && max) text = t(locale, "job", "facts.salary.range", { currency, min, max });
  else if (min) text = t(locale, "job", "facts.salary.from", { currency, min });
  else if (max) text = t(locale, "job", "facts.salary.upTo", { currency, max });
  else return undefined;
  return period === "unknown" ? text : text + t(locale, "job", `facts.salary.period.${period}`);
}

/** The "Company · mode · location" line (JobDetail.dc.html); a fact the job lacks is left out, never a placeholder. */
export function companyLine(job: Job, locale: Locale, withLocation = true): string {
  return [job.company, modeLabel(job, locale), withLocation ? job.location : undefined].filter(Boolean).join(" · ");
}

/** A hybrid or onsite job is named by its place, a remote one by its eligibility (Today.dc.html: "Company D · Hybrid ·
 * Santiago" and "Remote · Chile eligible"). */
function placeMatters(job: Job): boolean {
  return Boolean(job.location) && (job.work_mode === "hybrid" || job.work_mode === "onsite");
}

/** The card's company line (Today.dc.html phone card): the place only when it matters. */
export function cardCompanyLine(job: Job, locale: Locale): string {
  return companyLine(job, locale, placeMatters(job));
}

function eligibilityLabel(job: Job, locale: Locale, country: string | undefined): string {
  if (!job.eligibility || job.eligibility === "unknown") return "";
  if (country)
    return t(locale, "job", `facts.eligibilityIn.${job.eligibility}`, { country: formatRegion(locale, country) });
  return t(locale, "job", `facts.eligibility.${job.eligibility}`);
}

/** The card's accent pills (Today.dc.html): work mode and place, eligibility, salary. Only what the job carries. */
export function JobPills({
  job,
  locale,
  country,
}: {
  readonly job: Job;
  readonly locale: Locale;
  /** The country eligibility was checked for (the list response's); the pill reads "[Country] eligible" with it. */
  readonly country?: string | undefined;
}): ReactElement | null {
  // Today.dc.html's first pill is "Remote · Chile eligible" or "Hybrid · Santiago": the mode, then the place for a
  // hybrid or onsite job, else eligibility when known, else the posting's own place.
  const where = placeMatters(job) ? job.location : eligibilityLabel(job, locale, country) || job.location;
  const place = [modeLabel(job, locale), where].filter(Boolean).join(" · ");
  const pills = [place, salaryLabel(job.salary, locale)].filter(Boolean);
  if (pills.length === 0) return null;
  return (
    <div className="flex flex-wrap gap-1.5">
      {pills.map((pill) => (
        <span key={pill} className={PILL}>
          {pill}
        </span>
      ))}
    </div>
  );
}

/** The "From the posting" facts list (JobDetail.dc.html): label 170 px muted, value beside it, a rule under each row. */
export function JobFactRows({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement | null {
  const rows = [
    { label: t(locale, "job", "facts.rows.location"), value: job.location },
    { label: t(locale, "job", "facts.rows.workMode"), value: modeLabel(job, locale) },
    { label: t(locale, "job", "facts.rows.salary"), value: salaryLabel(job.salary, locale) },
    { label: t(locale, "job", "facts.rows.seniority"), value: job.seniority },
  ].filter((row) => Boolean(row.value));
  if (rows.length === 0) return null;
  return (
    <div className="flex flex-col">
      {rows.map((row) => (
        <div key={row.label} className={ROW}>
          <span className="shrink-0 basis-[110px] text-muted min-[421px]:basis-[170px]">{row.label}</span>
          <span className="min-w-0 flex-auto wrap-anywhere first-letter:uppercase">{row.value}</span>
        </div>
      ))}
    </div>
  );
}

export function hasFacts(job: Job): boolean {
  return Boolean(job.location ?? job.work_mode ?? job.salary ?? job.seniority);
}

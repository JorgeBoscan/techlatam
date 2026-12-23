import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatDate, formatNumber, formatRegion } from "@/i18n/format";
import { type Locale, localeToBcp47 } from "@/i18n/locales";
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

/**
 * "USD 3,000–4,000/mo" (cards); the detail row passes `longPeriod` for "USD 3,000–4,000 per month" (JobDetail.dc.html).
 * One missing bound reads "USD 3,000+" or "Up to USD 4,000"; no bound at all draws nothing.
 */
export function salaryLabel(
  salary: Salary | undefined,
  locale: Locale,
  { longPeriod = false }: { readonly longPeriod?: boolean } = {},
): string | undefined {
  if (!salary) return undefined;
  const { currency, period } = salary;
  const min = bound(locale, salary.min);
  const max = bound(locale, salary.max);
  let text: string;
  if (min && max) text = t(locale, "job", "facts.salary.range", { currency, min, max });
  else if (min) text = t(locale, "job", "facts.salary.from", { currency, min });
  else if (max) text = t(locale, "job", "facts.salary.upTo", { currency, max });
  else return undefined;
  if (period === "unknown") return text;
  if (longPeriod) return text + " " + t(locale, "job", `facts.salary.converted.period.${period}`);
  return text + t(locale, "job", `facts.salary.period.${period}`);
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

type HiringModel = NonNullable<Job["hiring_model"]>;

function capitalize(text: string, locale: Locale): string {
  return text.charAt(0).toLocaleUpperCase(localeToBcp47(locale)) + text.slice(1);
}

/** The salary row: the pill's text plus how the amount is quoted, only when the posting says (gross or net). */
function salaryRow(job: Job, locale: Locale): string | undefined {
  const text = salaryLabel(job.salary, locale, { longPeriod: true });
  const basis = job.salary?.basis;
  if (!text || (basis !== "gross" && basis !== "net")) return text;
  const suffix = t(locale, "job", `facts.salary.basis.${basis}`);
  return `${text} · ${suffix}`;
}

/**
 * The muted line under the published salary: "≈ BRL 16,500–22,000 per month · ECB rate of Dec 22, 2026" (no render shows
 * it; maintainer 2026-12-23). One bound shows one number; an unknown period names none.
 */
function convertedNote(salary: Salary | undefined, locale: Locale): string | undefined {
  const converted = salary?.converted;
  if (!converted) return undefined;
  const bounds = [bound(locale, converted.min), bound(locale, converted.max)].filter(Boolean);
  if (bounds.length === 0) return undefined;
  const params = {
    currency: converted.currency,
    amount: [...new Set(bounds)].join("–"),
    // Non-breaking spaces keep "Dec 22, 2026" on one line: the year never wraps alone.
    date: formatDate(locale, new Date(converted.rate_date), { dateStyle: "medium", timeZone: "UTC" }).replace(
      /\s/g,
      "\u00a0",
    ),
  };
  if (converted.period === "unknown") return t(locale, "job", "facts.salary.converted.line", params);
  const period = t(locale, "job", `facts.salary.converted.period.${converted.period}`);
  return t(locale, "job", "facts.salary.converted.linePeriod", { ...params, period });
}

/** "Contractor through an employer of record · paid in USD": only the parts the posting states, no guessed engagement. */
function hiringRow(model: HiringModel | undefined, locale: Locale): string | undefined {
  if (!model) return undefined;
  const engagement = model.engagement === "unknown" ? "" : t(locale, "job", `facts.hiring.${model.engagement}`);
  const eor = model.eor ? t(locale, "job", "facts.hiring.eor") : "";
  const paid =
    model.pay_currency === "unknown" ? "" : t(locale, "job", "facts.hiring.paid", { currency: model.pay_currency });
  const head = [engagement, eor].filter(Boolean).join(" ");
  const text = [head, paid].filter(Boolean).join(" · ");
  return text ? capitalize(text, locale) : undefined;
}

/** "English C1 required, Portuguese required": the required languages, named in the page's language. */
function languagesRow(languages: Job["languages"], locale: Locale): string | undefined {
  const names = new Intl.DisplayNames(localeToBcp47(locale), { type: "language" });
  const text = (languages ?? [])
    .filter((l) => l.required)
    .map((l) => {
      const language = capitalize(names.of(l.lang) ?? l.lang, locale);
      return l.level
        ? t(locale, "job", "facts.languages.requiredLevel", { language, level: l.level })
        : t(locale, "job", "facts.languages.required", { language });
    })
    .join(", ");
  return text || undefined;
}

function seniorityRow(job: Job, locale: Locale): string | undefined {
  if (!job.seniority || !job.seniority_from_title) return job.seniority;
  return t(locale, "job", "facts.seniorityFromTitle", { value: job.seniority });
}

/** The posted date, in the page's locale and the style the source badge uses. */
function postedRow(job: Job, locale: Locale): string | undefined {
  return job.posted_at
    ? formatDate(locale, new Date(job.posted_at), { dateStyle: "medium", timeZone: "UTC" })
    : undefined;
}

interface FactRow {
  label: string;
  value: string;
  /** A muted second line under the value, in the same row. */
  note?: string | undefined;
}

/** The rows JobDetail.dc.html draws, in its order; a row whose value is unknown is left out. */
function factRows(job: Job, locale: Locale): FactRow[] {
  return [
    { label: t(locale, "job", "facts.rows.location"), value: job.location },
    { label: t(locale, "job", "facts.rows.workMode"), value: modeLabel(job, locale) },
    {
      label: t(locale, "job", "facts.rows.salary"),
      value: salaryRow(job, locale),
      note: convertedNote(job.salary, locale),
    },
    { label: t(locale, "job", "facts.rows.hiringModel"), value: hiringRow(job.hiring_model, locale) },
    { label: t(locale, "job", "facts.rows.languages"), value: languagesRow(job.languages, locale) },
    { label: t(locale, "job", "facts.rows.seniority"), value: seniorityRow(job, locale) },
    { label: t(locale, "job", "facts.rows.skills"), value: job.skills_required?.join(", ") },
    { label: t(locale, "job", "facts.rows.posted"), value: postedRow(job, locale) },
  ].filter((row): row is FactRow => Boolean(row.value));
}

/** The "From the posting" facts list (JobDetail.dc.html): label 170 px muted, value beside it, a rule under each row. */
export function JobFactRows({ job, locale }: { readonly job: Job; readonly locale: Locale }): ReactElement | null {
  const rows = factRows(job, locale);
  if (rows.length === 0) return null;
  return (
    <div className="flex flex-col">
      {rows.map((row) => (
        <div key={row.label} className={ROW}>
          <span className="shrink-0 basis-[110px] text-muted min-[421px]:basis-[170px]">{row.label}</span>
          <span className="min-w-0 flex-auto wrap-anywhere first-letter:uppercase">
            {row.value}
            {row.note && <span className="block text-muted">{row.note}</span>}
          </span>
        </div>
      ))}
    </div>
  );
}

export function hasFacts(job: Job): boolean {
  return factRows(job, "en").length > 0;
}

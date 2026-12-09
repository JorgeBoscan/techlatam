import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

type Json = Record<string, unknown>;

const FACTS = ["title", "company", "location", "source", "seniority", "salary", "eligibility", "score"] as const;
type Fact = (typeof FACTS)[number];

const isObject = (value: unknown): value is Json =>
  typeof value === "object" && value !== null && !Array.isArray(value);
/** A non-empty string that says something: the parser writes "unknown" for what a posting does not state. */
const text = (value: unknown): string | undefined =>
  typeof value === "string" && value.trim() !== "" && value !== "unknown" ? value.trim() : undefined;
const object = (value: unknown): Json => (isObject(value) ? value : {});
const joinParts = (parts: readonly (string | undefined)[], separator: string): string | undefined => {
  const kept = parts.filter((part): part is string => part !== undefined);
  return kept.length > 0 ? kept.join(separator) : undefined;
};

function salaryText(locale: Locale, salary: Json): string | undefined {
  const [min, max] = [salary["min"], salary["max"]].map((n) =>
    typeof n === "number" ? formatNumber(locale, n) : undefined,
  );
  const range = min !== undefined && max !== undefined && min !== max ? `${min}–${max}` : (min ?? max);
  if (range === undefined) return undefined;
  const period = text(salary["period"]);
  return joinParts([text(salary["currency"]), range, period ? `/ ${period}` : undefined], " ");
}

function eligibilityText(eligibility: Json): string | undefined {
  const places = [eligibility["countries"], eligibility["regions"]].find(
    (list) => Array.isArray(list) && list.length > 0,
  );
  const named = Array.isArray(places) ? places.filter((p): p is string => typeof p === "string").join(", ") : "";
  return joinParts([named || undefined, text(eligibility["work_mode"]), text(eligibility["status"])], " · ");
}

/** The facts a reviewer compares, read from a job copy (`snapshot` or `job_now`); a missing value gives no entry. */
function factsOf(locale: Locale, job: Json): [Fact, string][] {
  const features = object(job["features"]);
  const source = object(job["source"]);
  const score = object(job["analysis"])["score"];
  const values: Record<Fact, string | undefined> = {
    title: text(job["title"]),
    company: text(job["company"]),
    location: text(job["location"]),
    source: joinParts([text(source["name"]), text(source["attribution"])], " · "),
    seniority: text(object(features["seniority"])["value"]),
    salary: salaryText(locale, object(features["salary"])),
    eligibility: eligibilityText(object(job["eligibility"])),
    score: typeof score === "number" ? `${formatNumber(locale, score)} / 100` : undefined,
  };
  return FACTS.flatMap((fact) => {
    // eslint-disable-next-line security/detect-object-injection -- `fact` comes from the fixed list above.
    const value = values[fact];
    return value === undefined ? [] : [[fact, value] as [Fact, string]];
  });
}

/**
 * A copy of the job as a labelled list (AdminReports.dc.html draws only the pane's caption). Everything is plain text:
 * job text is untrusted and never becomes markup.
 */
export function JobFacts({ locale, job }: { readonly locale: Locale; readonly job: Json }): ReactElement {
  return (
    <dl className="m-0 grid w-full grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-left text-[13px] leading-[1.6]">
      {factsOf(locale, job).map(([fact, value]) => (
        <div key={fact} className="contents">
          <dt className="text-muted">{t(locale, "admin", `reports.fact.${fact}`)}</dt>
          <dd className="m-0 min-w-0 wrap-anywhere text-text">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

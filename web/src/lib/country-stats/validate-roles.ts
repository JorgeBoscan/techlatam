// The job-type (role family) parts of countries.v1: the root's role_families and seniority_bands, each country's
// roles, and the checks that tie them together (every job type has an entry, counts agree, bands exist). Hand-rolled
// like validate.ts, for the same reason (no JSON Schema engine in the web build).

import type { CountryStats, RoleStats } from "./types";
import {
  checkCountShape,
  checkLocalizedText,
  checkTopCompanies,
  EMPLOYMENT_ALLOWED,
  isPlainObject,
  LOCALES,
  MUST_BE_OBJECT_MSG,
  NON_NEGATIVE_INTEGER_MSG,
  Reporter,
  SLUG_RE,
  type Violation,
  WORK_MODE_ALLOWED,
} from "./validate-core";

export const ROLE_KEY_RE = /^[a-z][a-z0-9_]{0,49}$/;

// Exported for validate.schema-pin.test.ts: these must equal the schema's own key sets.
export const ROLE_REQUIRED = [
  "eligible_jobs",
  "by_work_mode",
  "top_companies",
  "salaried_jobs",
  "english_required_share",
  "employment_split",
  "usd_salaried_jobs",
] as const;
export const ROLE_ALLOWED = new Set<string>([...ROLE_REQUIRED, "usd_salary_range", "usd_salary_bands"]);
const PERCENTILES = ["p25", "p50", "p75"] as const;
const BAND_ALLOWED = new Set<string>(["jobs", ...PERCENTILES]);
const FILE = "(file)";

function isCount(value: unknown, min = 0): value is number {
  return typeof value === "number" && Number.isInteger(value) && value >= min;
}

function checkPercentiles(reporter: Reporter, field: string, value: Record<string, unknown>): void {
  for (const key of PERCENTILES) {
    // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed PERCENTILES tuple above, never external input.
    if (!isCount(value[key])) {
      reporter.push(`${field}.${key}`, NON_NEGATIVE_INTEGER_MSG);
    }
  }
}

function checkUsdRange(reporter: Reporter, field: string, range: unknown): void {
  if (range === undefined) {
    return;
  }
  if (!isPlainObject(range)) {
    reporter.push(field, MUST_BE_OBJECT_MSG);
    return;
  }
  reporter.extraKeys(field, range, new Set(PERCENTILES));
  checkPercentiles(reporter, field, range);
}

function checkBand(reporter: Reporter, at: string, band: unknown, usdJobs: unknown): void {
  if (!isPlainObject(band)) {
    reporter.push(at, MUST_BE_OBJECT_MSG);
    return;
  }
  reporter.extraKeys(at, band, BAND_ALLOWED);
  if (!isCount(band["jobs"], 1)) {
    reporter.push(`${at}.jobs`, "must be an integer >= 1");
  } else if (isCount(usdJobs) && band["jobs"] > usdJobs) {
    reporter.push(`${at}.jobs`, "exceeds usd_salaried_jobs");
  }
  checkPercentiles(reporter, at, band);
}

function checkUsdRanges(reporter: Reporter, field: string, role: Readonly<Record<string, unknown>>): void {
  checkUsdRange(reporter, `${field}.usd_salary_range`, role["usd_salary_range"]);
  const bands = role["usd_salary_bands"];
  if (bands === undefined) {
    return;
  }
  if (!isPlainObject(bands)) {
    reporter.push(`${field}.usd_salary_bands`, MUST_BE_OBJECT_MSG);
    return;
  }
  for (const [key, band] of Object.entries(bands)) {
    const at = `${field}.usd_salary_bands.${key}`;
    if (!ROLE_KEY_RE.test(key)) {
      reporter.push(at, "key must match ^[a-z][a-z0-9_]{0,49}$");
    }
    checkBand(reporter, at, band, role["usd_salaried_jobs"]);
  }
}

function checkRoleCounts(reporter: Reporter, field: string, role: Readonly<Record<string, unknown>>): void {
  const eligible = isCount(role["eligible_jobs"]) ? role["eligible_jobs"] : Number.POSITIVE_INFINITY;
  for (const key of ["eligible_jobs", "salaried_jobs", "usd_salaried_jobs"] as const) {
    // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed tuple above, never external input.
    if (!isCount(role[key])) {
      reporter.push(`${field}.${key}`, NON_NEGATIVE_INTEGER_MSG);
    }
  }
  const salaried = role["salaried_jobs"];
  const usd = role["usd_salaried_jobs"];
  if (isCount(salaried) && salaried > eligible) {
    reporter.push(`${field}.salaried_jobs`, "exceeds eligible_jobs");
  }
  if (isCount(usd) && isCount(salaried) && usd > salaried) {
    reporter.push(`${field}.usd_salaried_jobs`, "exceeds salaried_jobs");
  }
  checkCountShape(reporter, `${field}.by_work_mode`, role["by_work_mode"], {
    allowed: WORK_MODE_ALLOWED,
    max: eligible,
  });
  checkCountShape(reporter, `${field}.employment_split`, role["employment_split"], {
    allowed: EMPLOYMENT_ALLOWED,
    max: eligible,
  });
}

function checkRole(reporter: Reporter, field: string, role: unknown): void {
  if (!isPlainObject(role)) {
    reporter.push(field, MUST_BE_OBJECT_MSG);
    return;
  }
  for (const required of ROLE_REQUIRED) {
    if (!(required in role)) {
      reporter.push(`${field}.${required}`, "is required");
    }
  }
  reporter.extraKeys(field, role, ROLE_ALLOWED);
  checkRoleCounts(reporter, field, role);
  checkTopCompanies(reporter, role["top_companies"], 5, `${field}.top_companies`);
  const share = role["english_required_share"];
  if (typeof share !== "number" || share < 0 || share > 1) {
    reporter.push(`${field}.english_required_share`, "must be a number between 0 and 1");
  }
  checkUsdRanges(reporter, field, role);
}

/** A country's `roles`: an object of job-type figures keyed by taxonomy key. */
export function checkRoles(reporter: Reporter, country: Readonly<Record<string, unknown>>): void {
  const roles = country["roles"];
  if (!isPlainObject(roles)) {
    reporter.push("roles", MUST_BE_OBJECT_MSG);
    return;
  }
  for (const [key, role] of Object.entries(roles)) {
    if (!ROLE_KEY_RE.test(key)) {
      reporter.push(`roles.${key}`, "key must match ^[a-z][a-z0-9_]{0,49}$");
    }
    checkRole(reporter, `roles.${key}`, role);
  }
}

function checkKeyed(
  reporter: Reporter,
  field: string,
  list: unknown,
  slugs: boolean,
): readonly Record<string, unknown>[] {
  if (!Array.isArray(list)) {
    reporter.push(field, "must be an array");
    return [];
  }
  const ok: Record<string, unknown>[] = [];
  const seen = new Set<unknown>();
  list.forEach((item: unknown, index: number) => {
    const at = `${field}[${String(index)}]`;
    if (!isPlainObject(item)) {
      reporter.push(at, MUST_BE_OBJECT_MSG);
      return;
    }
    reporter.extraKeys(at, item, new Set(slugs ? ["key", "labels", "slugs"] : ["key", "labels"]));
    if (typeof item["key"] !== "string" || !ROLE_KEY_RE.test(item["key"]) || seen.has(item["key"])) {
      reporter.push(`${at}.key`, "must be a unique key matching ^[a-z][a-z0-9_]{0,49}$");
    }
    seen.add(item["key"]);
    checkLocalizedText(reporter, `${at}.labels`, item["labels"]);
    if (slugs) {
      checkLocalizedText(reporter, `${at}.slugs`, item["slugs"], SLUG_RE);
    }
    ok.push(item);
  });
  return ok;
}

function checkFamilySlugs(reporter: Reporter, families: readonly Record<string, unknown>[]): void {
  for (const locale of LOCALES) {
    const seen = new Map<string, string>();
    for (const f of families) {
      // eslint-disable-next-line security/detect-object-injection -- locale is drawn from the fixed LOCALES tuple, never external input.
      const slug = isPlainObject(f["slugs"]) ? f["slugs"][locale] : undefined;
      if (typeof slug !== "string" || typeof f["key"] !== "string") {
        continue;
      }
      const owner = seen.get(slug);
      if (owner !== undefined) {
        reporter.push(
          `role_families.slugs.${locale}`,
          `"${slug}" is the ${locale} slug of both ${owner} and ${f["key"]}`,
        );
      }
      seen.set(slug, f["key"]);
    }
  }
}

/** The root's role_families and seniority_bands. Returns their keys for the cross-checks. */
export function checkRoleFamilies(
  violations: Violation[],
  data: Readonly<Record<string, unknown>>,
): { readonly families: ReadonlySet<string>; readonly bands: ReadonlySet<string> } {
  const reporter = new Reporter(FILE);
  const families = checkKeyed(reporter, "role_families", data["role_families"], true);
  checkFamilySlugs(reporter, families);
  const bands = checkKeyed(reporter, "seniority_bands", data["seniority_bands"], false);
  violations.push(...reporter.violations);
  const keys = (list: readonly Record<string, unknown>[]): Set<string> =>
    new Set(list.map((i) => i["key"]).filter((k): k is string => typeof k === "string"));
  return { families: keys(families), bands: keys(bands) };
}

interface FileKeys {
  readonly families: ReadonlySet<string>;
  readonly bands: ReadonlySet<string>;
}

function checkOneRole(reporter: Reporter, country: CountryStats, key: string, keys: FileKeys): void {
  const role = Object.getOwnPropertyDescriptor(country.roles, key)?.value as RoleStats;
  if (!keys.families.has(key)) {
    reporter.push(`roles.${key}`, "is not a role_families key");
  }
  const byFamily = Object.getOwnPropertyDescriptor(country.by_role_family, key)?.value as number | undefined;
  if (role.eligible_jobs !== (byFamily ?? 0)) {
    reporter.push(`roles.${key}.eligible_jobs`, "must equal by_role_family for the same key");
  }
  for (const band of Object.keys(role.usd_salary_bands ?? {})) {
    if (!keys.bands.has(band)) {
      reporter.push(`roles.${key}.usd_salary_bands.${band}`, "is not a seniority_bands key");
    }
  }
}

/** A country's roles agree with the file's job types and bands and with its own by_role_family. */
export function checkRolesAgainstFile(violations: Violation[], country: CountryStats, keys: FileKeys): void {
  const reporter = new Reporter(country.iso2);
  for (const key of keys.families) {
    if (!(key in country.roles)) {
      reporter.push(`roles.${key}`, "is required: one entry per role_families key");
    }
  }
  for (const key of Object.keys(country.roles)) {
    checkOneRole(reporter, country, key, keys);
  }
  const sum = Object.values(country.roles).reduce((n, r) => n + r.eligible_jobs, 0);
  if (sum > country.eligible_jobs) {
    reporter.push(
      "roles",
      `eligible_jobs add up to ${String(sum)}, more than the country's ${String(country.eligible_jobs)}`,
    );
  }
  violations.push(...reporter.violations);
}

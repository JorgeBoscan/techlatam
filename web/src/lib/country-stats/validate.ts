// Validates web/fixtures/countries.json against web/schemas/countries.v1.json
// at build time (NFR-012: a shape mismatch fails the build, not a blank
// render). AGENTS.md's CI already validates /data-sample against JSON
// Schema, but that machinery lives in Go (`internal/datafile`, the
// `jsonschema/v6` package) and is not reachable from the web build — see
// this WP's handover note. web/package.json has no JSON Schema or
// validation library installed and this WP adds none (AGENTS.md: "never
// add a dependency ... that the task doesn't need"), so this hand-rolls
// the subset of draft 2020-12 that web/schemas/countries.v1.json actually
// uses: object shape, `additionalProperties: false`, required fields,
// basic type/format/pattern checks. It is not a general JSON Schema
// engine and must not become the home for one.
//
// Every violation names the country (by iso2, or "<file>" for a
// top-level problem) and the field, per T043's "costs the next agent an
// hour" requirement.
//
// Deliberately free of any Node built-in (fs/path): `src/lib/country-stats/
// index.ts` imports this module and is itself reachable from the public
// header's client component (`locale-menu.tsx`, for the T047 slug-mapping
// seam) — a module anywhere in that graph that imports `node:fs` makes
// Turbopack's client bundler fail outright ("the chunking context does
// not support external modules"), not just warn. The one fs-dependent
// check (the published-country-needs-an-introduction rule, T043 step 6)
// lives in its own file, validate-intro.ts, imported only by
// route-helpers.tsx — never by index.ts.

import type { CountriesFile, CountryStats } from "./types";

export interface Violation {
  readonly country: string;
  readonly field: string;
  readonly message: string;
}

const ISO2_RE = /^[A-Z]{2}$/;
// eslint-disable-next-line security/detect-unsafe-regex -- bounded by the schema's own maxLength: 80 on every string this pattern tests; no unbounded input reaches it.
const SLUG_RE = /^[a-z0-9]+(-[a-z0-9]+)*$/;
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;
const ROLE_FAMILY_KEY_RE = /^[a-z0-9-]{1,40}$/;
const CURRENCY_RE = /^[A-Z]{3}$/;
const NON_NEGATIVE_INTEGER_MSG = "must be a non-negative integer";
const MUST_BE_OBJECT_MSG = "must be an object";
const CURRENCY_FIELD = "currency";
const SALARY_RANGES_FIELD = "salary_ranges";

const LOCALES = ["en", "es", "pt"] as const;
const SALARY_FIELDS = ["p25", "p50", "p75"] as const;
const CONFIG_FIELDS = ["min_jobs", "min_salaried_jobs"] as const;

// Exported so validate.schema-pin.test.ts can assert these stay equal to
// web/schemas/countries.v1.json's own key sets (review cycle 1, finding 9):
// this file hand-reimplements that schema (see the header comment above
// for why), and nothing previously stopped the two from silently diverging.
export const ROOT_REQUIRED = ["version", "generated", "countries"] as const;

export const COUNTRY_REQUIRED = [
  "iso2",
  "names",
  "slugs",
  "updated",
  "eligible_jobs",
  "by_work_mode",
  "by_role_family",
  "top_companies",
  "salaried_jobs",
  "english_required_share",
  "employment_split",
] as const;

const COUNTRY_ALLOWED = new Set<string>([...COUNTRY_REQUIRED, "salary_ranges"]);
const LOCALIZED_ALLOWED = new Set<string>(LOCALES);
export const WORK_MODE_ALLOWED = new Set(["remote", "hybrid", "onsite"]);
export const EMPLOYMENT_ALLOWED = new Set(["employee", "contractor"]);
const SALARY_ALLOWED = new Set<string>([CURRENCY_FIELD, ...SALARY_FIELDS]);

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** Collects violations for one country (or "(file)" for a top-level problem), so every check function needs only this plus the data to check — never a separate (violations, country) pair. */
class Reporter {
  readonly violations: Violation[] = [];
  constructor(private readonly country: string) {}

  push(field: string, message: string): void {
    this.violations.push({ country: this.country, field, message });
  }

  /** `additionalProperties: false`, applied to any object field. */
  extraKeys(field: string, obj: Readonly<Record<string, unknown>>, allowed: ReadonlySet<string>): void {
    for (const key of Object.keys(obj)) {
      if (!allowed.has(key)) {
        this.push(`${field}.${key}`, "additionalProperties: false forbids this key");
      }
    }
  }
}

function checkLocalizedText(reporter: Reporter, field: string, value: unknown, pattern?: RegExp): void {
  if (!isPlainObject(value)) {
    reporter.push(field, "must be an object with en/es/pt");
    return;
  }
  reporter.extraKeys(field, value, LOCALIZED_ALLOWED);
  for (const locale of LOCALES) {
    // eslint-disable-next-line security/detect-object-injection -- locale is drawn from the fixed LOCALES tuple above, never external input.
    const leaf = value[locale];
    if (typeof leaf !== "string" || leaf.length === 0) {
      reporter.push(`${field}.${locale}`, "must be a non-empty string");
    } else if (pattern !== undefined && !pattern.test(leaf)) {
      reporter.push(`${field}.${locale}`, `"${leaf}" does not match ${String(pattern)}`);
    }
  }
}

interface CountShapeOptions {
  readonly allowed: ReadonlySet<string>;
  readonly max: number;
}

/** A map of key -> non-negative integer count, each no larger than `max` (eligible_jobs — breakdowns may be partial, but never exceed the total, data-model.md invariant 2). */
function checkCountShape(reporter: Reporter, field: string, value: unknown, options: CountShapeOptions): void {
  if (!isPlainObject(value)) {
    reporter.push(field, "must be an object of non-negative integer counts");
    return;
  }
  reporter.extraKeys(field, value, options.allowed);
  for (const [key, count] of Object.entries(value)) {
    if (typeof count !== "number" || !Number.isInteger(count) || count < 0) {
      reporter.push(`${field}.${key}`, NON_NEGATIVE_INTEGER_MSG);
    } else if (count > options.max) {
      reporter.push(`${field}.${key}`, `${String(count)} exceeds eligible_jobs (${String(options.max)})`);
    }
  }
}

function checkTopCompanies(reporter: Reporter, value: unknown): void {
  if (!Array.isArray(value)) {
    reporter.push("top_companies", "must be an array");
    return;
  }
  if (value.length > 10) {
    reporter.push("top_companies", "must have at most 10 entries");
  }
  value.forEach((entry: unknown, index: number) => {
    const field = `top_companies[${String(index)}]`;
    if (!isPlainObject(entry)) {
      reporter.push(field, "must be an object with name and count");
      return;
    }
    reporter.extraKeys(field, entry, new Set(["name", "count"]));
    const { name, count } = entry;
    if (typeof name !== "string" || name.length === 0 || name.length > 200) {
      reporter.push(`${field}.name`, "must be a string, 1-200 characters");
    }
    if (typeof count !== "number" || !Number.isInteger(count) || count < 1) {
      reporter.push(`${field}.count`, "must be an integer >= 1");
    }
  });
}

function checkSalaryRanges(reporter: Reporter, value: unknown): void {
  if (value === undefined) {
    return;
  }
  if (!isPlainObject(value)) {
    reporter.push(SALARY_RANGES_FIELD, MUST_BE_OBJECT_MSG);
    return;
  }
  reporter.extraKeys(SALARY_RANGES_FIELD, value, SALARY_ALLOWED);
  // eslint-disable-next-line security/detect-object-injection -- CURRENCY_FIELD is the fixed literal "currency", never external input.
  const currency = value[CURRENCY_FIELD];
  if (typeof currency !== "string" || !CURRENCY_RE.test(currency)) {
    reporter.push(`${SALARY_RANGES_FIELD}.${CURRENCY_FIELD}`, "must be a 3-letter uppercase currency code");
  }
  for (const key of SALARY_FIELDS) {
    // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed SALARY_FIELDS tuple above, never external input.
    const n = value[key];
    if (typeof n !== "number" || !Number.isInteger(n) || n < 0) {
      reporter.push(`${SALARY_RANGES_FIELD}.${key}`, NON_NEGATIVE_INTEGER_MSG);
    }
  }
}

function checkIdentity(reporter: Reporter, raw: Readonly<Record<string, unknown>>): void {
  if (typeof raw["iso2"] !== "string" || !ISO2_RE.test(raw["iso2"])) {
    reporter.push("iso2", "must be two uppercase letters");
  }
  checkLocalizedText(reporter, "names", raw["names"]);
  checkLocalizedText(reporter, "slugs", raw["slugs"], SLUG_RE);
  if (typeof raw["updated"] !== "string" || !DATE_RE.test(raw["updated"])) {
    reporter.push("updated", "must be a YYYY-MM-DD date");
  }
}

function checkBreakdowns(reporter: Reporter, raw: Readonly<Record<string, unknown>>): number {
  const eligibleJobs = typeof raw["eligible_jobs"] === "number" ? raw["eligible_jobs"] : Number.POSITIVE_INFINITY;
  if (typeof raw["eligible_jobs"] !== "number" || !Number.isInteger(raw["eligible_jobs"]) || raw["eligible_jobs"] < 0) {
    reporter.push("eligible_jobs", NON_NEGATIVE_INTEGER_MSG);
  }
  checkCountShape(reporter, "by_work_mode", raw["by_work_mode"], { allowed: WORK_MODE_ALLOWED, max: eligibleJobs });
  if (!isPlainObject(raw["by_role_family"])) {
    reporter.push("by_role_family", MUST_BE_OBJECT_MSG);
    return eligibleJobs;
  }
  const roleFamilyKeys = Object.keys(raw["by_role_family"]);
  for (const key of roleFamilyKeys) {
    if (!ROLE_FAMILY_KEY_RE.test(key)) {
      reporter.push(`by_role_family.${key}`, "key must match ^[a-z0-9-]{1,40}$");
    }
  }
  checkCountShape(reporter, "by_role_family", raw["by_role_family"], {
    allowed: new Set(roleFamilyKeys),
    max: eligibleJobs,
  });
  return eligibleJobs;
}

function checkCompensation(reporter: Reporter, raw: Readonly<Record<string, unknown>>, eligibleJobs: number): void {
  if (typeof raw["salaried_jobs"] !== "number" || !Number.isInteger(raw["salaried_jobs"]) || raw["salaried_jobs"] < 0) {
    reporter.push("salaried_jobs", NON_NEGATIVE_INTEGER_MSG);
  }
  checkSalaryRanges(reporter, raw["salary_ranges"]);
  if (
    typeof raw["english_required_share"] !== "number" ||
    raw["english_required_share"] < 0 ||
    raw["english_required_share"] > 1
  ) {
    reporter.push("english_required_share", "must be a number between 0 and 1");
  }
  checkCountShape(reporter, "employment_split", raw["employment_split"], {
    allowed: EMPLOYMENT_ALLOWED,
    max: eligibleJobs,
  });
  for (const key of ["employee", "contractor"] as const) {
    if (isPlainObject(raw["employment_split"]) && !(key in raw["employment_split"])) {
      reporter.push(`employment_split.${key}`, "is required");
    }
  }
}

function checkCountry(allViolations: Violation[], raw: unknown, index: number): void {
  const label = isPlainObject(raw) && typeof raw["iso2"] === "string" ? raw["iso2"] : `countries[${String(index)}]`;
  const reporter = new Reporter(label);
  if (!isPlainObject(raw)) {
    reporter.push("(country)", MUST_BE_OBJECT_MSG);
    allViolations.push(...reporter.violations);
    return;
  }
  for (const required of COUNTRY_REQUIRED) {
    if (!(required in raw)) {
      reporter.push(required, "is required");
    }
  }
  reporter.extraKeys("(country)", raw, COUNTRY_ALLOWED);

  checkIdentity(reporter, raw);
  const eligibleJobs = checkBreakdowns(reporter, raw);
  checkTopCompanies(reporter, raw["top_companies"]);
  checkCompensation(reporter, raw, eligibleJobs);
  allViolations.push(...reporter.violations);
}

function checkSlugUniqueness(violations: Violation[], countries: readonly CountryStats[]): void {
  for (const locale of LOCALES) {
    const seen = new Map<string, string>();
    for (const c of countries) {
      // eslint-disable-next-line security/detect-object-injection -- locale is drawn from the fixed LOCALES tuple above, never external input.
      const slug = c.slugs[locale];
      const owner = seen.get(slug);
      if (owner !== undefined) {
        violations.push({
          country: c.iso2,
          field: `slugs.${locale}`,
          message: `"${slug}" collides with ${owner}'s ${locale} slug`,
        });
      } else {
        seen.set(slug, c.iso2);
      }
    }
  }
}

/** Validates the whole file's shape. Does not check the country-intro files; see validate-intro.ts. */
export function validateCountriesFile(data: unknown): Violation[] {
  const violations: Violation[] = [];
  if (!isPlainObject(data)) {
    return [{ country: "(file)", field: "(root)", message: MUST_BE_OBJECT_MSG }];
  }
  if (data["version"] !== 1) {
    violations.push({ country: "(file)", field: "version", message: "must be the literal number 1" });
  }
  if (typeof data["generated"] !== "string" || !DATE_RE.test(data["generated"])) {
    violations.push({ country: "(file)", field: "generated", message: "must be a YYYY-MM-DD date" });
  }
  // Empty is valid: an environment with no active settings or no country list has no countries (cmd/stats countries).
  if (!Array.isArray(data["countries"])) {
    violations.push({ country: "(file)", field: "countries", message: "must be an array" });
    return violations;
  }
  data["countries"].forEach((raw: unknown, index: number) => {
    checkCountry(violations, raw, index);
  });
  if (violations.length === 0) {
    checkSlugUniqueness(violations, data["countries"] as CountryStats[]);
  }
  return violations;
}

/** The set of countries being validated must carry a usable config, since publication is undefined without it. */
export function validateConfig(data: Pick<CountriesFile, "config">): Violation[] {
  if (!isPlainObject(data.config)) {
    return [{ country: "(file)", field: "config", message: "must be present with min_jobs and min_salaried_jobs" }];
  }
  const violations: Violation[] = [];
  for (const key of CONFIG_FIELDS) {
    // eslint-disable-next-line security/detect-object-injection -- key is drawn from the fixed CONFIG_FIELDS tuple above, never external input.
    const n = data.config[key];
    if (typeof n !== "number" || !Number.isInteger(n) || n < 1) {
      violations.push({ country: "(file)", field: `config.${key}`, message: "must be an integer >= 1" });
    }
  }
  return violations;
}

export function formatViolations(violations: readonly Violation[]): string {
  return violations.map((v) => `  ${v.country}: ${v.field} — ${v.message}`).join("\n");
}

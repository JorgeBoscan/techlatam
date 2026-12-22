// The pieces of validate.ts that validate-roles.ts shares: the violation record, the reporter and the small shape
// checks. Kept apart so the two files import each other's helpers without a cycle.

export interface Violation {
  readonly country: string;
  readonly field: string;
  readonly message: string;
}

// eslint-disable-next-line security/detect-unsafe-regex -- bounded by the schema's own maxLength: 80 on every string this pattern tests; no unbounded input reaches it.
export const SLUG_RE = /^[a-z0-9]+(-[a-z0-9]+)*$/;
export const NON_NEGATIVE_INTEGER_MSG = "must be a non-negative integer";
export const MUST_BE_OBJECT_MSG = "must be an object";
export const LOCALES = ["en", "es", "pt"] as const;
export const WORK_MODE_ALLOWED = new Set(["remote", "hybrid", "onsite"]);
export const EMPLOYMENT_ALLOWED = new Set(["employee", "contractor"]);
const LOCALIZED_ALLOWED = new Set<string>(LOCALES);

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

/** Collects violations for one country (or "(file)" for a top-level problem), so every check function needs only this plus the data to check — never a separate (violations, country) pair. */
export class Reporter {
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

export function checkLocalizedText(reporter: Reporter, field: string, value: unknown, pattern?: RegExp): void {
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

export interface CountShapeOptions {
  readonly allowed: ReadonlySet<string>;
  readonly max: number;
}

/** A map of key -> non-negative integer count, each no larger than `max` (eligible_jobs — breakdowns may be partial, but never exceed the total, data-model.md invariant 2). */
export function checkCountShape(reporter: Reporter, field: string, value: unknown, options: CountShapeOptions): void {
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

export function checkTopCompanies(reporter: Reporter, value: unknown, maxItems: number, field = "top_companies"): void {
  if (!Array.isArray(value)) {
    reporter.push(field, "must be an array");
    return;
  }
  if (value.length > maxItems) {
    reporter.push(field, `must have at most ${String(maxItems)} entries`);
  }
  value.forEach((entry: unknown, index: number) => {
    const at = `${field}[${String(index)}]`;
    if (!isPlainObject(entry)) {
      reporter.push(at, "must be an object with name and count");
      return;
    }
    reporter.extraKeys(at, entry, new Set(["name", "count"]));
    const { name, count } = entry;
    if (typeof name !== "string" || name.length === 0 || name.length > 200) {
      reporter.push(`${at}.name`, "must be a string, 1-200 characters");
    }
    if (typeof count !== "number" || !Number.isInteger(count) || count < 1) {
      reporter.push(`${at}.count`, "must be an integer >= 1");
    }
  });
}

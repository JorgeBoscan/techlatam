// The Coverage page's data (PRD F9), beside `index.ts`: the public pages' one permitted data module. Same
// guarantees as there: the file is validated when it is loaded (an invalid file fails the build, so the site
// never ships a page built from invalid data), and its shape has no job-title, description, URL or id field,
// so a public page cannot render one by misuse of this module. Mirrors schemas/coverage.v1.json (the Go
// writer, cmd/stats, validates against that schema before writing); `coverage.test.ts` pins the key sets.
//
// Free of Node built-ins, like validate.ts, so nothing here can break a client bundle.

import emptyCoverageData from "../../../fixtures/coverage.empty.json";
import coverageData from "../../../fixtures/coverage.json";
import { JOB_SOURCES } from "../../app/[locale]/(public)/sources/sources-data";
import { formatViolations, type Violation } from "./validate";

export interface CoverageBoard {
  readonly key: string;
  readonly open_jobs: number;
}

export interface CoverageCompany {
  readonly name: string;
  readonly open_jobs: number;
}

export interface CoverageFile {
  readonly version: 1;
  readonly generated: string;
  readonly total_open_jobs: number;
  readonly boards: readonly CoverageBoard[];
  readonly companies: readonly CoverageCompany[];
}

// Exported so coverage.test.ts can pin them to schemas/coverage.v1.json.
export const COVERAGE_REQUIRED = ["version", "generated", "total_open_jobs", "boards", "companies"] as const;
export const BOARD_REQUIRED = ["key", "open_jobs"] as const;
export const COMPANY_REQUIRED = ["name", "open_jobs"] as const;

const WHERE = "coverage.json";
const MUST_BE_OBJECT = "must be an object";
const MIN_ONE = "must be an integer of at least 1";
const DATE_RE = /^\d{4}-\d{2}-\d{2}$/;
const BOARD_KEY_RE = /^[a-z0-9-]{1,40}$/;
const COMPANY_NAME_MAX = 120;

/**
 * A job site's key in the settings data, when it differs from the name the Sources page files it under
 * (`credit` in sources-data.ts). The aggregate writes the settings key.
 */
const SITE_KEY_CREDIT: Readonly<Record<string, string>> = { getonbrd: "getonboard" };

function creditFor(key: string): string {
  // eslint-disable-next-line security/detect-object-injection -- key is looked up in a fixed two-line table and falls back to itself; it is only compared, never used to reach anything.
  return SITE_KEY_CREDIT[key] ?? key;
}

function boardSource(key: string): (typeof JOB_SOURCES)[number] | undefined {
  return JOB_SOURCES.find((s) => s.kind === "board" && s.credit === creditFor(key));
}

// What a file's objects may hold before validation: every field unknown, so dot access type-checks.
interface RawBoard {
  readonly key?: unknown;
  readonly open_jobs?: unknown;
}
interface RawCompany {
  readonly name?: unknown;
  readonly open_jobs?: unknown;
}
interface RawFile {
  readonly version?: unknown;
  readonly generated?: unknown;
  readonly total_open_jobs?: unknown;
  readonly boards?: unknown;
  readonly companies?: unknown;
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isCount(value: unknown, min: number): boolean {
  return typeof value === "number" && Number.isInteger(value) && value >= min;
}

/** `required` and `additionalProperties: false` for one object. */
function checkShape(out: Violation[], field: string, obj: Record<string, unknown>, required: readonly string[]): void {
  for (const key of required) {
    if (!(key in obj)) {
      out.push({ country: WHERE, field: `${field}.${key}`, message: "is required" });
    }
  }
  for (const key of Object.keys(obj)) {
    if (!required.includes(key)) {
      out.push({ country: WHERE, field: `${field}.${key}`, message: "additionalProperties: false forbids this key" });
    }
  }
}

function checkBoard(out: Violation[], field: string, board: unknown): void {
  if (!isPlainObject(board)) {
    out.push({ country: WHERE, field, message: MUST_BE_OBJECT });
    return;
  }
  checkShape(out, field, board, BOARD_REQUIRED);
  const b: RawBoard = board;
  if (typeof b.key !== "string" || !BOARD_KEY_RE.test(b.key) || boardSource(b.key) === undefined) {
    out.push({ country: WHERE, field: `${field}.key`, message: "must be the key of a job board on the Sources page" });
  }
  if (!isCount(b.open_jobs, 1)) {
    out.push({ country: WHERE, field: `${field}.open_jobs`, message: MIN_ONE });
  }
}

function checkCompany(out: Violation[], field: string, company: unknown): void {
  if (!isPlainObject(company)) {
    out.push({ country: WHERE, field, message: MUST_BE_OBJECT });
    return;
  }
  checkShape(out, field, company, COMPANY_REQUIRED);
  const c: RawCompany = company;
  if (typeof c.name !== "string" || c.name.length < 1 || c.name.length > COMPANY_NAME_MAX) {
    out.push({ country: WHERE, field: `${field}.name`, message: `must be 1-${String(COMPANY_NAME_MAX)} characters` });
  }
  if (!isCount(c.open_jobs, 1)) {
    out.push({ country: WHERE, field: `${field}.open_jobs`, message: MIN_ONE });
  }
}

function checkList(out: Violation[], field: string, list: unknown, check: typeof checkBoard): void {
  if (!Array.isArray(list)) {
    out.push({ country: WHERE, field, message: "must be an array" });
    return;
  }
  list.forEach((item: unknown, i) => {
    check(out, `${field}[${String(i)}]`, item);
  });
}

/** Every way `data` breaks the coverage.v1 contract; an empty list means it is valid. */
export function validateCoverageFile(data: unknown): Violation[] {
  const out: Violation[] = [];
  if (!isPlainObject(data)) {
    return [{ country: WHERE, field: "(file)", message: MUST_BE_OBJECT }];
  }
  checkShape(out, "(file)", data, COVERAGE_REQUIRED);
  const f: RawFile = data;
  if (f.version !== 1) {
    out.push({ country: WHERE, field: "version", message: "must be 1" });
  }
  if (typeof f.generated !== "string" || !DATE_RE.test(f.generated) || Number.isNaN(Date.parse(f.generated))) {
    out.push({ country: WHERE, field: "generated", message: "must be a YYYY-MM-DD date" });
  }
  if (!isCount(f.total_open_jobs, 0)) {
    out.push({ country: WHERE, field: "total_open_jobs", message: "must be a non-negative integer" });
  }
  checkList(out, "boards", f.boards, checkBoard);
  checkList(out, "companies", f.companies, checkCompany);
  return out;
}

export interface Coverage extends CoverageFile {
  /** The public name of a board, from the Sources page's list: never a link, never a logo. */
  boardName(key: string): string;
}

/** Validates `data` and wraps it for the page. Throws, naming every problem, so a bad file fails the build. */
export function loadCoverage(data: unknown): Coverage {
  const violations = validateCoverageFile(data);
  if (violations.length > 0) {
    throw new Error(`web/fixtures/coverage.json is invalid:\n${formatViolations(violations)}`);
  }
  const file = data as CoverageFile;
  return {
    ...file,
    boardName: (key) => boardSource(key)?.name ?? key,
  };
}

/** Empty state ⇔ no boards and no companies (data-model.md invariant 3). */
export function isCoverageEmpty(file: Pick<CoverageFile, "boards" | "companies">): boolean {
  return file.boards.length === 0 && file.companies.length === 0;
}

/**
 * The file the page is built from. `COVERAGE_FIXTURE=empty` (read at build time only) picks the empty
 * file: that is how the empty state is built and photographed.
 */
export function coverage(): Coverage {
  return loadCoverage(process.env["COVERAGE_FIXTURE"] === "empty" ? emptyCoverageData : coverageData);
}

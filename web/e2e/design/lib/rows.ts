import { existsSync, readdirSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import type { Page } from "@playwright/test";

// One row per screen, in web/e2e/design/rows/<screen>.ts (default export).
// Adding a screen to the design check is adding that file, its interaction
// spec and its checklist; nothing in the tool changes.
export interface ScreenState {
  /** "default" needs no `prepare`; any other name must drive the page there. */
  name: string;
  prepare?: (page: Page) => Promise<void>;
  /** Emulate prefers-reduced-motion: reduce for this state. */
  reducedMotion?: boolean;
}

export interface ScreenRow {
  /** Kebab case; also the out/ folder name. */
  screen: string;
  /** File in docs/design/pages the checklist was written from. Read as source only, never opened in a browser. */
  design: string;
  /** File in docs/design/checklists. */
  checklist: string;
  /** Reference image in docs/design/screenshots/{desktop,phone}-{light,dark}/, e.g. "NotFound.png". */
  reference: string;
  /** Built route, locale included. */
  route: string;
  states: ScreenState[];
  /** Default: both. */
  widths?: (390 | 1440)[];
  /** Default true: adds a dark capture at each width. */
  dark?: boolean;
}

const HERE = fileURLToPath(new URL(".", import.meta.url));
export const ROWS_DIR = resolve(HERE, "../rows");
export const OUT_DIR = resolve(HERE, "../out");
const DESIGN_DIR = resolve(HERE, "../../../../docs/design");
export const PAGES_DIR = join(DESIGN_DIR, "pages");
export const CHECKLISTS_DIR = join(DESIGN_DIR, "checklists");
export const SCREENSHOTS_DIR = join(DESIGN_DIR, "screenshots");
export const REFERENCE_FOLDERS = ["desktop-light", "desktop-dark", "phone-light", "phone-dark"];

export async function loadRows(dir: string = ROWS_DIR): Promise<ScreenRow[]> {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is the rows folder or a test fixture.
  const files = readdirSync(dir)
    .filter((f) => f.endsWith(".ts"))
    .sort((a, b) => a.localeCompare(b));
  const modules = await Promise.all(files.map((f) => import(join(dir, f)) as Promise<{ default: ScreenRow }>));
  return modules.map((m) => m.default);
}

function exists(dir: string, file: string): boolean {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is a fixed docs folder; file is a row field.
  return existsSync(join(dir, file));
}

function validateCaptures(row: ScreenRow): string[] {
  const problems: string[] = [];
  if (row.states.length === 0) {
    problems.push(`${row.screen}: no states`);
  }
  if (row.widths?.length === 0) {
    problems.push(`${row.screen}: widths is empty`);
  }
  for (const state of row.states) {
    if (state.name !== "default" && state.prepare === undefined) {
      problems.push(`${row.screen}: state ${state.name} has no prepare`);
    }
  }
  return problems;
}

function validateRow(row: ScreenRow, pagesDir: string, checklistsDir: string, shotsDir: string): string[] {
  const problems: string[] = [];
  if (!exists(pagesDir, row.design)) {
    problems.push(`${row.screen}: design file ${row.design} does not exist`);
  }
  if (!exists(checklistsDir, row.checklist)) {
    problems.push(`${row.screen}: checklist ${row.checklist} does not exist`);
  }
  for (const folder of REFERENCE_FOLDERS) {
    if (!exists(join(shotsDir, folder), row.reference)) {
      problems.push(`${row.screen}: reference image ${folder}/${row.reference} does not exist`);
    }
  }
  problems.push(...validateCaptures(row));
  return problems;
}

/** Every problem with the rows, as readable strings; empty when they are sound. Checks existence only, never opens a design file. */
export function validateRows(
  rows: ScreenRow[],
  pagesDir = PAGES_DIR,
  checklistsDir = CHECKLISTS_DIR,
  shotsDir = SCREENSHOTS_DIR,
): string[] {
  const seen = new Set<string>();
  return rows.flatMap((row) => {
    const duplicate = seen.has(row.screen) ? [`${row.screen}: screen name is not unique`] : [];
    seen.add(row.screen);
    return [...duplicate, ...validateRow(row, pagesDir, checklistsDir, shotsDir)];
  });
}

import { SENIORITY_OPTIONS } from "@/components/app/forms/onboarding-options";
import { ROLE_FAMILY_ORDER } from "@/components/app/list/filters/filter-options";
import { t, tOptional } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { type Cell, pointsChange, shown, type SortDirection, stepShare } from "./usage-model";

/** The CV statistics tab's arithmetic, apart from any markup (spec FR-012..FR-016). */
export type CVStatistics = components["schemas"]["CVStatistics"];
export type CVRow = components["schemas"]["CVStatisticsRow"];
export type CVJobs = components["schemas"]["CVStatisticsJobs"];

/** True when the figures are not shown at all: fewer than k people agreed (an exact count under k is never drawn). */
export function notEnoughPeople(data: CVStatistics): boolean {
  const n = shown(data.consenting_users);
  return n === null || n < data.min_group;
}

/** The people count to draw: the number, or `{ lt: k }` whenever it is hidden or under k. */
export function peopleCell(cell: Cell | undefined, k: number): Cell {
  const n = shown(cell);
  return n === null || n < k ? { lt: k } : n;
}

/** A rate (0..1) as percent for a bar's width, 0 to 100; 0 when it is missing. */
export const barPercent = (rate: number | undefined): number => Math.min(100, Math.max(0, (rate ?? 0) * 100));

/**
 * Bar widths (0 to 100) for one group of rates, each scaled to the largest in the group so the largest is full width.
 * The render's widths are placeholders; v1-47 (DECISIONS) draws bars from the value, scaled to the largest in the group.
 * A hidden or absent rate draws no bar and does not count toward the largest; a group of zeros has empty bars.
 * Used for the tailored card's two pairs and the skills' interview-rate column; the funnel and the table rate cells of
 * the tailored and role tables stay width = rate (`barPercent`).
 */
export function scaleToLargest(rates: readonly (number | undefined)[]): number[] {
  const peak = Math.max(0, ...rates.map((r) => r ?? 0));
  return rates.map((r) => (r === undefined || peak === 0 ? 0 : (r / peak) * 100));
}

/** A rate (0..1) as the whole percent the page draws. The one place it is rounded, so a figure and a change between two figures cannot disagree. */
export const wholePercent = (rate: number): number => Math.round(rate * 100);

/** A row's interview rate minus the overall one, in points, between the two whole percents shown; null when either side is missing. */
export function vsAverage(rate: number | undefined, overall: number | undefined): number | null {
  return pointsChange(
    rate === undefined ? null : wholePercent(rate),
    overall === undefined ? null : wholePercent(overall),
  );
}

export interface FunnelStep {
  readonly key: "applied" | "interview" | "offer";
  readonly cell: Cell;
  /** Width of the bar, 0..1 of the applications; 0 over a hidden figure. */
  readonly bar: number;
  /** Share of the applications, for the "% of applied" text; null on Applied and over a hidden figure. */
  readonly share: number | null;
}

/** The funnel's three steps: every bar is measured against the applications, and nothing is drawn over a hidden figure. */
export function funnelSteps(jobs: CVJobs): FunnelStep[] {
  const applied = shown(jobs.applied);
  const step = (key: "interview" | "offer", cell: Cell): FunnelStep => {
    const share = stepShare(cell, jobs.applied);
    return { key, cell, bar: share ?? 0, share };
  };
  return [
    { key: "applied", cell: jobs.applied, bar: applied !== null && applied > 0 ? 1 : 0, share: null },
    step("interview", jobs.interview),
    step("offer", jobs.offer),
  ];
}

export type CvSortKey = "key" | "people" | "applied" | "interview" | "vsAverage";

/** A row's number in a numeric column, or null when it is hidden or missing (a hidden value sorts last). */
function sortValue(row: CVRow, key: Exclude<CvSortKey, "key">, overall: number | undefined): number | null {
  switch (key) {
    case "people":
      return shown(row.people);
    case "applied":
      return row.hidden_reason === undefined ? shown(row.applied) : null;
    case "interview":
      return row.interview_rate ?? null;
    case "vsAverage":
      return vsAverage(row.interview_rate, overall);
  }
}

/** The skills in the chosen order; a hidden or missing value sorts last in both directions, ties by name. */
export function sortSkills(
  rows: readonly CVRow[],
  key: CvSortKey,
  direction: SortDirection,
  overall: number | undefined,
): CVRow[] {
  const sign = direction === "desc" ? -1 : 1;
  if (key === "key") return [...rows].sort((a, b) => sign * a.key.localeCompare(b.key));
  return [...rows].sort((a, b) => {
    const x = sortValue(a, key, overall);
    const y = sortValue(b, key, overall);
    if (x === null || y === null) {
      if (x === y) return a.key.localeCompare(b.key);
      return x === null ? 1 : -1;
    }
    return sign * (x - y) || a.key.localeCompare(b.key);
  });
}

/** The direction a column opens in when picked: text A to Z, numbers high to low. */
export const firstDirection = (key: CvSortKey): SortDirection => (key === "key" ? "asc" : "desc");

export interface RoleLabel {
  readonly family: string;
  readonly level: string;
}

/** `family|level` as the words of the profile and the filters ("Engineering", "Lead / Staff"); a missing label is the key. */
export function roleLabel(locale: Locale, key: string): RoleLabel {
  const [family = key, level = ""] = key.split("|");
  return {
    family: tOptional(locale, "today", `filters.roleFamily.${family}`) ?? family,
    level: level === "" ? "" : (tOptional(locale, "onboarding", `seniorityOptions.${level}`) ?? level),
  };
}

/** Where a value sits in a known order; one that is not in it goes last. */
const rankIn = (order: readonly string[], value: string): number => {
  const at = order.indexOf(value);
  return at === -1 ? order.length : at;
};

/** The role rows in the design's order: families as the filters list them, then levels as the profile lists them. */
export function orderRoles(locale: Locale, rows: readonly CVRow[]): { row: CVRow; label: RoleLabel }[] {
  const parts = (row: CVRow): [string, string] => {
    const [family = row.key, level = ""] = row.key.split("|");
    return [family, level];
  };
  return rows
    .map((row) => ({ row, label: roleLabel(locale, row.key) }))
    .sort((a, b) => {
      const [fa, la] = parts(a.row);
      const [fb, lb] = parts(b.row);
      return (
        rankIn(ROLE_FAMILY_ORDER, fa) - rankIn(ROLE_FAMILY_ORDER, fb) ||
        rankIn(SENIORITY_OPTIONS, la) - rankIn(SENIORITY_OPTIONS, lb) ||
        a.row.key.localeCompare(b.row.key)
      );
    });
}

type AdminKey = Parameters<typeof t<"admin">>[2];
type CvKey = AdminKey extends infer K ? (K extends `usage.cv.${infer Rest}` ? Rest : never) : never;

/** A string of this tab, `usage.cv.<key>` in the admin dictionary. */
export const cvText = (locale: Locale, key: CvKey, params?: Record<string, string | number>): string =>
  t(locale, "admin", `usage.cv.${key}`, params);

import type { components } from "@/types/api";

/**
 * The Usage page's arithmetic, apart from any markup: what a cell is, how a change reads, and every value the page
 * derives (error rate, "No referrer (direct)", the funnel's shares, retention, source value). A figure about fewer than
 * k people is `{ lt: k }`: every helper treats it as "no number", so a derived value over it is `null`, never a guess.
 */
export type Cell = components["schemas"]["UsageCohortCell"];
export interface Hidden {
  readonly lt: number;
}
export type Series = components["schemas"]["UsageSeries"];
export type Point = components["schemas"]["UsagePoint"];
export type UsageOperations = components["schemas"]["UsageOperations"];
export type UsageTraffic = components["schemas"]["UsageTraffic"];
export type UsageProduct = components["schemas"]["UsageProduct"];

export const isHidden = (cell: Cell | null | undefined): cell is Hidden => typeof cell === "object" && cell !== null;

/** The shown number of a cell; null when it is hidden, missing or not collected. */
export function shown(cell: Cell | null | undefined): number | null {
  return typeof cell === "number" ? cell : null;
}

/** A series' total as a cell: `{ lt }` when the server hid it, else the number (or null when nothing was collected). */
export function seriesTotal(series: Series): Cell | null {
  return series.total_lt === undefined ? series.total : { lt: series.total_lt };
}

/** A series' previous total, the same way. */
export function seriesPrevious(series: Series): Cell | null {
  return series.previous_total_lt === undefined ? series.previous_total : { lt: series.previous_total_lt };
}

/** (current - previous) / previous; null when either side is hidden or missing, or the previous is 0. */
export function ratioChange(current: Cell | null | undefined, previous: Cell | null | undefined): number | null {
  const now = shown(current);
  const before = shown(previous);
  if (now === null || before === null || before === 0) return null;
  return (now - before) / before;
}

/** current - previous in points; null when either is missing. */
export function pointsChange(current: number | null | undefined, previous: number | null | undefined): number | null {
  return current === null || current === undefined || previous === null || previous === undefined
    ? null
    : current - previous;
}

export type ChangeUnit = "pct" | "pts";

/** A change as the chip shows it: an arrow and a rounded number (whole percent, points to one decimal). */
export function changeParts(
  change: number | null | undefined,
  unit: ChangeUnit,
): { readonly arrow: "▲" | "▼" | ""; readonly value: number } | null {
  if (change === null || change === undefined) return null;
  const scaled = unit === "pct" ? Math.round(change * 100) : Math.round(change * 10) / 10;
  if (scaled === 0) return { arrow: "", value: 0 };
  return { arrow: scaled > 0 ? "▲" : "▼", value: Math.abs(scaled) };
}

/** True when a chart has something to draw or to say: a value, a zero or a hidden day. */
export function hasValues(points: readonly Point[]): boolean {
  return points.some((p) => p.value !== null || p.lt !== undefined);
}

/** Bar heights as percent of the largest day; null (no bar) for a day not collected or hidden. */
export function barHeights(points: readonly Point[]): (number | null)[] {
  const peak = Math.max(0, ...points.map((p) => p.value ?? 0));
  return points.map((p) => {
    if (p.value === null) return null;
    return peak > 0 ? (p.value / peak) * 100 : 0;
  });
}

/** Two series added day by day (reviews and reports): null only when neither has a value that day. */
export function addPoints(a: readonly Point[], b: readonly Point[]): Point[] {
  return a.map((p, i) => {
    const other = b.at(i);
    const value = p.value === null && (other?.value ?? null) === null ? null : (p.value ?? 0) + (other?.value ?? 0);
    return { date: p.date, value };
  });
}

export interface ErrorRate {
  readonly rate: number | null;
  readonly previous: number | null;
}

function ratePercent(errors: readonly (number | null)[], all: readonly (number | null)[]): number | null {
  if ([...errors, ...all].some((n) => n === null)) return null;
  const total = all.reduce<number>((sum, n) => sum + (n ?? 0), 0);
  if (total === 0) return null;
  return (errors.reduce<number>((sum, n) => sum + (n ?? 0), 0) / total) * 100;
}

/** Server errors (5xx, API and MCP) over every request, in percent, this range and the previous one. */
export function errorRate(r: UsageOperations["requests"]): ErrorRate {
  return {
    rate: ratePercent([r.api_errors_5xx.total, r.mcp_errors_5xx.total], [r.api.total, r.mcp.total]),
    previous: ratePercent(
      [r.api_errors_5xx.previous_total, r.mcp_errors_5xx.previous_total],
      [r.api.previous_total, r.mcp.previous_total],
    ),
  };
}

/** "No referrer (direct)": visits not explained by any referrer row, with its previous derived the same way. */
export function directReferrer(
  visits: { readonly total: number | null; readonly previous_total: number | null },
  rows: readonly { readonly visits: number; readonly previous: number | null }[],
): { readonly visits: number | null; readonly previous: number | null } {
  const named = rows.reduce((sum, row) => sum + row.visits, 0);
  const namedBefore = rows.reduce((sum, row) => sum + (row.previous ?? 0), 0);
  return {
    visits: visits.total === null ? null : Math.max(0, visits.total - named),
    previous: visits.previous_total === null ? null : Math.max(0, visits.previous_total - namedBefore),
  };
}

type CountryRow = UsageTraffic["by_country"][number];

/** The top `top` countries by visits, and one Other row (the rest plus `unknown`, which counts as one country). */
export function splitCountries(
  rows: readonly CountryRow[],
  top: number,
): { readonly named: CountryRow[]; readonly other: { readonly visits: number; readonly count: number } | null } {
  const known = rows.filter((r) => r.country !== "unknown").sort((a, b) => b.visits - a.visits);
  const named = known.slice(0, top);
  const rest = known.slice(top);
  const unknown = rows.filter((r) => r.country === "unknown");
  const count = rest.length + (unknown.length > 0 ? 1 : 0);
  if (count === 0) return { named, other: null };
  const visits = [...rest, ...unknown].reduce((sum, r) => sum + r.visits, 0);
  return { named, other: { visits, count } };
}

/** part / whole as a 0..1 share; null when either is hidden or the whole is 0. */
export function stepShare(part: Cell | null | undefined, whole: Cell | null | undefined): number | null {
  const a = shown(part);
  const b = shown(whole);
  return a === null || b === null || b === 0 ? null : a / b;
}

export type FunnelKey = "signed_up" | "onboarded" | "first_saved" | "first_applied" | "first_mcp";
export type FunnelCells = Readonly<Record<FunnelKey, Cell>>;

export interface FunnelRow {
  readonly key: FunnelKey;
  readonly cell: Cell;
  /** Width of the bar, 0..1 of the sign-ups; null over a hidden cell. */
  readonly bar: number | null;
  /** Share of the step before it (the label says which); null for "Signed up" and over a hidden cell. */
  readonly pct: number | null;
}

/**
 * The funnel's rows: every bar is measured against the sign-ups, and each "%" against the step before it (an AI app
 * against the sign-ups), so a number over a hidden cell, either side, is never drawn.
 */
export function funnelRows(c: FunnelCells): FunnelRow[] {
  const steps: readonly (readonly [FunnelKey, Cell, Cell | null])[] = [
    ["signed_up", c.signed_up, null],
    ["onboarded", c.onboarded, c.signed_up],
    ["first_saved", c.first_saved, c.onboarded],
    ["first_applied", c.first_applied, c.first_saved],
    ["first_mcp", c.first_mcp, c.signed_up],
  ];
  // Nothing to measure against at 0 sign-ups: an empty track, like the other steps.
  const whole = (cell: Cell): number | null => (isHidden(cell) ? null : Number(cell > 0));
  return steps.map(([key, cell, base]) => ({
    key,
    cell,
    bar: key === "signed_up" ? whole(cell) : stepShare(cell, c.signed_up),
    pct: base === null ? null : stepShare(cell, base),
  }));
}

export type RetentionResult =
  | { readonly kind: "share"; readonly share: number }
  | { readonly kind: "hidden"; readonly lt: number }
  | { readonly kind: "none" };

/**
 * One retention cell: a share of the cohort needs both numbers, so a hidden side shows the chip in week 1 and a dash
 * in the later weeks; a week that has not ended (null) is a dash.
 */
export function retentionCell(size: Cell, week: Cell | null, first = false): RetentionResult {
  if (week === null) return { kind: "none" };
  if (isHidden(week)) return { kind: "hidden", lt: week.lt };
  if (isHidden(size)) return first ? { kind: "hidden", lt: size.lt } : { kind: "none" };
  return size === 0 ? { kind: "none" } : { kind: "share", share: week / size };
}

/** The shading of a retention cell: the accent at 20 % for no one up to 50 % for everyone, linear in between. */
export function retentionStrength(share: number): number {
  return 0.2 + 0.3 * Math.min(Math.max(share, 0), 1);
}

export type SourceValueRow = UsageProduct["source_value"][number];
export type SourceSortKey = "open" | "saved" | "applied" | "per100";
export type SortDirection = "asc" | "desc";

/** Applied per 100 open jobs; null when applied is hidden or the source has no open jobs. */
export function per100(row: SourceValueRow): number | null {
  const applied = shown(row.applied);
  return applied === null || row.open === 0 ? null : (applied / row.open) * 100;
}

function sortValue(row: SourceValueRow, key: SourceSortKey): number | null {
  switch (key) {
    case "open":
      return row.open;
    case "per100":
      return per100(row);
    case "saved":
      return shown(row.saved);
    case "applied":
      return shown(row.applied);
  }
}

/** Source value rows in the chosen order; a hidden or empty value sorts last in both directions, ties by name. */
export function sortSourceValue(
  rows: readonly SourceValueRow[],
  key: SourceSortKey,
  direction: SortDirection,
): SourceValueRow[] {
  const sign = direction === "desc" ? -1 : 1;
  return [...rows].sort((a, b) => {
    const x = sortValue(a, key);
    const y = sortValue(b, key);
    if (x === null || y === null) {
      if (x === y) return a.source.localeCompare(b.source);
      return x === null ? 1 : -1;
    }
    return x === y ? a.source.localeCompare(b.source) : sign * (x - y);
  });
}

/**
 * The small-group threshold k, read from the first hidden figure (`{ lt: k }`) anywhere in a response: the API carries
 * k only inside the cells it hides. Undefined when nothing in the response is hidden.
 */
export function findHiddenK(value: unknown): number | undefined {
  if (typeof value !== "object" || value === null) return undefined;
  if ("lt" in value && typeof value.lt === "number") return value.lt;
  for (const child of Object.values(value)) {
    const found = findHiddenK(child);
    if (found !== undefined) return found;
  }
  return undefined;
}

/** True when no figure on a tab has anything to compare with: every change is null (the "no previous period" note). */
export const noPrevious = (changes: readonly (number | null)[]): boolean => changes.every((c) => c === null);

/** Every change the Operations tab shows (those the server sends and those the page computes). */
export function opsChanges(d: UsageOperations): (number | null)[] {
  const total = (s: Series): number | null => shown(seriesTotal(s));
  return [
    d.requests.api.change,
    d.requests.mcp.change,
    d.jobs_open.change,
    d.ai_runs.change,
    d.reviews.change,
    d.job_reports.change,
    d.waitlist.change,
    ratioChange(d.today.active_users, d.today.previous_active_users),
    ratioChange(d.today.signups, d.today.previous_signups),
    pointsChange(total(d.unknown_term_pct), shown(seriesPrevious(d.unknown_term_pct))),
  ];
}

/** Every change the Traffic tab shows. */
export function trafficChanges(d: UsageTraffic): (number | null)[] {
  const rows = [...d.by_page, ...d.by_country, ...d.by_referrer].map((r) => ratioChange(r.visits, r.previous));
  return [d.visits.change, d.unique_visitors.change, d.api_requests.change, d.mcp_requests.change, ...rows];
}

/** Every change the Product tab shows. */
export function productChanges(d: UsageProduct): (number | null)[] {
  const used = [...d.screens, ...d.tools].map((r) => ratioChange("views" in r ? r.views : r.calls, r.previous));
  const channels = [d.channels.web, d.channels.mcp].map((c) => ratioChange(c.active_users, c.previous_active_users));
  return [...used, ...channels];
}

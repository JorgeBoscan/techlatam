import type { components } from "@/types/api";

/**
 * The Usage page's stand-in figures (invented test data, never real names or numbers), built per range with dates that
 * end today in UTC. `shape` picks the state: `default` (nothing over a limit), `alerts` (a failed source, AWS at 84 %, the 5xx
 * rate over its threshold, a sign-up burst), `noAws` (spend unavailable), `empty` (a new service: nothing collected, no
 * previous period) and `small` (every people count under k, no cap).
 */
export type UsageShape = "default" | "alerts" | "noAws" | "empty" | "small";
export type UsageDays = 7 | 30 | 90;
type Operations = components["schemas"]["UsageOperations"];
type Traffic = components["schemas"]["UsageTraffic"];
type Product = components["schemas"]["UsageProduct"];
type Series = components["schemas"]["UsageSeries"];
type Point = components["schemas"]["UsagePoint"];
type Cell = components["schemas"]["UsageCohortCell"];
type Value = number | null | { readonly lt: number };

/** The small-group threshold the fixtures use (`metrics_min_group`). */
export const FIXTURE_K = 5;
const DAY_MS = 86_400_000;
const day = (offset: number): Date => new Date(Math.floor(Date.now() / DAY_MS) * DAY_MS + offset * DAY_MS);
export const isoDay = (offset: number): string => day(offset).toISOString().slice(0, 10);
const choose = <A, B>(condition: boolean, a: A, b: B): A | B => (condition ? a : b);

/** `days` UTC dates, oldest first, the last one today. */
export const usageDates = (days: number): string[] => Array.from({ length: days }, (_, i) => isoDay(i + 1 - days));

/** A smooth, repeatable curve of whole numbers (the design's own `_series`, kept in whole units). */
export function wave(n: number, seed: number, base: number, amp: number): number[] {
  return Array.from({ length: n }, (_, i) => {
    const swing = amp * Math.sin((i + seed) * 0.83) + amp * 0.5 * Math.sin(i * (seed + 2) * 0.37);
    return Math.max(1, Math.round(base + swing + (i / n) * amp * 0.6));
  });
}

interface SeriesOptions {
  level?: boolean;
  change?: number | null;
  empty?: boolean;
}

function point(date: string, v: Value): Point {
  return typeof v === "object" && v !== null ? { date, value: null, lt: v.lt } : { date, value: v };
}

function totalOf(values: readonly Value[], level: boolean): number | null {
  const nums = values.filter((v): v is number => typeof v === "number");
  if (nums.length === 0) return null;
  return level ? (nums.at(-1) ?? null) : nums.reduce((a, b) => a + b, 0);
}

/** A usage series: the total (sum of the days, or the last day for a level) and the previous total from `change`. */
export function series(dates: readonly string[], values: readonly Value[], o: SeriesOptions = {}): Series {
  const vals = o.empty ? dates.map(() => null) : values;
  const points = dates.map((date, i) => point(date, vals.at(i) ?? null));
  // A series of people with a hidden day hides its total too (it could be recovered by subtraction).
  if (points.some((p) => p.lt !== undefined)) {
    return {
      points,
      total: null,
      previous_total: null,
      change: null,
      total_lt: FIXTURE_K,
      previous_total_lt: FIXTURE_K,
    };
  }
  const total = totalOf(vals, o.level ?? false);
  const previous = previousOf(total, o.empty ? null : (o.change ?? null));
  const rel = total !== null && previous ? (total - previous) / previous : null;
  return { points, total, previous_total: previous, change: rel };
}

function previousOf(total: number | null, change: number | null): number | null {
  return total === null || change === null ? null : Math.round(total / (1 + change));
}

const hide = (v: readonly Value[], at: readonly number[]): Value[] =>
  v.map((x, i) => (at.includes(i) ? { lt: FIXTURE_K } : x));

/** What every builder needs: the dates, and the shape's flags. */
function context(days: UsageDays, shape: UsageShape) {
  const dates = usageDates(days);
  const empty = shape === "empty";
  return {
    days,
    dates,
    empty,
    alerts: shape === "alerts",
    small: shape === "small",
    S: (v: readonly Value[], change: number | null, o: SeriesOptions = {}): Series =>
      series(dates, v, { ...o, change, empty }),
  };
}
type Context = ReturnType<typeof context>;

const finished = (): string => `${isoDay(0)}T06:40:00Z`;
const SOURCE_NAMES = ["greenhouse", "lever", "ashby", "getonbrd", "himalayas", "remoteok", "jobicy", "arbeitnow"];

function sourcesLastRun(alerts: boolean): Operations["sources_last_run"] {
  const failed = choose(alerts, "remoteok", "");
  const sources = SOURCE_NAMES.map((name, i) => ({
    name,
    ok: name !== failed,
    open_jobs: choose(name === failed, 0, 140 + i * 37),
    finished_at: finished(),
  }));
  return {
    ok: sources.filter((s) => s.ok).length,
    failed: choose(alerts, 1, 0),
    names_failed: choose(alerts, [failed], []),
    run_finished_at: finished(),
    sources,
  };
}

function requestsOf(c: Context): Operations["requests"] {
  const api = wave(c.days, 1, 900, 200);
  const mcp = wave(c.days, 2, 300, 100);
  const errs = (rate: number, of: number[]): number[] => of.map((x) => Math.round(x * rate));
  const rate = choose(c.alerts, 0.034, 0.006);
  const errorChange = choose(c.alerts, 0.4, -0.1);
  return {
    api: c.S(api, 0.12),
    mcp: c.S(mcp, 0.12),
    api_errors_4xx: c.S(errs(0.02, api), 0.05),
    api_errors_5xx: c.S(errs(rate, api), errorChange),
    mcp_errors_4xx: c.S(errs(0.02, mcp), 0.05),
    mcp_errors_5xx: c.S(errs(rate, mcp), errorChange),
  };
}

function spendOf(shape: UsageShape): Operations["spend"] {
  const alerts = shape === "alerts";
  return {
    aws_month_usd: shape === "noAws" ? null : choose(alerts, 8.4, 4.2),
    aws_ceiling_usd: 10,
    ai_month_usd: choose(alerts, 1.9, 1.05),
    ai_budget_usd: 3,
  };
}

function todayOf(c: Context): Operations["today"] {
  const hiddenOr = (n: number): Cell => choose(c.small, { lt: FIXTURE_K }, n);
  return {
    unique_visitors: null,
    active_users: choose(c.empty, 0, hiddenOr(38)),
    signups: choose(c.empty, 0, choose(c.alerts, 17, 6)),
    signup_burst: c.alerts,
    previous_unique_visitors: null,
    previous_active_users: choose(c.empty, null, hiddenOr(35)),
    previous_signups: choose(c.empty, null, 5),
    summary_time_utc: "06:00",
  };
}

export function operationsFixture(days: UsageDays, shape: UsageShape): Operations {
  const c = context(days, shape);
  const n = days;
  // The unknown-term and waitlist snapshots begin 12 days ago; before that the days were not collected.
  const snapshot = (v: number[]): Value[] => v.map((x, i) => choose(i < n - 12, null, x));
  return {
    days,
    generated_at: `${isoDay(0)}T14:05:00Z`,
    sources_last_run: sourcesLastRun(c.alerts),
    requests: requestsOf(c),
    spend: spendOf(shape),
    today: todayOf(c),
    jobs_open: c.S(wave(n, 3, 1800, 40), 0.04, { level: true }),
    jobs_closed: c.S(wave(n, 3, 40, 20), null),
    unknown_term_pct: c.S(snapshot(wave(n, 5, 4, 1)), -0.02, { level: true }),
    ai_runs: c.S(wave(n, 7, 9, 5), 0.18),
    ai_votes: { ai: c.S(wave(n, 1, 3, 2), null), algo: c.S(wave(n, 2, 2, 1), null), same: c.S(wave(n, 3, 1, 1), null) },
    reviews: c.S(wave(n, 2, 2, 1), 0.1),
    job_reports: c.S(wave(n, 4, 1, 1), -0.2),
    users: { active: choose(c.empty, 0, 72), cap: choose(c.small, null, 100), waitlist: choose(c.empty, 0, 19) },
    signup_burst_threshold: choose(c.alerts, 10, 20),
    server_error_rate_threshold: 2,
    reviews_average: choose(c.empty, null, 4.3),
    job_reports_open: choose(c.empty, 0, 4),
    waitlist: c.S(snapshot(wave(n, 4, 15, 4)), 0.1, { level: true }),
  };
}

const PAGE_GROUPS = ["landing", "country", "sources", "coverage", "faq", "legal", "quality", "other"];
const PAGE_SHARES = [0.5, 0.17, 0.05, 0.04, 0.03, 0.02, 0.01, 0.01];
const PAGE_CHANGES = [0.12, 0.2, -0.1, null, 0.3, -0.05, 0.4, null];
const COUNTRIES = ["BR", "MX", "AR", "CO", "CL", "PE", "UY", "EC", "unknown"];
const COUNTRY_SHARES = [0.3, 0.2, 0.1, 0.07, 0.05, 0.04, 0.03, 0.02, 0.01];
const COUNTRY_CHANGES = [-0.1, 0.15, 0.2, -0.05, 0.1, 0.3, null, null, null];
const HOSTS = ["google.com", "linkedin.com", "github.com", "reddit.com", "chatgpt.com", "other"];
const HOST_SHARES = [0.18, 0.1, 0.06, 0.04, 0.03, 0.02];
const HOST_CHANGES = [0.2, -0.1, 0.25, -0.3, 0.5, null];

/** Visit rows: each name's share of the total, and its previous from its change (null: no previous visits). */
function visitRows(total: number, names: string[], shares: number[], changes: (number | null)[]) {
  return names.map((name, i) => {
    const visits = Math.round(total * (shares.at(i) ?? 0));
    const change = changes.at(i) ?? null;
    return { name, visits, previous: change === null ? null : Math.round(visits / (1 + change)) };
  });
}

export function trafficFixture(days: UsageDays, shape: UsageShape): Traffic {
  const c = context(days, shape);
  const visits = c.S(wave(days, 6, 520, 140), 0.21);
  const rows = (names: string[], shares: number[], changes: (number | null)[]) =>
    choose(c.empty, [], visitRows(visits.total ?? 0, names, shares, changes));
  return {
    days,
    generated_at: `${isoDay(0)}T14:05:00Z`,
    visits,
    unique_visitors: c.S(wave(days, 8, 310, 90), 0.17),
    by_page: rows(PAGE_GROUPS, PAGE_SHARES, PAGE_CHANGES).map(({ name, ...rest }) => ({ group: name, ...rest })),
    by_country: rows(COUNTRIES, COUNTRY_SHARES, COUNTRY_CHANGES).map(({ name, ...rest }) => ({
      country: name,
      ...rest,
    })),
    by_referrer: rows(HOSTS, HOST_SHARES, HOST_CHANGES).map(({ name, ...rest }) => ({ host: name, ...rest })),
    api_requests: c.S(wave(days, 1, 900, 200), 0.12),
    mcp_requests: c.S(wave(days, 2, 300, 100), 0.12),
  };
}

/** A people count as a cell: the number, or `{ lt: k }` when every group is under k (`small`) or this one is. */
const cell = (n: number, small: boolean, hidden = false): Cell => choose(small || hidden, { lt: FIXTURE_K }, n);

/** The Monday (UTC) of the week `weeksAgo` weeks back. */
function monday(weeksAgo: number): string {
  const dow = (day(0).getUTCDay() + 6) % 7;
  return isoDay(-dow - 7 * weeksAgo);
}

const SCREENS = [
  "today",
  "job",
  "applications",
  "profile",
  "connect",
  "ai_run",
  "settings",
  "jobs",
  "add_job",
  "onboarding",
];
const TOOLS = [
  "list_new_jobs",
  "search_jobs",
  "get_job",
  "update_job_status",
  "get_apply_kit",
  "set_profile",
  "add_job",
  "report_job",
];
const SOURCES = ["greenhouse", "lever", "ashby", "getonbrd", "himalayas", "remoteok", "jobicy"];

type Step = "signed_up" | "onboarded" | "first_saved" | "first_applied" | "first_mcp";
const STEP_SHARES = new Map<Step, number>([
  ["signed_up", 1],
  ["onboarded", 0.78],
  ["first_saved", 0.54],
  ["first_applied", 0.3],
  ["first_mcp", 0.35],
]);
const STEPS = [...STEP_SHARES.keys()];
/** The weeks whose saved and applied counts are under k (`first_saved` in week 1, `first_applied` in week 2). */
const HIDDEN_WEEK = new Map<Step, number>([
  ["first_saved", 1],
  ["first_applied", 2],
]);

const weekCount = (c: Context): number => choose(c.empty, 0, Math.ceil(c.days / 7) + 1);
const weekSize = (i: number): number => 12 + ((i * 7) % 9);
const stepCount = (step: Step, week: number): number => Math.round(weekSize(week) * (STEP_SHARES.get(step) ?? 0));

function funnelOf(c: Context): Product["funnel"] {
  const weeks = weekCount(c);
  return Array.from({ length: weeks }, (_, i) => {
    const step = (key: Step): Cell => cell(stepCount(key, i), c.small, HIDDEN_WEEK.get(key) === i);
    return {
      week_start: monday(weeks - 1 - i),
      signed_up: step("signed_up"),
      onboarded: step("onboarded"),
      first_saved: step("first_saved"),
      first_applied: step("first_applied"),
      first_mcp: step("first_mcp"),
    };
  });
}

/** The totals count every week, the ones drawn as "fewer than k" too: only the week's own cell is hidden. */
function totalsOf(c: Context): Product["funnel_totals"] {
  const sum = (key: Step): Cell =>
    cell(
      Array.from({ length: weekCount(c) }, (_, i) => stepCount(key, i)).reduce((a, b) => a + b, 0),
      c.small,
    );
  return Object.fromEntries(STEPS.map((key) => [key, sum(key)])) as Product["funnel_totals"];
}

/** Week N of a cohort exists once N full weeks have passed; a hidden cell can sit next to a count above k. */
function retentionOf(c: Context, funnel: Product["funnel"]): Product["retention"] {
  return funnel.map((w, i) => {
    const size = typeof w.signed_up === "number" ? w.signed_up : 0;
    const age = funnel.length - 1 - i;
    const at = (n: number, share: number, hide = false): Cell | null =>
      choose(age < n + 1, null, cell(Math.round(size * share), c.small, hide));
    return {
      week_start: w.week_start,
      size: cell(size, c.small, i === 2 && !c.small),
      w1: at(1, 0.46),
      w2: at(2, 0.38, i === 1),
      w4: at(4, 0.29),
      w8: at(8, 0.21),
    };
  });
}

function channelOf(c: Context, active: number, previous: number): Product["channels"]["web"] {
  return {
    active_users: choose(c.empty, 0, cell(active, c.small)),
    previous_active_users: choose(c.empty, null, cell(previous, c.small)),
    retention_w4: choose(c.empty, null, { size: cell(40, c.small), active: cell(Math.round(active / 3), c.small) }),
  };
}

/** Per-day use of a screen or tool: a plain count per day, its total and its previous total. */
function usedRows(c: Context, names: string[], skipPrevious: string) {
  return choose(c.empty, [] as string[], names).map((name, i) => {
    const points = wave(c.days, i + 1, 30 + i * 9, 20).map((value, j) => ({ date: c.dates.at(j) ?? "", value }));
    const total = points.reduce((a, p) => a + p.value, 0);
    const previous = choose(name === skipPrevious, null, Math.round(total / choose(i % 2 === 1, 1.12, 0.9)));
    return { name, total, previous, points };
  });
}

function dauOf(c: Context, seed: number, base: number): Series {
  const days = c.days;
  const values = wave(days, seed, base, base / 3).map((v, i) => choose(i < days - 25, null, v));
  const hidden = choose(
    c.small,
    values.map((_, i) => i),
    [days - 3],
  );
  return c.S(hide(values, hidden), null);
}

export function productFixture(days: UsageDays, shape: UsageShape): Product {
  const c = context(days, shape);
  const funnel = funnelOf(c);
  return {
    days,
    generated_at: `${isoDay(0)}T14:05:00Z`,
    funnel_totals: totalsOf(c),
    channels: { web: channelOf(c, 61, 52), mcp: channelOf(c, 24, 20) },
    funnel,
    retention: retentionOf(c, funnel),
    dau: { total: dauOf(c, 3, 70), web: dauOf(c, 4, 55), mcp: dauOf(c, 5, 25) },
    retention_by_channel: { web: [], mcp: [] },
    screens: usedRows(c, SCREENS, "").map(({ name, total, ...rest }) => ({ screen: name, views: total, ...rest })),
    tools: usedRows(c, TOOLS, "report_job").map(({ name, total, ...rest }) => ({ tool: name, calls: total, ...rest })),
    source_value: SOURCES.map((source, i) => ({
      source,
      open: 120 + i * 45,
      saved: choose(c.empty, 0, cell(30 - i * 3, c.small, source === "jobicy")),
      applied: choose(c.empty, 0, cell(12 - i, c.small, source === "jobicy")),
    })),
  };
}

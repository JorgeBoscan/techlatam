import { isE2eFlag } from "@/lib/api-mock/e2e-flags";
import { ApiError } from "@/lib/api-mock/errors";
import { servicePauseMetrics } from "@/lib/api-mock/index-pause";
import { getMockRole } from "@/lib/api-mock/role";
import type { components, operations } from "@/types/api";

import emptyMetrics from "../../../fixtures/admin-metrics.empty.json";
import loadedMetrics from "../../../fixtures/admin-metrics.json";
import noAwsMetrics from "../../../fixtures/admin-metrics.no-aws.json";
import pausedMetrics from "../../../fixtures/admin-metrics.paused.json";

type AdminMetrics = operations["getAdminMetrics"]["responses"][200]["content"]["application/json"];

/** The loaded fixture's rows with its second and third source switched off (the first with the data's note). */
function disabledSources(): AdminMetrics["sources"] {
  const note = "Paused while the tenants' terms are reviewed.";
  return loadedMetrics.sources.map((row, i) => {
    if (i === 1) return { ...row, enabled: false, status: "failed", note };
    return i === 2 ? { ...row, enabled: false, status: "failed" } : row;
  });
}

function earlierDaySources(): AdminMetrics["sources"] {
  return loadedMetrics.sources.map((row, i) => (i === 0 ? { ...row, last_run_at: "2026-12-05T10:05:00Z" } : row));
}

const VARIANTS = new Map<string, AdminMetrics>([
  ["empty", emptyMetrics as AdminMetrics],
  ["no-aws", noAwsMetrics as AdminMetrics],
  ["paused", pausedMetrics as AdminMetrics],
  // More accounts today than the burst threshold: the overview's sign-up burst warning.
  [
    "burst",
    { ...loadedMetrics, signups_today: loadedMetrics.signup_burst_threshold + 6, signup_burst: true } as AdminMetrics,
  ],
  // Two sources switched off in the data: one with its note, one without, each with an old failed run under it.
  ["disabled", { ...loadedMetrics, sources: disabledSources() } as AdminMetrics],
  // The first source last ran on an earlier day than the metrics were made (28 h before): its "Last run" is the longer
  // date-and-time form on a wide screen, the one that used to wrap on a phone (v1-29, pinned by v1-30).
  ["earlier-day", { ...loadedMetrics, sources: earlierDaySources() } as AdminMetrics],
]);

/** The e2e and design runs pick a variant (or `error`) through this sessionStorage key, written before the first load. */
export const MOCK_ADMIN_VARIANT_KEY = "tl.mockAdminMetrics";

function variantName(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.sessionStorage.getItem(MOCK_ADMIN_VARIANT_KEY);
  } catch {
    return null;
  }
}

/** `GET /v1/admin/metrics`: admins only, as the server answers (a user session gets 403). */
export function handleGetAdminMetrics(): AdminMetrics {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
  const name = variantName();
  if (name === "error") throw new ApiError(500, "internal", "Induced mock failure.");
  return servicePauseMetrics(VARIANTS.get(name ?? "") ?? (loadedMetrics as AdminMetrics));
}

// ---- Users (`/v1/admin/users*`) ----------------------------------------------------------------------------------

type AdminUserRow = components["schemas"]["AdminUserRow"];
type UserTab = NonNullable<NonNullable<operations["adminListUsers"]["parameters"]["query"]>["status"]>;
type ListQuery = NonNullable<operations["adminListUsers"]["parameters"]["query"]>;
type Reason = components["schemas"]["AdminUserReason"];
type AdminUserList = components["schemas"]["AdminUserList"];

/** The row plus what only the server keeps: the status before a ban, whether the account is an admin's, and whether the identity provider can sign it out. */
interface MockUser {
  row: AdminUserRow;
  before?: Exclude<AdminUserRow["status"], "banned">;
  admin?: boolean;
  /** No identity-provider user name recorded yet: a ban answers `signed_out: false`. */
  noSignOut?: boolean;
  /** Created today (UTC), which `created=today` keeps. */
  createdToday?: boolean;
}

/** Small on purpose: three pages of it exercise the cursor, and one row of each status exercises every state. */
const PAGE_SIZE = 8;
const MAX_REASON = 500;
/** The admin the mock session is signed in as (`fixtures/users.ts`), so a self-reset is a self-reset. */
const MOCK_SESSION_ADMIN_ID = "00000000-0000-4000-8000-000000000102";

interface SeedOptions extends Partial<Omit<MockUser, "row">> {
  /** Replaces the numbered id: the mock session's own admin account must be the one row with that id. */
  id?: string;
  /** [saved, applied]; `null` for an account that has not used the website. */
  counts?: [number, number] | null;
}

function seedUser(n: number, email: string, status: AdminUserRow["status"], options: SeedOptions = {}): MockUser {
  const { counts = [12, 3], id, ...extra } = options;
  return {
    row: {
      id: id ?? `00000000-0000-4000-8000-0000000002${String(n).padStart(2, "0")}`,
      email,
      status,
      signed_up_at: `2026-11-${String(30 - n).padStart(2, "0")}T10:00:00.000Z`,
      last_active_at: counts === null ? null : `2026-12-0${String((n % 8) + 1)}T09:30:00.000Z`,
      saved_count: counts?.[0] ?? 0,
      applied_count: counts?.[1] ?? 0,
      ai_grant: false,
    },
    ...extra,
  };
}

/** The account holds an AI grant (the "AI granted" marker). */
function granted(user: MockUser): MockUser {
  return { ...user, row: { ...user.row, ai_grant: true } };
}

/** The account signed up just now, which `created=today` keeps. */
function createdToday(user: MockUser): MockUser {
  return { ...user, createdToday: true, row: { ...user.row, signed_up_at: new Date().toISOString() } };
}

function seedUsers(): MockUser[] {
  return [
    seedUser(1, "valentina.rojas@example.test", "active"),
    seedUser(2, "diego.martinez@example.test", "waitlist", { counts: null }),
    seedUser(3, "mateo.silva@example.test", "banned", { before: "active" }),
    seedUser(4, "admin.sample@example.test", "active", { admin: true, id: MOCK_SESSION_ADMIN_ID }),
    seedUser(5, "camila.ortiz@example.test", "active", { noSignOut: true }),
    granted(seedUser(6, "andres.perez@example.test", "paused", { counts: [4, 1] })),
    seedUser(7, "ana.sample@example.test", "active"),
    seedUser(8, "lucia.fernandez@example.test", "waitlist", { counts: null }),
    seedUser(9, "andrea.gomez@example.test", "active", { counts: [30, 9] }),
    seedUser(10, "sofia.herrera@example.test", "paused", { counts: [0, 0] }),
    createdToday(seedUser(11, "tomas.castro@example.test", "active")),
    createdToday(seedUser(12, "julia.barros@example.test", "waitlist", { counts: null })),
  ];
}

let users = seedUsers();

/** Back to the seed. `resetMockState` calls it, so a test or an e2e page load starts from the same twelve accounts. */
export function resetMockAdminUsers(): void {
  users = seedUsers();
}

export function requireAdmin(): void {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
}

function countsOf(): AdminUserList["counts"] {
  const count = (status: AdminUserRow["status"]): number => users.filter((u) => u.row.status === status).length;
  return {
    all: users.length,
    active: count("active"),
    waitlist: count("waitlist"),
    paused: count("paused"),
    banned: count("banned"),
  };
}

function inTab(user: MockUser, tab: UserTab | undefined): boolean {
  return tab === undefined || tab === "all" || user.row.status === tab;
}

/** `GET /v1/admin/users`: one page of a tab, the email-prefix filter applied, counts over every account. */
export function handleListAdminUsers(query: ListQuery | undefined): AdminUserList {
  requireAdmin();
  const prefix = (query?.q ?? "").trim().toLowerCase();
  const matches = users.filter(
    (u) =>
      inTab(u, query?.status) &&
      u.row.email.toLowerCase().startsWith(prefix) &&
      (query?.created !== "today" || u.createdToday === true),
  );
  const start = query?.cursor ? Number.parseInt(query.cursor, 10) : 0;
  const offset = Number.isFinite(start) ? start : 0;
  const next = offset + PAGE_SIZE;
  return {
    items: matches.slice(offset, next).map((u) => u.row),
    next_cursor: next < matches.length ? String(next) : null,
    counts: countsOf(),
  };
}

/** `GET /v1/admin/users/suggest`: ids and emails only; under two characters is a 400, as on the server. */
export function handleSuggestAdminUsers(
  query: { q?: string } | undefined,
): operations["adminSuggestUserEmails"]["responses"][200]["content"]["application/json"] {
  requireAdmin();
  const prefix = (query?.q ?? "").trim().toLowerCase();
  if (prefix.length < 2) throw new ApiError(400, "bad_request", "Type at least 2 characters.");
  const items = users
    .filter((u) => u.row.email.toLowerCase().startsWith(prefix))
    .slice(0, 10)
    .map((u) => ({ id: u.row.id, email: u.row.email }));
  return { items };
}

export function validReason(body: Reason | undefined): void {
  const reason = body?.reason.trim() ?? "";
  if (reason.length < 1 || reason.length > MAX_REASON) {
    throw new ApiError(400, "bad_request", "A reason of 1 to 500 characters is required.");
  }
}

export function findUser(id: string): MockUser {
  const user = users.find((u) => u.row.id === id);
  if (!user) throw new ApiError(404, "not_found", "User not found.");
  return user;
}

/** `POST /v1/admin/users/{id}/ban`: never an admin, never a banned account twice; the previous status is kept. */
export function handleBanAdminUser(
  id: string,
  body: Reason | undefined,
): operations["adminBanUser"]["responses"][200]["content"]["application/json"] {
  requireAdmin();
  validReason(body);
  const user = findUser(id);
  if (user.admin) throw new ApiError(403, "cannot_ban_admin", "An admin account cannot be banned.");
  if (user.row.status === "banned") throw new ApiError(409, "conflict", "This account is already banned.");
  user.before = user.row.status;
  user.row = { ...user.row, status: "banned" };
  return { user: user.row, tokens_revoked: 2, signed_out: user.noSignOut !== true };
}

/** `POST /v1/admin/users/{id}/unban`: back to the status the account had before the ban. */
export function handleUnbanAdminUser(
  id: string,
  body: Reason | undefined,
): operations["adminUnbanUser"]["responses"][200]["content"]["application/json"] {
  requireAdmin();
  validReason(body);
  const user = findUser(id);
  if (user.row.status !== "banned") throw new ApiError(409, "conflict", "This account is not banned.");
  user.row = { ...user.row, status: user.before ?? "active" };
  delete user.before;
  return { user: user.row };
}

/** `POST /v1/admin/users/{id}/reset`: any account, the caller's included; the mock holds no data to delete. */
export function handleResetAdminUser(
  id: string,
): operations["adminResetUser"]["responses"][200]["content"]["application/json"] {
  requireAdmin();
  return { user: findUser(id).row };
}

const MAX_NOTE = 200;

/** `POST /v1/admin/users/{id}/let-in`: only a waitlisted account becomes active; the note is optional. */
export function handleLetInAdminUser(
  id: string,
  body: unknown,
): operations["adminLetInUser"]["responses"][200]["content"]["application/json"] {
  requireAdmin();
  const note = (body as components["schemas"]["AdminAIGrantRequest"] | undefined)?.note ?? "";
  if (note.trim().length > MAX_NOTE) throw new ApiError(400, "bad_request", "A note is at most 200 characters.");
  const user = findUser(id);
  if (user.row.status !== "waitlist") throw new ApiError(409, "conflict", "This account is not on the waitlist.");
  user.row = { ...user.row, status: "active" };
  return { user: user.row };
}

/** `PUT` and `DELETE /v1/admin/users/{id}/ai-grant`: a no-op when there is nothing to change; the note is optional. */
export function handleChangeAdminAIGrant(id: string, body: unknown, granted: boolean): undefined {
  requireAdmin();
  const note = (body as components["schemas"]["AdminAIGrantRequest"] | undefined)?.note ?? "";
  if (note.trim().length > MAX_NOTE) {
    throw new ApiError(400, "bad_request", "A note is at most 200 characters.");
  }
  const user = findUser(id);
  user.row = { ...user.row, ai_grant: granted };
  return undefined;
}

// ---- Sources (`/v1/admin/sources*`) ------------------------------------------------------------------------------

type AdminSources = components["schemas"]["AdminSources"];
type AdminSourceStatus = components["schemas"]["AdminSourceStatus"];
type AdminSourceRun = components["schemas"]["AdminSourceRun"];
type AdminSourceFailures = components["schemas"]["AdminSourceFailures"];

const COOLDOWN_HOURS = 6;
const HOUR_MS = 3_600_000;
/** `localStorage.tl.e2eRerunFail = "1"` makes the next re-run fail with a 503 (the design run's error state). */
export const MOCK_RERUN_FAIL_KEY = "tl.e2eRerunFail";
/**
 * The e2e and design runs pick a state of the list through this sessionStorage key, written before the first load:
 * `starting`, `running` and `dropped` put Ashby's re-run in that state, `disabled` switches two sources off (one with a
 * note), `failures` makes Greenhouse, Ashby and Lever Partial (Lever lost jobs and no target failed).
 */
export const MOCK_ADMIN_SOURCES_KEY = "tl.mockAdminSources";
/** A re-run made in the mock is Starting for this long, Running for the next, then finished. */
export const MOCK_RERUN_STARTING_MS = 2500;
export const MOCK_RERUN_RUNNING_MS = 3500;
const MOCK_MAX_FAILURES = 50;

function sourceRun(source: string, jobs: number, status: string, at: string): AdminSourceRun {
  return { source, enabled: true, jobs, status, last_run_at: at, finished_at: at, last_skipped_at: null };
}

/** In the settings' (key) order: cooling down for 4 more hours, failed, ok, and one that never ran. */
function seedSources(): AdminSourceStatus[] {
  const idle = { enabled: true, next_rerun_at: null };
  return [
    {
      source: "ashby",
      enabled: true,
      next_rerun_at: new Date(Date.now() + 4 * HOUR_MS).toISOString(),
      run: sourceRun("ashby", 2890, "ok", "2026-12-06T13:15:00Z"),
    },
    { source: "getonbrd", ...idle, run: sourceRun("getonbrd", 2100, "failed", "2026-12-06T13:02:00Z") },
    { source: "greenhouse", ...idle, run: sourceRun("greenhouse", 9120, "ok", "2026-12-06T13:10:00Z") },
    { source: "lever", ...idle, run: null },
  ];
}

let sources = seedSources();
/** The Companies mock reads and switches the sources of this list (its job boards card is the same list). */
export const mockSourceRows = (): AdminSourceStatus[] => sources;
export const setMockSourceRows = (next: AdminSourceStatus[]): void => {
  sources = next;
};
/** When each source was re-run in this page's mock (ms): its state moves on with the clock, as the server's does. */
const rerunAt = new Map<string, number>();

/** Back to the seed, as `resetMockAdminUsers` is for the users. */
export function resetMockAdminSources(): void {
  sources = seedSources();
  rerunAt.clear();
}

function sourcesScenario(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.sessionStorage.getItem(MOCK_ADMIN_SOURCES_KEY);
  } catch {
    return null;
  }
}

function withRun(row: AdminSourceStatus, patch: Partial<AdminSourceRun>): AdminSourceStatus {
  return row.run ? { ...row, run: { ...row.run, ...patch } } : row;
}

/** The list a scenario shows: the seed with one or two rows changed. */
function scenarioRows(rows: AdminSourceStatus[], scenario: string | null): AdminSourceStatus[] {
  const ago = (ms: number): string => new Date(Date.now() - ms).toISOString();
  return rows.map((row) => {
    switch (`${scenario ?? ""}:${row.source}`) {
      case "starting:ashby":
        return { ...row, rerun: { requested_at: ago(60_000), state: "starting" } };
      case "running:ashby":
        return {
          ...withRun(row, { finished_at: null, last_run_at: ago(45_000) }),
          rerun: { requested_at: ago(90_000), state: "running" },
        };
      case "dropped:ashby":
        return { ...row, rerun: { requested_at: ago(2 * HOUR_MS), state: "dropped" } };
      case "disabled:lever":
        return { ...row, enabled: false, note: "Paused while the tenants' terms are reviewed." };
      case "disabled:getonbrd":
        return { ...row, enabled: false };
      case "failures:greenhouse":
      case "failures:ashby":
        return withRun(row, { status: "partial" });
      case "failures:lever":
        return {
          ...row,
          run: { source: row.source, enabled: true, status: "partial", jobs: 120, last_run_at: ago(HOUR_MS) },
        };
      default:
        return row;
    }
  });
}

/** What the clock did to a re-run made in this page: Starting, then Running, then a finished run (it stays in the list). */
function settleReruns(): void {
  for (const [source, at] of rerunAt) {
    if (Date.now() - at < MOCK_RERUN_STARTING_MS + MOCK_RERUN_RUNNING_MS) continue;
    const done = new Date().toISOString();
    sources = sources.map((s) =>
      s.source === source ? withRun(s, { status: "ok", last_run_at: done, finished_at: done }) : s,
    );
    rerunAt.delete(source);
  }
}

function inFlight(row: AdminSourceStatus): AdminSourceStatus {
  const at = rerunAt.get(row.source);
  if (at === undefined) return row;
  const requested_at = new Date(at).toISOString();
  if (Date.now() - at < MOCK_RERUN_STARTING_MS) return { ...row, rerun: { requested_at, state: "starting" } };
  const started = new Date(at + MOCK_RERUN_STARTING_MS).toISOString();
  return {
    ...withRun(row, { last_run_at: started, finished_at: null }),
    rerun: { requested_at, state: "running" },
  };
}

/** `GET /v1/admin/sources`: every configured source, with the last run and when a re-run is next allowed. */
export function handleListAdminSources(): AdminSources {
  requireAdmin();
  settleReruns();
  const rows = scenarioRows(sources, sourcesScenario()).map(inFlight);
  return { generated_at: new Date().toISOString(), cooldown_hours: COOLDOWN_HOURS, sources: rows };
}

function failureEntries(count: number): AdminSourceFailures["failures"] {
  return Array.from({ length: count }, (_, i) =>
    i % 3 === 1
      ? {
          target: `acme-slow-${String(i + 1)}`,
          kind: "timeout" as const,
          at: new Date(Date.now() - 600_000).toISOString(),
        }
      : {
          target: i === 0 ? "initech-consulting" : `acme-board-${String(i + 1)}`,
          kind: "http_status" as const,
          status: i % 3 === 0 ? 404 : 503,
          at: new Date(Date.now() - 600_000).toISOString(),
        },
  );
}

const NO_LOSS = { not_started: 0, unsaved: 0, crashed: 0 };

/** `GET /v1/admin/sources/{source}/failures`: Get on Board has 60 (50 listed), Greenhouse 2, Ashby's run is from before the list existed. */
export function handleGetAdminSourceFailures(source: unknown): AdminSourceFailures {
  requireAdmin();
  if (typeof source !== "string" || !sources.some((s) => s.source === source))
    throw new ApiError(404, "not_found", "There is no such source.");
  const started = new Date(Date.now() - 3_600_000).toISOString();
  switch (source) {
    case "getonbrd":
      return {
        source,
        run_started_at: started,
        recorded: true,
        failures: failureEntries(MOCK_MAX_FAILURES),
        more: 10,
        ...NO_LOSS,
      };
    case "greenhouse":
      return { source, run_started_at: started, recorded: true, failures: failureEntries(2), more: 0, ...NO_LOSS };
    case "lever": // Partial with no failed target: it lost jobs and never started tasks
      return {
        source,
        run_started_at: started,
        recorded: true,
        failures: [],
        more: 0,
        not_started: 3,
        unsaved: 7,
        crashed: 0,
      };
    default:
      return { source, run_started_at: started, recorded: false, failures: [], more: 0, ...NO_LOSS };
  }
}

function conflict(reason: "cooldown" | "running" | "disabled", next: string | null | undefined): ApiError {
  return new ApiError(409, "conflict", "The re-run was refused.", {
    error: "conflict",
    reason,
    next_rerun_at: next ?? null,
  });
}

/** `POST /v1/admin/sources/{source}/rerun`: 202 and a new wait, or the 409 reason; the e2e flag forces a 503. */
export function handleRerunAdminSource(
  source: string | undefined,
): operations["rerunAdminSource"]["responses"][202]["content"]["application/json"] {
  requireAdmin();
  if (!source) throw new ApiError(400, "bad_request", "Missing path parameter 'source'.");
  const row = sources.find((s) => s.source === source);
  if (!row) throw new ApiError(404, "not_found", "There is no such source.");
  if (isE2eFlag(MOCK_RERUN_FAIL_KEY)) throw new ApiError(503, "unavailable", "The re-run could not start.");
  if (!row.enabled) throw conflict("disabled", null);
  if (row.run?.finished_at === null) throw conflict("running", null);
  if (row.next_rerun_at && new Date(row.next_rerun_at).getTime() > Date.now()) {
    throw conflict("cooldown", row.next_rerun_at);
  }
  const next = new Date(Date.now() + COOLDOWN_HOURS * HOUR_MS).toISOString();
  sources = sources.map((s) => (s.source === source ? { ...s, next_rerun_at: next } : s));
  rerunAt.set(source, Date.now());
  return { source, next_rerun_at: next };
}

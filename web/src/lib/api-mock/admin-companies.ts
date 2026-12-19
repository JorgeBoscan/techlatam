import { mockSourceRows, setMockSourceRows } from "@/lib/api-mock/admin";
import { e2eValue } from "@/lib/api-mock/e2e-flags";
import { ApiError } from "@/lib/api-mock/errors";
import { getMockRole } from "@/lib/api-mock/role";
import type { components, operations } from "@/types/api";

type AdminCompanies = components["schemas"]["AdminCompanies"];
type AdminCompany = components["schemas"]["AdminCompany"];
type AdminCompanyAdd = components["schemas"]["AdminCompanyAdd"];
type AdminSourceStatus = components["schemas"]["AdminSourceStatus"];

const HOUR_MS = 3_600_000;
const COOLDOWN_HOURS = 6;
/** A Check made in the mock is Starting for this long, then the company has answered. */
export const MOCK_CHECK_STARTING_MS = 2500;

/**
 * The e2e and design runs pick a state of the list through this sessionStorage key, written before the first load:
 * `empty`, `error` (the list answers 500), `checking` and `dropped` (Initech's Check), `cooldown` (Globex was just
 * checked) and `noDiscovered` (what the service shows today: no discovered rows).
 */
export const MOCK_ADMIN_COMPANIES_KEY = "tl.mockAdminCompanies";
/**
 * `localStorage.tl.e2eCompaniesFail` (e2e build only) makes the next write fail: `paused` (503 on every write),
 * `host_site` and `multi_match` (422 on Activate and Disable), `add_host_site` (422 on Add) and `source_host_site`
 * (422 on a source switch).
 */
export const MOCK_COMPANIES_FAIL_KEY = "tl.e2eCompaniesFail";

/** The ATS the Add dialog offers: the adapters' hosts are fixed, so the board id is only a path segment. */
const ADDABLE = new Map([
  ["greenhouse", /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/],
  ["lever", /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/],
  ["ashby", /^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$/],
  ["gem", /^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$/],
]);
const HOST_SITES = new Set(["teamtailor", "workday"]);
const HOST_SITE_MESSAGE = "This site's company ids are hosts.";
const STATUS_ORDER = ["failing", "active", "discovered", "disabled"];

/** The row plus what only the server keeps: when a Check was accepted and when the company last answered. */
interface MockRow {
  readonly row: AdminCompany;
  readonly checkAt?: number;
}

const ago = (ms: number): string => new Date(Date.now() - ms).toISOString();

function company(name: string, source: string, board: string, rest: Partial<AdminCompany> = {}): MockRow {
  return {
    row: { name, source, board, origin: "curated", status: "active", pending: false, ...rest },
  };
}

function answered(latam: number, total: number, hoursAgo: number): Partial<AdminCompany> {
  return { last_ok_at: ago(hoursAgo * HOUR_MS), jobs_latam: latam, jobs_total: total };
}

function seedRows(): MockRow[] {
  const failing = { status: "failing" } as const;
  return [
    company("Globex Corporation", "lever", "globex", { ...failing, ...answered(4, 12, 72) }),
    company("Initech", "lever", "initech", { ...failing, origin: "added", pending: true }),
    company("Acme Labs", "greenhouse", "acme-labs", answered(61, 148, 2)),
    company("Twin Entry Inc", "lever", "examplelabs", answered(11, 40, 2)),
    company("Hooli", "greenhouse", "hooli", answered(880, 2310, 2)),
    company("Umbrella Corp", "ashby", "umbrella", { origin: "added", pending: true, ...answered(20, 64, 1) }),
    company("Stark Industries", "workday", "stark.wd5.example.test/Stark", answered(120, 410, 3)),
    company("Wayne Enterprises", "teamtailor", "wayne.example.test", answered(9, 22, 3)),
    company("Soylent Corp", "ashby", "soylent-corp", { origin: "discovered", status: "discovered" }),
    company("Vandelay Industries", "gem", "vandelay", { origin: "discovered", status: "discovered" }),
    company("Pied Piper", "ashby", "pied-piper", { status: "disabled", ...answered(3, 9, 200) }),
    company("Cyberdyne", "greenhouse", "cyberdyne", { status: "disabled", pending: true, ...answered(1, 5, 90) }),
  ];
}

let rows = seedRows();
/** Sources an admin switched in this page's mock: pending changes too. */
const pendingSources = new Set<string>();

/** Back to the seed, as `resetMockAdminSources` is for the sources. */
export function resetMockAdminCompanies(): void {
  rows = seedRows();
  pendingSources.clear();
}

function scenario(): string | null {
  if (typeof window === "undefined") return null;
  try {
    return window.sessionStorage.getItem(MOCK_ADMIN_COMPANIES_KEY);
  } catch {
    return null;
  }
}

function requireAdmin(): void {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
}

/** The sample company the data repo holds twice: Activate and Disable on it answer 422 `multi_match` (v1-41). */
const MULTI_MATCH = { source: "lever", board: "examplelabs" };

function multiMatch(): ApiError {
  return new ApiError(422, "http_422", "this company matches several entries; disable it in the data repo", {
    error: "multi_match",
  });
}

/** The e2e write failures (`MOCK_COMPANIES_FAIL_KEY`). */
function induced(kind: "write" | "add" | "company" | "source"): void {
  const flag = e2eValue(MOCK_COMPANIES_FAIL_KEY);
  if (flag === "paused") throw new ApiError(503, "unavailable", "The service is paused.");
  if (flag === "add_host_site" && kind === "add") throw new ApiError(422, "host_site", HOST_SITE_MESSAGE);
  if (flag === "host_site" && kind === "company") {
    throw new ApiError(422, "host_site", HOST_SITE_MESSAGE);
  }
  if (flag === "multi_match" && kind === "company") throw multiMatch();
  if (flag === "source_host_site" && kind === "source") {
    throw new ApiError(422, "host_site", HOST_SITE_MESSAGE);
  }
}

function sourceIsOn(source: string): boolean {
  return mockSourceRows().find((s) => s.source === source)?.enabled ?? true;
}

/** What the clock did to a Check made in this page: Starting, then the company answered. */
function settled(entry: MockRow): MockRow {
  if (entry.checkAt === undefined || Date.now() - entry.checkAt < MOCK_CHECK_STARTING_MS) return entry;
  return { row: { ...entry.row, status: "active", ...answered(7, 31, 0) } };
}

function inFlight(entry: MockRow): AdminCompany {
  if (entry.checkAt === undefined) return entry.row;
  const requested_at = new Date(entry.checkAt).toISOString();
  return { ...entry.row, check: { requested_at, state: "starting" } };
}

/** The list a scenario shows: the seed with a row or two changed. */
function scenarioRow(row: AdminCompany, name: string | null): AdminCompany {
  const key = `${name ?? ""}:${row.name}`;
  if (key === "checking:Initech") return { ...row, check: { requested_at: ago(60_000), state: "starting" } };
  if (key === "dropped:Initech") return { ...row, check: { requested_at: ago(2 * HOUR_MS), state: "dropped" } };
  if (key === "cooldown:Globex Corporation") {
    return { ...row, next_check_at: new Date(Date.now() + 5 * HOUR_MS).toISOString() };
  }
  if (name === "noDiscovered" && row.status === "discovered") return { ...row, status: "disabled" };
  return row;
}

function withSourceState(row: AdminCompany): AdminCompany {
  return sourceIsOn(row.source) || row.status === "discovered" ? row : { ...row, status: "disabled" };
}

function sorted(list: AdminCompany[]): AdminCompany[] {
  const rank = (c: AdminCompany): number => STATUS_ORDER.indexOf(c.status);
  return [...list].sort((a, b) => rank(a) - rank(b) || a.name.localeCompare(b.name));
}

function tilesOf(list: AdminCompany[]): AdminCompanies["tiles"] {
  const active = list.filter((c) => c.status === "active");
  return {
    active: active.length,
    ats_count: new Set(active.map((c) => c.source)).size,
    discovered: list.filter((c) => c.status === "discovered").length,
    failing: list.filter((c) => c.status === "failing").length,
  };
}

/** `GET /v1/admin/companies`: every ATS company, sorted as the server sorts them, with the tiles and the pending count. */
export function handleListAdminCompanies(): AdminCompanies {
  requireAdmin();
  const name = scenario();
  if (name === "error") throw new ApiError(500, "internal", "Induced mock failure.");
  rows = rows.map(settled);
  const list = name === "empty" ? [] : sorted(rows.map((entry) => withSourceState(scenarioRow(inFlight(entry), name))));
  const pending = list.filter((c) => c.pending).length + pendingSources.size;
  return {
    generated_at: new Date().toISOString(),
    cooldown_hours: COOLDOWN_HOURS,
    tiles: tilesOf(list),
    pending_count: name === "empty" ? 0 : pending,
    companies: list,
  };
}

function invalid(...fields: string[]): ApiError {
  return new ApiError(400, "invalid", "A field is not valid.", {
    error: { code: "invalid", message: "A field is not valid.", fields },
  });
}

/** The fields a company the Add dialog sends fails on, as the server names them (JSON pointers). */
function badFields(name: string, source: string, board: string): string[] {
  const addable = ADDABLE.get(source);
  return [
    ...(name.length < 1 || name.length > 200 ? ["/name"] : []),
    ...(!addable && !HOST_SITES.has(source) ? ["/source"] : []),
    ...(addable && !addable.test(board) ? ["/board"] : []),
  ];
}

/** `POST /v1/admin/companies`: 201 with the new row; 400 `invalid` names the fields, 409 `exists`, 422 `host_site`. */
export function handleAddAdminCompany(body: AdminCompanyAdd | undefined): AdminCompany {
  requireAdmin();
  induced("write");
  induced("add");
  const [name, source, board] = [body?.name.trim() ?? "", body?.source ?? "", body?.board ?? ""];
  const bad = badFields(name, source, board);
  if (bad.length > 0) throw invalid(...bad);
  if (HOST_SITES.has(source)) throw new ApiError(422, "host_site", HOST_SITE_MESSAGE);
  if (rows.some((e) => e.row.source === source && e.row.board.toLowerCase() === board.toLowerCase())) {
    throw new ApiError(409, "exists", "This company is already in the list.");
  }
  const added = company(name, source, board, { origin: "added", pending: true });
  rows = [...rows, added];
  return added.row;
}

function find(source: string | undefined, board: string | undefined): MockRow {
  const entry = rows.find((e) => e.row.source === source && e.row.board === board);
  if (!entry) throw new ApiError(404, "not_found", "There is no such company.");
  return entry;
}

function replace(entry: MockRow, patch: Partial<AdminCompany>): AdminCompany {
  const next: MockRow = { ...entry, row: { ...entry.row, ...patch } };
  rows = rows.map((e) => (e === entry ? next : e));
  return next.row;
}

/** `POST …/{source}/{board}/activate` (`active` is true) or `…/disable`: 200 with the row; host sites cannot be activated. */
export function handleSetAdminCompanyActive(
  source: string | undefined,
  board: string | undefined,
  active: boolean,
): AdminCompany {
  requireAdmin();
  induced("write");
  induced("company");
  const entry = find(source, board);
  if (entry.row.source === MULTI_MATCH.source && entry.row.board === MULTI_MATCH.board) throw multiMatch();
  if (active && HOST_SITES.has(entry.row.source)) {
    throw new ApiError(422, "host_site", HOST_SITE_MESSAGE);
  }
  return replace(entry, { status: active ? "active" : "disabled", pending: true });
}

/** `POST …/check`: 202 and a new wait, or the 409 reason. */
export function handleCheckAdminCompany(
  source: string | undefined,
  board: string | undefined,
): operations["checkAdminCompany"]["responses"][202]["content"]["application/json"] {
  requireAdmin();
  induced("write");
  const entry = find(source, board);
  const conflict = (reason: string, next?: string): ApiError =>
    new ApiError(409, "http_409", "The check was refused.", { error: "conflict", reason, next_check_at: next ?? null });
  const shown = scenarioRow(inFlight(entry), scenario());
  if (entry.row.status === "disabled" || !sourceIsOn(entry.row.source)) throw conflict("disabled");
  if (shown.check?.state === "starting" || shown.check?.state === "running") throw conflict("running");
  if (shown.next_check_at && new Date(shown.next_check_at).getTime() > Date.now()) {
    throw conflict("cooldown", shown.next_check_at);
  }
  const next = new Date(Date.now() + COOLDOWN_HOURS * HOUR_MS).toISOString();
  rows = rows.map((e) => (e === entry ? { ...e, checkAt: Date.now(), row: { ...e.row, next_check_at: next } } : e));
  return { source: entry.row.source, board: entry.row.board, next_check_at: next };
}

/** `GET /v1/admin/companies/export`: the pending changes as YAML (a string; the website saves it as a file). */
export function handleExportAdminCompanies(): Blob {
  requireAdmin();
  const list = (items: string[]): string => (items.length > 0 ? `\n${items.join("\n")}` : " []");
  const companies = rows
    .filter((e) => e.row.pending)
    .map((e) => `  - {source: ${e.row.source}, board: ${e.row.board}, status: ${e.row.status}}`);
  const sources = [...pendingSources].map((source) => `  - {source: ${source}}`);
  const body = `version: 1\ncompanies:${list(companies)}\nsources:${list(sources)}\n`;
  return new Blob([body], { type: "application/yaml" });
}

/** `PUT /v1/admin/sources/{source}/enabled`: the source after the change (the card's switch); a pending change. */
export function handleSetAdminSourceEnabled(
  source: string | undefined,
  body: { enabled?: boolean } | undefined,
): AdminSourceStatus {
  requireAdmin();
  induced("write");
  induced("source");
  if (typeof body?.enabled !== "boolean") throw invalid("/enabled");
  const row = mockSourceRows().find((s) => s.source === source);
  if (!row) throw new ApiError(404, "not_found", "There is no such source.");
  const next: AdminSourceStatus = { ...row, enabled: body.enabled };
  if (body.enabled) delete next.note;
  setMockSourceRows(mockSourceRows().map((s) => (s === row ? next : s)));
  pendingSources.add(row.source);
  return next;
}

type Init = { params?: { path?: Record<string, unknown> }; body?: unknown } | undefined;

/** The route's path parameters, which only ever name `source` and `board` here. */
const segment = (init: Init, key: "source" | "board"): string | undefined =>
  // eslint-disable-next-line security/detect-object-injection -- `key` is one of the two literals above, never request input.
  init?.params?.path?.[key] as string | undefined;

/** The routes this module backs, merged into the stand-in's route table by `index.ts`. */
export const adminCompaniesRoutes: Record<string, (init: Init) => unknown> = {
  "GET /v1/admin/companies": () => handleListAdminCompanies(),
  "POST /v1/admin/companies": (init) => handleAddAdminCompany(init?.body as AdminCompanyAdd | undefined),
  "GET /v1/admin/companies/export": () => handleExportAdminCompanies(),
  "POST /v1/admin/companies/{source}/{board}/activate": (init) =>
    handleSetAdminCompanyActive(segment(init, "source"), segment(init, "board"), true),
  "POST /v1/admin/companies/{source}/{board}/disable": (init) =>
    handleSetAdminCompanyActive(segment(init, "source"), segment(init, "board"), false),
  "POST /v1/admin/companies/{source}/{board}/check": (init) =>
    handleCheckAdminCompany(segment(init, "source"), segment(init, "board")),
  "PUT /v1/admin/sources/{source}/enabled": (init) =>
    handleSetAdminSourceEnabled(segment(init, "source"), init?.body as { enabled?: boolean } | undefined),
};

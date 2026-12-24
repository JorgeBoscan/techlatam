// Type-only: erased at compile time, so importing `Transport`'s shape
// from `api-client.ts` here does not create a runtime module cycle (the
// runtime-level `ApiError` import below is the one that would, which is
// why it lives in its own file instead).
import type { Transport } from "@/lib/api-client";
import { addedRecords, handleAddJob, handleGetAddedJobsUsage } from "@/lib/api-mock/added-jobs";
import {
  handleBanAdminUser,
  handleChangeAdminAIGrant,
  handleGetAdminSourceFailures,
  handleLetInAdminUser,
  handleListAdminSources,
  handleListAdminUsers,
  handleRerunAdminSource,
  handleResetAdminUser,
  handleSuggestAdminUsers,
  handleUnbanAdminUser,
  resetMockAdminSources,
  resetMockAdminUsers,
} from "@/lib/api-mock/admin";
import { adminCompaniesRoutes, resetMockAdminCompanies } from "@/lib/api-mock/admin-companies";
import { adminProfileRoutes } from "@/lib/api-mock/admin-profile";
import { adminUsageRoutes } from "@/lib/api-mock/admin-usage";
import { aiRunRoutes, resetMockAiRun } from "@/lib/api-mock/ai-run";
import { logMockRequest } from "@/lib/api-mock/ai-run-request-log";
import { isE2eFlag, sessionDelayMs } from "@/lib/api-mock/e2e-flags";
import { ApiError } from "@/lib/api-mock/errors";
import { jobRecords, withConverted } from "@/lib/api-mock/fixtures/jobs";
import { isHangingOauthRequest, oauthRedirect, oauthRequest } from "@/lib/api-mock/fixtures/oauth";
import {
  guardPausedAccount,
  handleDeleteMe,
  handleGetMyExport,
  pauseRoutes,
  resetMockPause,
} from "@/lib/api-mock/index-pause";
import { isProfileComplete, savePreferences, saveProfile, simulateSetProfile } from "@/lib/api-mock/profile-rules";
import {
  handleCreateReport,
  handleGetApplyKit,
  handleListAdminReports,
  handleResolveReports,
  isHiddenByReport,
  withReportedAt,
} from "@/lib/api-mock/reports";
import { resetMockReviews, reviewRoutes } from "@/lib/api-mock/reviews";
import { guardAdminCall, mockSecondFactorForMe, secondFactorRoutes } from "@/lib/api-mock/second-factor";
import {
  currentUserState,
  delay,
  getMockLatencyMs,
  getMockRouteFailure,
  persistStatuses,
  persistTokens,
  resetMockState as resetMockStore,
} from "@/lib/api-mock/store";
import type { operations } from "@/types/api";

export {
  clearAllMockRouteFailures,
  clearMockRouteFailure,
  getMockLatencyMs,
  getMockRole,
  type RouteFailure,
  setMockLatencyMs,
  setMockRole,
  setMockRouteFailure,
} from "@/lib/api-mock/store";

// The in-memory stand-in (T027, R3). Every handler below has an explicit
// return type from `operations[...]`, so a shape the contract does not
// declare is a compile error — the generic dispatcher at the bottom is
// the one unavoidable untyped boundary, and it stays untyped only there.

/** The stand-in's world back to its seed: the signed-in user's data and the admin's user list. */
export function resetMockState(): void {
  resetMockStore();
  resetMockAdminUsers();
  resetMockAdminSources();
  resetMockAdminCompanies();
  resetMockAiRun();
  resetMockReviews();
  resetMockPause();
}

const JOBS_PAGE_SIZE = 20;
const MOCK_JOBS_UPDATED_AT = "2026-12-04T09:00:00.000Z";

type ListJobsQuery = NonNullable<operations["listJobs"]["parameters"]["query"]>;
type ListJobsResponse = operations["listJobs"]["responses"][200]["content"]["application/json"];
type JobRecord = (typeof jobRecords)[number];
type AddJobBody = operations["addJob"]["requestBody"]["content"]["application/json"];

/** The fixture jobs and the ones this user added (newest first, as they would rank). */
function allRecords(): JobRecord[] {
  return [...addedRecords(), ...jobRecords];
}

function findRecord(id: string): JobRecord | undefined {
  return allRecords().find((record) => record.job.id === id);
}

function matchesArrayFilter(value: string, filter: string[] | undefined): boolean {
  return !filter || filter.length === 0 || filter.includes(value);
}

function matchesLanguageFilter(record: JobRecord, filter: string[] | undefined): boolean {
  return !filter || filter.length === 0 || record.languages.some((language) => filter.includes(language));
}

function matchesStatusTab(status: "new" | "saved" | "all", jobStatus: string | undefined): boolean {
  if (status === "new") return jobStatus === undefined;
  if (status === "saved") return jobStatus === "saved";
  return true;
}

function matchesSearch(record: JobRecord, search: string | undefined): boolean {
  if (!search) return true;
  return record.job.title.toLowerCase().includes(search) || record.job.company.toLowerCase().includes(search);
}

function matchesFacetFilters(record: JobRecord, query: ListJobsQuery | undefined): boolean {
  return (
    matchesArrayFilter(record.workMode, query?.work_mode) &&
    matchesArrayFilter(record.roleFamily, query?.role_family) &&
    matchesArrayFilter(record.seniority, query?.seniority) &&
    matchesArrayFilter(record.employmentType, query?.employment_type) &&
    matchesLanguageFilter(record, query?.language)
  );
}

/** The API's `hasSalary` (`internal/jobs/jobs.go`): a minimum or a maximum, never a currency alone. */
const publishesSalary = ({ salary: s }: JobRecord["job"]) => Number.isFinite(s?.min) || Number.isFinite(s?.max);

function matchesSalaryAndSearch(record: JobRecord, query: ListJobsQuery | undefined): boolean {
  // No salary: kept under min_salary (the contract), dropped by has_salary.
  if (query?.has_salary && !publishesSalary(record.job)) return false;
  if (record.salary !== undefined && record.salary * 12 < (query?.min_salary ?? 0)) return false;
  return matchesSearch(record, query?.q?.toLowerCase());
}

/** The feed leaves a discarded job out; asking for it by `application_status` (the applications screens) brings it back. */
function matchesApplicationStatus(query: ListJobsQuery | undefined, jobStatus: string | undefined): boolean {
  const wanted = query?.application_status;
  if (wanted && wanted.length > 0) return jobStatus !== undefined && wanted.some((status) => status === jobStatus);
  return jobStatus !== "discarded";
}

/** Everything but the Today tab, so the tab counts come from the same matches. */
function matchesWithoutTab(
  record: JobRecord,
  query: ListJobsQuery | undefined,
  jobStatus: string | undefined,
): boolean {
  return (
    matchesFacetFilters(record, query) &&
    matchesSalaryAndSearch(record, query) &&
    matchesApplicationStatus(query, jobStatus)
  );
}

function sortMatches(matches: JobRecord[], sort: ListJobsQuery["sort"] | undefined): JobRecord[] {
  if (sort === "salary") {
    return [...matches].sort((a, b) => (b.salary ?? 0) - (a.salary ?? 0));
  }
  if (sort === "newest") {
    return [...matches].sort((a, b) => b.job.source.retrieved_at.localeCompare(a.job.source.retrieved_at));
  }
  return matches;
}

function handleListJobs(query: ListJobsQuery | undefined): ListJobsResponse {
  const state = currentUserState();
  // Preferences.include_no_salary off hides the jobs that publish no salary (DECISIONS 2026-12-05).
  const inScope = allRecords()
    .filter((record) => state.preferences.include_no_salary !== false || publishesSalary(record.job))
    .filter((record) => !isHiddenByReport(record.job.id))
    .filter((record) => matchesWithoutTab(record, query, state.statuses.get(record.job.id)));
  const counts = {
    new: inScope.filter((record) => !state.statuses.has(record.job.id)).length,
    saved: inScope.filter((record) => state.statuses.get(record.job.id) === "saved").length,
    all: inScope.length,
  };
  const matches = sortMatches(
    inScope.filter((record) => matchesStatusTab(query?.status ?? "all", state.statuses.get(record.job.id))),
    query?.sort,
  );

  const start = query?.cursor ? Number.parseInt(query.cursor, 10) : 0;
  const offset = Number.isFinite(start) ? start : 0;
  const limit = query?.limit ?? JOBS_PAGE_SIZE;
  const page = matches.slice(offset, offset + limit);
  const nextOffset = offset + limit;
  const nextCursor = nextOffset < matches.length ? String(nextOffset) : null;

  return {
    jobs: page.map((record) => withUserStatus(record.job, state)),
    next_cursor: nextCursor,
    total: matches.length,
    counts,
    updated_at: MOCK_JOBS_UPDATED_AT,
    // The user's own country, as the API returns it (the profile's); absent when the user has none.
    ...(state.preferences.country ? { country: state.preferences.country } : {}),
  };
}

/** The job as this user sees it, like the real API: their `status`, and `discard_reason` only while discarded. */
function withUserStatus(job: JobRecord["job"], state: ReturnType<typeof currentUserState>): JobRecord["job"] {
  const status = state.statuses.get(job.id);
  if (!status) return job;
  const reason = state.discardReasons.get(job.id);
  return { ...job, status, ...(reason && status === "discarded" ? { discard_reason: reason } : {}) };
}

function handleGetJob(id: string): operations["getJob"]["responses"][200]["content"]["application/json"] {
  const record = findRecord(id);
  if (!record) throw new ApiError(404, "not_found", "Job not found.");
  const state = currentUserState();
  const minimum = state.preferences.min_salary ?? state.profile.min_salary;
  return withReportedAt(withConverted(withUserStatus(record.job, state), minimum?.currency));
}

type CreateReportBody = operations["createJobReport"]["requestBody"]["content"]["application/json"];
type ResolveReportBody = operations["adminResolveReports"]["requestBody"]["content"]["application/json"];

function requireJobIdParam(init: DispatchInit | undefined): string {
  const jobId = (init?.params?.path as Record<string, string> | undefined)?.["job_id"];
  if (!jobId) throw new ApiError(400, "bad_request", "Missing path parameter 'job_id'.");
  return jobId;
}

type UpdateStatusBody = operations["updateJobStatus"]["requestBody"]["content"]["application/json"];
type UpdateStatusResponse = operations["updateJobStatus"]["responses"][200]["content"]["application/json"];

function handleUpdateJobStatus(id: string, body: UpdateStatusBody): UpdateStatusResponse {
  if (!findRecord(id)) {
    throw new ApiError(404, "not_found", "Job not found.");
  }
  const state = currentUserState();
  // "new" clears the user's status (the real API deletes the row).
  if (body.status === "new") state.statuses.delete(id);
  else state.statuses.set(id, body.status);
  if (body.status === "discarded" && body.reason) state.discardReasons.set(id, body.reason);
  else state.discardReasons.delete(id);
  // See `store.ts`'s `persistStatuses` comment: every in-app navigation
  // here is a full page load, so this is what makes a status change
  // visible on the next page at all (FR-039).
  persistStatuses(state.statuses);
  return { id, status: body.status, updated_at: new Date().toISOString() };
}

/** The place a waitlisted stand-in account holds (`Session.waitlist_position`). */
export const MOCK_WAITLIST_POSITION = 7;

// `isE2eFlag` (e2e-flags.ts): `localStorage.tl.e2eWaitlisted = "1"` (waitlist.spec.ts), `tl.e2eSuspended = "1"`
// (admin-users.spec.ts) and `tl.e2eSignedOut = "1"` (oauth-consent.spec.ts) make `GET /v1/me` answer as a waitlisted
// account, with 403 `account_suspended`, or with 401: the e2e build's way to reach states a click cannot.

/**
 * "The assistant called `set_profile`" for an e2e (connect path): the account gets a complete profile and preferences
 * with source `mcp`, once per page load of the stand-in's state. Two ways in: `localStorage.tl.e2eSetProfile = "1"`
 * (e2e build only, like the flags above; a Playwright init script sets it, or `page.evaluate` sets it before the next
 * poll of `GET /v1/me`), or a unit test calling `simulateMockSetProfile()`. It replaces what the account held, like
 * a complete `set_profile` document does when nothing is stored.
 */
export function simulateMockSetProfile(): void {
  simulateSetProfile(currentUserState());
}

function applyE2eSetProfile(): void {
  if (!currentUserState().mcpSimulated && isE2eFlag("tl.e2eSetProfile")) simulateMockSetProfile();
}

function sessionResponse(): operations["getMe"]["responses"][200]["content"]["application/json"] {
  if (isE2eFlag("tl.e2eSuspended")) throw new ApiError(403, "account_suspended", "This account is suspended.");
  if (isE2eFlag("tl.e2eSignedOut")) throw new ApiError(401, "unauthorized", "Sign in first.");
  applyE2eSetProfile();
  const state = currentUserState();
  const status = isE2eFlag("tl.e2eWaitlisted") ? "waitlist" : state.session.status;
  // Like the real API: a place only while waitlisted, never for an active account.
  const place = status === "waitlist" ? { waitlist_position: MOCK_WAITLIST_POSITION } : {};
  return {
    ...state.session,
    ...place,
    ...mockSecondFactorForMe(),
    status,
    onboarding: {
      has_profile: state.hasProfile,
      has_preferences: state.hasPreferences,
      profile_source: state.profileSource,
      profile_complete: isProfileComplete(state),
    },
  };
}

type PatchSettingsBody = operations["patchMySettings"]["requestBody"]["content"]["application/json"];

function handlePatchMySettings(
  body: PatchSettingsBody,
): operations["patchMySettings"]["responses"][200]["content"]["application/json"] {
  const state = currentUserState();
  if (body.locale) state.session.locale = body.locale;
  if (body.theme) state.session.theme = body.theme;
  return sessionResponse();
}

function handleListMyTokens(): operations["listMyTokens"]["responses"][200]["content"]["application/json"] {
  return { tokens: currentUserState().tokens };
}

type CreateTokenBody = operations["createMyToken"]["requestBody"]["content"]["application/json"];

function handleCreateMyToken(
  body: CreateTokenBody,
): operations["createMyToken"]["responses"][201]["content"]["application/json"] {
  const state = currentUserState();
  const id = crypto.randomUUID();
  const createdAt = new Date().toISOString();
  const secret = `tl_mock_${crypto.randomUUID().replace(/-/g, "")}`;
  // The list item never carries `token` — only this creation response does
  // (data-model.md, Token creation; T027 edge case).
  state.tokens.push({ id, name: body.name, created_at: createdAt, last_used_at: null });
  state.tokenSecrets.set(id, secret);
  // `persistTokens` never carries `secret` (store.ts's own comment on
  // why) — only the list item just pushed above, which holds no secret.
  persistTokens(state.tokens);
  return { id, name: body.name, created_at: createdAt, token: secret };
}

function handleRevokeMyToken(id: string): undefined {
  const state = currentUserState();
  state.tokens = state.tokens.filter((token) => token.id !== id);
  state.tokenSecrets.delete(id);
  persistTokens(state.tokens);
  return undefined;
}

// Like the real API, a profile or preferences never saved is a `404`, not an empty document.
function handleGetMyProfile(): operations["getMyProfile"]["responses"][200]["content"]["application/json"] {
  applyE2eSetProfile();
  const state = currentUserState();
  if (!state.hasProfile) throw new ApiError(404, "not_found", "No profile saved yet.");
  return state.profile;
}

type PutProfileBody = operations["putMyProfile"]["requestBody"]["content"]["application/json"];

function handlePutMyProfile(
  body: PutProfileBody,
  source?: "form" | "paste",
): operations["putMyProfile"]["responses"][200]["content"]["application/json"] {
  // `tl.e2eRefuseProfile = "1"` (e2e build only, like the flags above): the API's 422 naming a refused field, the
  // Profile page's save-error state (v0-31 screenshots).
  if (isE2eFlag("tl.e2eRefuseProfile")) {
    const message = "The profile was refused.";
    const fields = ["/languages/0/level"];
    throw new ApiError(422, "invalid_profile", message, { error: { code: "invalid_profile", message, fields } });
  }
  return saveProfile(currentUserState(), body, source);
}

function sourceParam(value: unknown): "form" | "paste" | undefined {
  return value === "form" || value === "paste" ? value : undefined;
}

function handleGetMyPreferences(): operations["getMyPreferences"]["responses"][200]["content"]["application/json"] {
  const state = currentUserState();
  if (!state.hasPreferences) throw new ApiError(404, "not_found", "No preferences saved yet.");
  return state.preferences;
}

type AdminReason = operations["adminBanUser"]["requestBody"]["content"]["application/json"];
type PutPreferencesBody = operations["putMyPreferences"]["requestBody"]["content"]["application/json"];

const handlePutMyPreferences = (
  body: PutPreferencesBody,
): operations["putMyPreferences"]["responses"][200]["content"]["application/json"] =>
  savePreferences(currentUserState(), body);

interface DispatchInit {
  params?: { path?: Record<string, unknown>; query?: Record<string, unknown> };
  body?: unknown;
}

function requirePathId(init: DispatchInit | undefined): string {
  const pathParams = init?.params?.path as Record<string, string> | undefined;
  const id = pathParams?.["id"];
  if (!id) throw new ApiError(400, "bad_request", "Missing path parameter 'id'.");
  return id;
}

// One entry per contract route this WP backs. A `Record` lookup (rather
// than a long `switch`) keeps this dispatcher's own complexity flat as
// routes are added — every entry still calls a function typed from
// `operations[...]`, which is what the "deliberately wrong shape fails
// tsc" proof targets, not this table.
const routes: Record<string, (init: DispatchInit | undefined) => unknown> = {
  "GET /v1/me": () => sessionResponse(),
  // `handleDeleteMe`/`handleRevokeMyToken` return `undefined` (204, no
  // content), not `void` — but this rule can't tell the two apart through
  // a `Record` of function values, and flags whichever form (shorthand,
  // braced-return, braced-no-return) it is shown. Disabled narrowly here
  // rather than restructured further.
  // eslint-disable-next-line @typescript-eslint/no-confusing-void-expression -- see comment above.
  "DELETE /v1/me": () => handleDeleteMe(),
  "PATCH /v1/me/settings": (init) => handlePatchMySettings(init?.body as PatchSettingsBody),
  "GET /v1/me/export": () => handleGetMyExport(),
  "GET /v1/me/tokens": () => handleListMyTokens(),
  "POST /v1/me/tokens": (init) => handleCreateMyToken(init?.body as CreateTokenBody),
  // eslint-disable-next-line @typescript-eslint/no-confusing-void-expression -- see comment above "DELETE /v1/me".
  "DELETE /v1/me/tokens/{id}": (init) => handleRevokeMyToken(requirePathId(init)),
  "GET /v1/me/profile": () => handleGetMyProfile(),
  "PUT /v1/me/profile": (init) =>
    handlePutMyProfile(init?.body as PutProfileBody, sourceParam(init?.params?.query?.["source"])),
  "GET /v1/me/preferences": () => handleGetMyPreferences(),
  "PUT /v1/me/preferences": (init) => handlePutMyPreferences(init?.body as PutPreferencesBody),
  "GET /v1/admin/sources": () => handleListAdminSources(),
  "GET /v1/admin/sources/{source}/failures": (init) => handleGetAdminSourceFailures(init?.params?.path?.["source"]),
  "POST /v1/admin/sources/{source}/rerun": (init) =>
    handleRerunAdminSource(init?.params?.path?.["source"] as string | undefined),
  "GET /v1/admin/users": (init) => handleListAdminUsers(init?.params?.query),
  "GET /v1/admin/users/suggest": (init) => handleSuggestAdminUsers(init?.params?.query),
  "POST /v1/admin/users/{id}/ban": (init) => handleBanAdminUser(requirePathId(init), init?.body as AdminReason),
  "POST /v1/admin/users/{id}/unban": (init) => handleUnbanAdminUser(requirePathId(init), init?.body as AdminReason),
  "POST /v1/admin/users/{id}/reset": (init) => handleResetAdminUser(requirePathId(init)),
  "POST /v1/admin/users/{id}/let-in": (init) => handleLetInAdminUser(requirePathId(init), init?.body),

  "PUT /v1/admin/users/{id}/ai-grant": (init) => {
    handleChangeAdminAIGrant(requirePathId(init), init?.body, true);
  },
  "DELETE /v1/admin/users/{id}/ai-grant": (init) => {
    handleChangeAdminAIGrant(requirePathId(init), init?.body, false);
  },
  "GET /v1/oauth/requests/{id}": (init) => oauthRequest(requirePathId(init)),
  "POST /v1/oauth/requests/{id}/approve": (init) => oauthRedirect(requirePathId(init), "approve"),
  "POST /v1/oauth/requests/{id}/deny": (init) => oauthRedirect(requirePathId(init), "deny"),
  "POST /v1/me/added-jobs": (init) => handleAddJob(init?.body as AddJobBody),
  "GET /v1/me/added-jobs/usage": () => handleGetAddedJobsUsage(),
  "GET /v1/jobs": (init) => handleListJobs(init?.params?.query),
  "GET /v1/jobs/{id}": (init) => handleGetJob(requirePathId(init)),
  "PATCH /v1/jobs/{id}/status": (init) => handleUpdateJobStatus(requirePathId(init), init?.body as UpdateStatusBody),
  "GET /v1/jobs/{id}/apply-kit": (init) => handleGetApplyKit(requirePathId(init)),
  "POST /v1/jobs/{id}/reports": (init) => handleCreateReport(requirePathId(init), init?.body as CreateReportBody),
  "GET /v1/admin/reports": (init) => handleListAdminReports(init?.params?.query),
  ...aiRunRoutes,
  ...adminCompaniesRoutes,
  ...adminUsageRoutes,
  ...adminProfileRoutes,
  ...pauseRoutes,
  ...reviewRoutes,
  ...secondFactorRoutes,

  "POST /v1/admin/reports/{job_id}/resolve": (init) => {
    handleResolveReports(requireJobIdParam(init), init?.body as ResolveReportBody);
  },
};

function dispatch(path: string, method: string, init: DispatchInit | undefined): unknown {
  const key = `${method.toUpperCase()} ${path}`;
  // eslint-disable-next-line security/detect-object-injection -- `key` is built from this module's own fixed route table, never from request input.
  const handler = routes[key];
  if (!handler) {
    throw new ApiError(404, "not_found", `No mock handler for ${key}.`);
  }
  guardPausedAccount(method, path);
  guardAdminCall(path);
  return handler(init);
}

type MockOutcome = { ok: true; value: unknown } | { ok: false; error: unknown };

function runMockRoute(path: string, method: string, init: DispatchInit | undefined): MockOutcome {
  try {
    const key = `${method.toUpperCase()} ${path}`;
    const failure = getMockRouteFailure(key);
    if (failure) {
      throw new ApiError(
        failure.status,
        failure.code ?? `mock_${String(failure.status)}`,
        failure.message ?? "Induced mock failure.",
      );
    }
    if (currentUserState().deleted) {
      throw new ApiError(401, "account_deleted", "This account was deleted.");
    }
    return { ok: true, value: dispatch(path, method, init) };
  } catch (error) {
    return { ok: false, error };
  }
}

/**
 * WP23/T086 finding (review cycle 1): a handler's side effect — here,
 * `handleUpdateJobStatus`'s `persistStatuses` write, the one thing that
 * lets a status change survive the full page navigation FR-039's
 * propagation requires — used to run only after `await delay(...)`
 * below resolved. That raced a real browser: a `page.goto()` fired right
 * after the optimistic UI update (immediate) can tear down this page's
 * script execution before a still-pending `setTimeout`-based delay ever
 * fires, discarding the write entirely — reproduced via Playwright
 * against the real static export (not reachable from this module's own
 * vitest suite, which never exercises real navigation timing;
 * `index.test.ts`'s "freshly-loaded module instance" test always awaits
 * the request to completion first). `runMockRoute` now runs synchronously
 * — including its handler's side effects — before the `await` below, so
 * nothing here ever depends on the delay to have already happened by the
 * time a caller observes or acts on it. The delay still gates how long
 * the returned promise takes to settle, unchanged, so it still simulates
 * realistic latency for every pending-state UI this build exercises.
 */
async function mockRequest(path: string, method: string, init: DispatchInit | undefined): Promise<unknown> {
  // The one request that never answers (fixtures/oauth.ts): the consent page's loading state stays on screen.
  if (path === "/v1/oauth/requests/{id}" && isHangingOauthRequest(String(init?.params?.path?.["id"]))) {
    return new Promise<never>(() => undefined);
  }
  logMockRequest(path, method, init);
  const outcome = runMockRoute(path, method, init);
  await delay(getMockLatencyMs() + sessionDelayMs(path, method));
  if (!outcome.ok) throw outcome.error;
  return outcome.value;
}

/**
 * The stand-in's `Transport`. The one cast below (`as never`) is the
 * intentional untyped boundary: it lets a non-generic dispatcher satisfy
 * `Transport`'s generic signature. The contract check that matters — "a
 * handler returning a shape the contract does not declare is a TypeScript
 * error" — lives in each `handle*` function above, not here.
 */
export const mockTransport: Transport = {
  async request(path, method, init) {
    return (await mockRequest(path, method, init)) as never;
  },
};

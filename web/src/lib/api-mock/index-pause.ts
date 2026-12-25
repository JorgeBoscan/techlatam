import { MOCK_ADMIN_VARIANT_KEY } from "@/lib/api-mock/admin";
import { e2eValue, isE2eFlag } from "@/lib/api-mock/e2e-flags";
import { ApiError } from "@/lib/api-mock/errors";
import { getMockRole } from "@/lib/api-mock/role";
import { handleRefreshSettings, isManualPauseCleared, resetMockSettingsRefresh } from "@/lib/api-mock/settings-refresh";
import { currentUserState } from "@/lib/api-mock/store";
import type { components, operations } from "@/types/api";

import pausedMetrics from "../../../fixtures/admin-metrics.paused.json";

type AccountStatus = components["schemas"]["AccountStatus"];
type AdminMetrics = operations["getAdminMetrics"]["responses"][200]["content"]["application/json"];

/**
 * The routes a paused account may call: the same list as the server's `pausedAllowed` in `internal/auth/middleware.go`
 * (F21, maintainer decision (c) of 2026-12-18), written out again here on purpose: `index-pause.test.ts` compares it with
 * an explicit list, so a route added on one side only fails a test. Everything else answers 403 `account_inactive`.
 */
export const PAUSED_ALLOWED: readonly string[] = [
  "GET /v1/me",
  "DELETE /v1/me",
  "GET /v1/me/settings",
  "PATCH /v1/me/settings",
  "GET /v1/me/export",
  "GET /v1/me/consents",
  "GET /v1/ai-run",
  "GET /v1/tailor",
  "POST /v1/ai-run/consent",
  "DELETE /v1/ai-run/consent",
  "POST /v1/tailor/consent",
  "DELETE /v1/tailor/consent",
  "GET /v1/cv-statistics/consent",
  "POST /v1/cv-statistics/consent",
  "DELETE /v1/cv-statistics/consent",
  "POST /v1/me/pause",
  "POST /v1/me/resume",
];

let e2eSeeded = false;
let serviceResumed = false;

/** Back to the seed: a fresh account is active, the e2e flags apply again and no admin has resumed the service. */
export function resetMockPause(): void {
  e2eSeeded = false;
  serviceResumed = false;
  resetMockSettingsRefresh();
}

/**
 * The admin routes the server lets through a service pause: `pauseAllowlist` in `internal/httpapi/killswitch.go`, written
 * out again on purpose (`refresh-config.test.tsx` compares the two), so a route the pause refuses fails the stand-in too.
 */
export const SERVICE_PAUSE_ALLOWED: readonly string[] = [
  "POST /v1/admin/settings/refresh",
  "POST /v1/admin/service/resume",
  "GET /v1/admin/metrics",
  "GET /v1/admin/usage/operations",
  "GET /v1/admin/usage/traffic",
  "GET /v1/admin/usage/product",
  "GET /v1/admin/usage/cv-statistics",
  "GET /v1/admin/sources",
  "GET /v1/admin/companies",
  "GET /v1/admin/companies/export",
  "GET /v1/admin/sources/{source}/failures",
  "GET /v1/admin/users",
  "GET /v1/admin/users/suggest",
  "POST /v1/admin/users/{id}/ban",
  "POST /v1/admin/users/{id}/unban",
  "POST /v1/admin/users/{id}/reset",
  "POST /v1/admin/users/{id}/let-in",
  "POST /v1/admin/users/{id}/profile",
  "POST /v1/admin/second-factor/enrol",
  "POST /v1/admin/second-factor/confirm",
  "POST /v1/admin/second-factor/verify",
];

/** The manual pause is on: the paused overview variant (the e2e and design runs pick it), until a refresh clears it. */
function isManualPauseOn(): boolean {
  if (isManualPauseCleared()) return false;
  try {
    return window.sessionStorage.getItem(MOCK_ADMIN_VARIANT_KEY) === "paused";
  } catch {
    return false;
  }
}

/** While the manual pause is on, an admin route off the allowlist answers 503 `service_paused`. */
function guardServicePause(method: string, path: string): void {
  if (!path.startsWith("/v1/admin/") || !isManualPauseOn()) return;
  if (SERVICE_PAUSE_ALLOWED.includes(`${method.toUpperCase()} ${path}`)) return;
  throw new ApiError(503, "service_paused", "The service is paused.");
}

/** `localStorage.tl.e2eAccountPaused = "1"` (e2e build only): the account starts paused, once per page load. */
function seedE2ePaused(): void {
  if (e2eSeeded) return;
  e2eSeeded = true;
  if (isE2eFlag("tl.e2eAccountPaused")) currentUserState().session.status = "paused";
}

export function isMockAccountPaused(): boolean {
  seedE2ePaused();
  return currentUserState().session.status === "paused";
}

/** Called before every route: a paused account is refused outside `PAUSED_ALLOWED`, as the server's middleware does, and a paused service refuses the admin routes off its allowlist. */
export function guardPausedAccount(method: string, path: string): void {
  guardServicePause(method, path);
  if (!isMockAccountPaused() || PAUSED_ALLOWED.includes(`${method.toUpperCase()} ${path}`)) return;
  throw new ApiError(403, "account_inactive", "This account is paused.");
}

/** `POST /v1/me/pause` and `/resume`: idempotent; the status only moves between active and paused. */
export function changeMockAccountStatus(to: "active" | "paused"): AccountStatus {
  const state = currentUserState();
  isMockAccountPaused(); // seed first, so a flagged account resumes from "paused"
  if (state.session.status === (to === "paused" ? "active" : "paused")) state.session.status = to;
  return { status: state.session.status === "paused" ? "paused" : "active" };
}

/**
 * An open cost-ceiling trip on top of the paused fixture (`pause.manual` off): the overview's "Resume service" state.
 * `localStorage.tl.e2eCeilingTrip = "1"` (e2e build only) starts the stand-in there, `"both"` with the manual flag on as well; resuming ends the trip.
 */
function ceilingTripMetrics(manual: boolean): AdminMetrics {
  return {
    ...(pausedMetrics as AdminMetrics),
    pause: { manual, ceiling: { tripped_at: "2026-12-06T09:30:00Z", spend_usd: 10.4, ceiling_usd: 10 } },
  };
}

/** `tl.e2eCeilingTrip`: "1" is a trip alone, "both" a trip on top of the manual pause (e2e build only). */
const ceilingFlag = (): string | null => e2eValue("tl.e2eCeilingTrip");

function isCeilingTripOpen(): boolean {
  return !serviceResumed && ceilingFlag() !== null;
}

/** The metrics as the pause leaves them: the flagged trip while open; once resumed no trip; once refreshed no manual flag. */
export function servicePauseMetrics(base: AdminMetrics): AdminMetrics {
  const flag = ceilingFlag();
  const metrics = flag === null ? base : ceilingTripMetrics(flag === "both");
  if (!serviceResumed && !isManualPauseCleared()) return metrics;
  const manual = isManualPauseCleared() ? false : metrics.pause.manual;
  const ceiling = serviceResumed ? null : metrics.pause.ceiling;
  return { ...metrics, status: manual || ceiling ? "paused" : "running", pause: { manual, ceiling } };
}

/** `POST /v1/admin/service/resume`: admins only; says whether a trip was open. */
function handleResumeService(): operations["resumeService"]["responses"][200]["content"]["application/json"] {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
  const resumed = isCeilingTripOpen();
  serviceResumed = true;
  return { resumed };
}

export const pauseRoutes: Record<string, () => unknown> = {
  "POST /v1/me/pause": () => changeMockAccountStatus("paused"),
  "POST /v1/me/resume": () => changeMockAccountStatus("active"),
  "POST /v1/admin/service/resume": () => handleResumeService(),
  "POST /v1/admin/settings/refresh": () => handleRefreshSettings(),
};

// The data rights a paused account keeps (`PAUSED_ALLOWED`): deleting the account and the export.

export function handleDeleteMe(): undefined {
  currentUserState().deleted = true;
  return undefined;
}

export function handleGetMyExport(): operations["getMyExport"]["responses"][200]["content"]["application/json"] {
  const state = currentUserState();
  return {
    exported_at: new Date().toISOString(),
    profile: state.profile,
    preferences: state.preferences,
    tokens: state.tokens,
    applications: Array.from(state.statuses.entries()).map(([jobId, status]) => ({ job_id: jobId, status })),
  };
}

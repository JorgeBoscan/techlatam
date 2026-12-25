import { e2eValue } from "@/lib/api-mock/e2e-flags";
import { ApiError } from "@/lib/api-mock/errors";
import { getMockRole } from "@/lib/api-mock/role";
import { expireMockSecondFactor } from "@/lib/api-mock/second-factor";
import type { operations } from "@/types/api";

type Result = operations["refreshSettings"]["responses"][200]["content"]["application/json"];

/**
 * `localStorage.tl.e2eRefresh` (e2e build only, like `tl.e2eRole`) picks what `POST /v1/admin/settings/refresh` answers:
 * `activated` (the default), `unchanged`, `invalid` (a 422 with three problems, one with a long path), `unreachable`
 * (502), `timeout` (504), `cooldown` (429), `factor` (403: this session's second factor lapsed), `notconfigured` (501) or
 * `nobody` (a 500 with no JSON body, as a proxy's page reads) or `pending` (never answers: the pending state stays on
 * screen).
 */
export const MOCK_REFRESH_KEY = "tl.e2eRefresh";

const RESULT: Result = {
  outcome: "activated",
  origin: "github:3f9c2b1d8e4a5c6b7d0e1f2a3b4c5d6e7f8a9b0c",
  files: 14,
  jobs_skipped: 2,
  jobs_unskipped: 0,
  unused_job_ids: [],
};

// The shape the real validator emits: a file in the data repository, a positional path built from schema field names
// (internal/settings/load.go) and a fixed rule. The long file name has no break opportunity, on purpose.
const PROBLEMS = [
  { file: "settings/global.yaml", path: "ai.models[1].price_per_m", rule: "is above ai.price_ceiling_per_m" },
  {
    file: "settings/companies/a-career-site-company-file-with-a-very-long-name-and-no-break-opportunities.yaml",
    path: "entry 12: exclude_title_keywords",
    rule: "cannot be set together with add_exclude_title_keywords",
  },
  { file: "settings/global.yaml", path: "defaults.add_supported_countries", rule: "unknown country code" },
];

/** A refusal as the server sends it: the project's error body, so `ApiError.body` is set like the real client's. */
function refusal(status: number, code: string, message: string, details?: typeof PROBLEMS): ApiError {
  return new ApiError(status, code, message, { error: { code, message, ...(details ? { details } : {}) } });
}

let manualCleared = false;

/** A refresh that activated a new set: the data repository now says `paused: false`, so the manual pause is over. */
export const isManualPauseCleared = (): boolean => manualCleared;

export function resetMockSettingsRefresh(): void {
  manualCleared = false;
}

function activated(): Result {
  manualCleared = true;
  return RESULT;
}

const OUTCOMES: Record<string, () => Result> = {
  activated,
  unchanged: () => ({ ...RESULT, outcome: "unchanged" }),
  invalid: () => {
    throw refusal(422, "settings_invalid", "The settings files are not valid.", PROBLEMS);
  },
  unreachable: () => {
    throw refusal(502, "repo_unreachable", "The data repository could not be read. The active settings are unchanged.");
  },
  timeout: () => {
    throw refusal(504, "refresh_timeout", "The refresh took too long. The active settings are unchanged.");
  },
  cooldown: () => {
    throw refusal(429, "rate_limited", "A settings refresh ran less than a minute ago. Try again in a minute.");
  },
  factor: () => {
    expireMockSecondFactor(); // the gate asks `GET /v1/me` again and finds a session that needs its code
    throw new ApiError(403, "second_factor_required", "Second factor needed.");
  },
  notconfigured: () => {
    throw refusal(501, "not_implemented", "Settings refresh is not configured.");
  },
  nobody: () => {
    throw new ApiError(500, "http_500", "Internal Server Error"); // no body: the client could not read JSON
  },
};

/** `POST /v1/admin/settings/refresh`: admins only; "activated" ends the manual pause, as a repo saying `paused: false` does. */
export function handleRefreshSettings(): Result | Promise<never> {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
  if (e2eValue(MOCK_REFRESH_KEY) === "pending") return new Promise<never>(() => undefined);
  return (OUTCOMES[e2eValue(MOCK_REFRESH_KEY) ?? ""] ?? activated)();
}

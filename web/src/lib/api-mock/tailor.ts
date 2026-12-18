import { isE2eFlag } from "@/lib/api-mock/e2e-flags";
import { ApiError } from "@/lib/api-mock/errors";
import {
  MOCK_ORIGINAL_CONTENT,
  MOCK_TAILOR_ALLOWANCE_LIMIT,
  MOCK_TAILOR_CHANGES,
  MOCK_TAILOR_UNCOVERED,
  MOCK_TAILORED_CONTENT,
} from "@/lib/api-mock/fixtures/tailor";
import type { components } from "@/types/api";

// The stand-in for the CV tailoring routes (v1-37, `/v1/tailor*`). A unit test calls `setMockTailorScenario`; an e2e
// build reads `localStorage.tl.e2eTailor` (only there, like `tl.e2eAiRun`). The routes refuse the way the real ones do,
// in the server's order (pause, budget, consent, allowance, then the CV), so a page is driven by the server's `reason`.
// Every request body the stand-in receives is already recorded in `window.__tlMockRequests` (`ai-run-request-log.ts`).

export type TailorScenario =
  | "ok" // consent given, a CV stored, nothing used
  | "no_consent" // no consent yet
  | "used" // this month's tailorings are all used
  | "budget" // the global AI budget is spent
  | "paused" // the service is paused
  | "running" // another tailoring of the same person is in progress
  | "no_cv" // consent given, but no CV was read yet
  | "error"; // the model call fails

type State = components["schemas"]["TailoringState"];
type Result = components["schemas"]["Tailoring"];
type ConsentRecord = components["schemas"]["ConsentRecord"];

/** When the consented scenarios consented: fixed, so the screenshots do not move. */
export const MOCK_TAILOR_CONSENT_AT = "2026-11-20T15:30:00Z";
export const MOCK_TAILOR_TEXT_VERSION = "tailor-2026-12";
/** The one job id the stand-in does not know: it answers 404 like the server does for a job the person cannot open. */
export const MOCK_TAILOR_UNKNOWN_JOB = "00000000-0000-4000-8000-000000000404";

interface MockTailor {
  scenario: TailorScenario;
  consentAt: string | undefined;
  /** The tailoring consent records, newest first (`GET /v1/me/consents`). */
  consents: ConsentRecord[];
  used: number;
}

let current: MockTailor | undefined;
let forced: TailorScenario | undefined;

function e2eScenario(): TailorScenario | undefined {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return undefined;
  try {
    return (window.localStorage.getItem("tl.e2eTailor") as TailorScenario | null) ?? undefined;
  } catch {
    return undefined;
  }
}

function seed(scenario: TailorScenario): MockTailor {
  const consentAt = scenario === "no_consent" ? undefined : MOCK_TAILOR_CONSENT_AT;
  return {
    scenario,
    consentAt,
    consents: consentAt
      ? [{ purpose: "tailoring", granted: true, text_version: MOCK_TAILOR_TEXT_VERSION, created_at: consentAt }]
      : [],
    used: scenario === "used" ? MOCK_TAILOR_ALLOWANCE_LIMIT : 0,
  };
}

function world(): MockTailor {
  // A fresh account has not consented: the Privacy center keeps showing tailoring as not granted until a test says otherwise.
  current ??= seed(forced ?? e2eScenario() ?? "no_consent");
  return current;
}

/** A unit test's way to pick the world; also clears what a previous test left. */
export function setMockTailorScenario(scenario: TailorScenario): void {
  forced = scenario;
  current = seed(scenario);
}

export function resetMockTailor(): void {
  forced = undefined;
  current = undefined;
}

/** The tailoring consent records, for the consent history the AI run's stand-in builds (`index.ts` merges them). */
export function mockTailorConsentRecords(): readonly ConsentRecord[] {
  return world().consents;
}

function refuse(status: number, code: string, message: string): never {
  throw new ApiError(status, code, message, { error: { code, message } });
}

function resetsAt(): string {
  const now = new Date();
  return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1)).toISOString();
}

function allowance(w: MockTailor): State["allowance"] {
  return { used: w.used, limit: MOCK_TAILOR_ALLOWANCE_LIMIT, resets_at: resetsAt() };
}

function handleGetState(): State {
  const w = world();
  if (isE2eFlag("tl.e2eTailorStateFails")) refuse(500, "internal", "The state could not be read.");
  return {
    consent: {
      granted: w.consentAt !== undefined,
      ...(w.consentAt ? { text_version: MOCK_TAILOR_TEXT_VERSION, granted_at: w.consentAt } : {}),
      current_text_version: MOCK_TAILOR_TEXT_VERSION,
    },
    allowance: allowance(w),
    has_cv_content: w.scenario !== "no_cv",
  };
}

/** Every reason `POST /v1/tailor/{job_id}` can refuse with, in the order the server checks them. */
function checkCanTailor(w: MockTailor): void {
  if (w.scenario === "running") refuse(409, "running", "A tailoring of your CV is already in progress.");
  if (w.scenario === "paused") refuse(503, "paused", "AI features are paused until next month.");
  if (w.scenario === "budget") refuse(503, "budget", "AI features are paused until next month.");
  if (!w.consentAt) refuse(403, "no_consent", "Consent to CV tailoring is needed first.");
  if (w.used >= MOCK_TAILOR_ALLOWANCE_LIMIT) refuse(403, "used", "This month's CV tailorings were already used.");
  if (w.scenario === "no_cv") refuse(403, "no_cv_content", "Read your CV first.");
}

function handleTailor(jobId: string | undefined): Result {
  const w = world();
  checkCanTailor(w);
  if (!jobId || jobId === MOCK_TAILOR_UNKNOWN_JOB) refuse(404, "not_found", "There is no such job.");
  if (w.scenario === "error") refuse(503, "unavailable", "CV tailoring is unavailable right now.");
  w.used += 1;
  return {
    content: MOCK_TAILORED_CONTENT,
    original: MOCK_ORIGINAL_CONTENT,
    changes: MOCK_TAILOR_CHANGES,
    uncovered_requirements: MOCK_TAILOR_UNCOVERED,
    allowance: allowance(w),
  };
}

function record(w: MockTailor, granted: boolean, at: string): void {
  w.consents.unshift({ purpose: "tailoring", granted, text_version: MOCK_TAILOR_TEXT_VERSION, created_at: at });
}

interface Init {
  params?: { path?: Record<string, unknown> };
}

/** The routes this module backs, merged into the stand-in's route table by `index.ts`. */
export const tailorRoutes: Record<string, (init: Init | undefined) => unknown> = {
  "GET /v1/tailor": () => handleGetState(),
  "POST /v1/tailor/consent": () => {
    const w = world();
    w.consentAt = new Date().toISOString();
    record(w, true, w.consentAt);
  },
  "DELETE /v1/tailor/consent": () => {
    const w = world();
    w.consentAt = undefined;
    // Withdrawing deletes the tailoring records, never the spend: `used` stays, like the server's ledger.
    record(w, false, new Date().toISOString());
  },
  "POST /v1/tailor/{job_id}": (init) => handleTailor(init?.params?.path?.["job_id"] as string | undefined),
};

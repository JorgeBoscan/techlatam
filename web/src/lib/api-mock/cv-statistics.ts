import { ApiError } from "@/lib/api-mock/errors";
import type { components } from "@/types/api";

// The stand-in for the CV statistics consent routes (v1-45, `/v1/cv-statistics/consent`). A fresh account has not
// consented (never pre-ticked); a unit test calls `setMockCvStatisticsScenario` to start from another world. The
// routes answer like the server: `unavailable` (503) when no text version is configured, for the state and the grant
// but never for a withdrawal.

export type CvStatisticsScenario =
  | "none" // never chosen
  | "granted" // consented to the current text version
  | "stale" // consented to an older text version
  | "unavailable"; // no text version configured

type Consent = components["schemas"]["AIRunConsent"];
type ConsentRecord = components["schemas"]["ConsentRecord"];

/** When the granted scenarios consented: fixed, so the screenshots do not move. */
export const MOCK_CV_STATISTICS_CONSENT_AT = "2026-11-21T10:00:00Z";
export const MOCK_CV_STATISTICS_TEXT_VERSION = "cv-statistics-2026-12";
const OLD_TEXT_VERSION = "cv-statistics-2026-06";

/** The version each scenario's person consented to; none for the ones that start without a grant. */
const GRANTED_VERSION = new Map<CvStatisticsScenario, string>([
  ["granted", MOCK_CV_STATISTICS_TEXT_VERSION],
  ["stale", OLD_TEXT_VERSION],
]);

interface MockCvStatistics {
  scenario: CvStatisticsScenario;
  /** The version the person consented to, when the latest record is a grant. */
  grantedVersion: string | undefined;
  grantedAt: string | undefined;
  /** The consent records, newest first (`GET /v1/me/consents`). */
  consents: ConsentRecord[];
}

let current: MockCvStatistics | undefined;

function seed(scenario: CvStatisticsScenario): MockCvStatistics {
  const grantedVersion = GRANTED_VERSION.get(scenario);
  const grantedAt = grantedVersion ? MOCK_CV_STATISTICS_CONSENT_AT : undefined;
  return {
    scenario,
    grantedVersion,
    grantedAt,
    consents:
      grantedVersion && grantedAt
        ? [{ purpose: "cv_statistics", granted: true, text_version: grantedVersion, created_at: grantedAt }]
        : [],
  };
}

function world(): MockCvStatistics {
  current ??= seed("none");
  return current;
}

/** A unit test's way to pick the world; also clears what a previous test left. */
export function setMockCvStatisticsScenario(scenario: CvStatisticsScenario): void {
  current = seed(scenario);
}

export function resetMockCvStatistics(): void {
  current = undefined;
}

/** The CV statistics consent records, for the consent history the AI run's stand-in builds (`ai-run.ts` merges them). */
export function mockCvStatisticsConsentRecords(): readonly ConsentRecord[] {
  return world().consents;
}

function refuseUnavailable(): never {
  const message = "CV statistics is unavailable right now.";
  throw new ApiError(503, "unavailable", message, { error: { code: "unavailable", message } });
}

function handleGetState(): Consent {
  const w = world();
  if (w.scenario === "unavailable") refuseUnavailable();
  return {
    granted: w.grantedVersion !== undefined,
    ...(w.grantedVersion && w.grantedAt ? { text_version: w.grantedVersion, granted_at: w.grantedAt } : {}),
    current_text_version: MOCK_CV_STATISTICS_TEXT_VERSION,
  };
}

function record(w: MockCvStatistics, granted: boolean, at: string): void {
  w.consents.unshift({
    purpose: "cv_statistics",
    granted,
    text_version: MOCK_CV_STATISTICS_TEXT_VERSION,
    created_at: at,
  });
}

/** The routes this module backs, merged into the stand-in's route table by `ai-run.ts` next to the tailoring ones. */
export const cvStatisticsRoutes: Record<string, () => unknown> = {
  "GET /v1/cv-statistics/consent": () => handleGetState(),
  "POST /v1/cv-statistics/consent": () => {
    const w = world();
    if (w.scenario === "unavailable") refuseUnavailable();
    w.grantedVersion = MOCK_CV_STATISTICS_TEXT_VERSION;
    w.grantedAt = new Date().toISOString();
    record(w, true, w.grantedAt);
  },
  "DELETE /v1/cv-statistics/consent": () => {
    const w = world();
    w.grantedVersion = undefined;
    w.grantedAt = undefined;
    record(w, false, new Date().toISOString());
  },
};

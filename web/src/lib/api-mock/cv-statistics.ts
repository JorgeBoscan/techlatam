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

// The admin Usage "CV statistics" tab's stand-in (v1-60, `GET /v1/admin/usage/cv-statistics`): invented figures, one
// world per scenario, picked by `sessionStorage.tl.mockAdminUsage` like the other Usage tabs (`admin-usage.ts`). Any
// other name is the `data` scenario. The figures follow the range, so a range pick visibly changes them.

type CVStatistics = components["schemas"]["CVStatistics"];
type CVRow = components["schemas"]["CVStatisticsRow"];
type CVJobs = components["schemas"]["CVStatisticsJobs"];
type Days = CVStatistics["days"];

const K = 20;
const HIDDEN = { lt: K } as const;
const GENERATED_AT = "2026-12-22T06:40:00Z";

/** Per range: the applications of every person together, the interview rate and the offer rate. */
interface Range {
  applied: number;
  interview: number;
  offer: number;
  people: number;
  before: number;
}
const THIRTY: Range = { applied: 1240, interview: 0.27, offer: 0.06, people: 142, before: 118 };
const WORLD = new Map<Days, Range>([
  [7, { applied: 310, interview: 0.26, offer: 0.055, people: 142, before: 131 }],
  [30, THIRTY],
  [90, { applied: 3410, interview: 0.28, offer: 0.062, people: 142, before: 96 }],
]);

const jobs = (applied: number, interview: number, offer: number): CVJobs => ({
  applied,
  interview: Math.round(applied * interview),
  offer: Math.round(applied * offer),
  interview_rate: interview,
  offer_rate: offer,
});

const row = (key: string, people: number, applied: number, rates: { interview: number; offer?: number }): CVRow => ({
  key,
  people,
  applied,
  interview_rate: rates.interview,
  ...(rates.offer === undefined ? {} : { offer_rate: rates.offer }),
});

const hiddenRow = (key: string, people: number, reason: "dominated" | "paired"): CVRow => ({
  key,
  people,
  applied: HIDDEN,
  hidden_reason: reason,
});

const SKILLS: readonly (readonly [string, number, number, number])[] = [
  ["Go", 38, 0.38, 0.28],
  ["Kubernetes", 31, 0.35, 0.22],
  ["AWS", 54, 0.33, 0.3],
  ["TypeScript", 66, 0.31, 0.35],
  ["Python", 72, 0.29, 0.4],
  ["React", 49, 0.25, 0.3],
  ["PostgreSQL", 44, 0.22, 0.26],
];

const ROLES: readonly (readonly [string, number, number, number, number])[] = [
  ["engineering|junior", 36, 0.3, 0.07, 0.2],
  ["engineering|mid", 58, 0.28, 0.065, 0.3],
  ["engineering|senior", 47, 0.27, 0.06, 0.24],
  ["engineering|staff", 24, 0.25, 0.055, 0.1],
  ["data|senior", 29, 0.26, 0.05, 0.14],
  ["product|senior", 21, 0.24, 0.045, 0.09],
];

function shownWorld(days: Days): CVStatistics {
  const w = WORLD.get(days) ?? THIRTY;
  const share = days / 30;
  // The skills' and roles' rates move with the range's overall rate (the data world is the 30 days).
  const scale = (rate: number): number => Math.round(rate * (w.interview / 0.27) * 1000) / 1000;
  return {
    generated_at: GENERATED_AT,
    days,
    min_group: K,
    consenting_users: w.people,
    previous_consenting_users: w.before,
    users: 1860,
    current: jobs(w.applied, w.interview, w.offer),
    previous: jobs(Math.round(w.applied * 0.87), w.interview - 0.02, w.offer - 0.005),
    tailored: row("tailored", 61, Math.round(410 * share), { interview: 0.34, offer: 0.09 }),
    not_tailored: row("not_tailored", 118, Math.round(830 * share), { interview: 0.22, offer: 0.05 }),
    by_skill: SKILLS.map(([name, people, rate, weight]) =>
      row(name, people, Math.round(w.applied * weight * 0.5), { interview: scale(rate) }),
    ),
    by_role_seniority: ROLES.map(([key, people, rate, offer, weight]) =>
      row(key, people, Math.round(w.applied * weight), { interview: scale(rate), offer }),
    ),
  };
}

const hiddenJobs: CVJobs = { applied: HIDDEN, interview: HIDDEN, offer: HIDDEN };

/** Nobody can be shown: fewer than k people have consented. */
function fewWorld(days: Days): CVStatistics {
  const hiddenRowOf = (key: string): CVRow => ({ key, people: HIDDEN, applied: HIDDEN });
  return {
    ...shownWorld(days),
    consenting_users: HIDDEN,
    previous_consenting_users: HIDDEN,
    current: hiddenJobs,
    previous: hiddenJobs,
    tailored: hiddenRowOf("tailored"),
    not_tailored: hiddenRowOf("not_tailored"),
    by_skill: [],
    by_role_seniority: [],
  };
}

/** Enough people, fewer than k of them with a job marked applied in the range. */
function underKWorld(days: Days): CVStatistics {
  return {
    ...shownWorld(days),
    consenting_users: 64,
    previous_consenting_users: 58,
    current: hiddenJobs,
    previous: hiddenJobs,
    tailored: { key: "tailored", people: 24, applied: HIDDEN },
    not_tailored: { key: "not_tailored", people: 40, applied: HIDDEN },
    by_skill: [],
    by_role_seniority: [],
  };
}

function dominatedWorld(days: Days): CVStatistics {
  const world = shownWorld(days);
  return { ...world, by_skill: world.by_skill.map((s) => (s.key === "React" ? hiddenRow(s.key, 49, "dominated") : s)) };
}

function pairedWorld(days: Days): CVStatistics {
  const world = shownWorld(days);
  return {
    ...world,
    tailored: hiddenRow("tailored", 61, "paired"),
    not_tailored: hiddenRow("not_tailored", 118, "paired"),
    by_skill: world.by_skill.map((s) => (s.key === "PostgreSQL" ? hiddenRow(s.key, 44, "paired") : s)),
  };
}

const WORLDS = new Map<string, (days: Days) => CVStatistics>([
  ["few", fewWorld],
  ["empty", (days) => ({ ...fewWorld(days), users: 0 })],
  ["applicantsUnderK", underKWorld],
  ["dominated", dominatedWorld],
  ["paired", pairedWorld],
]);

/** The tab's answer for a range and a scenario name (`null` and every unknown name is the loaded `data` world). */
export function cvStatisticsUsageFixture(days: Days, scenario: string | null): CVStatistics {
  return ((scenario === null ? undefined : WORLDS.get(scenario)) ?? shownWorld)(days);
}

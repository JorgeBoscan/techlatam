import { handleListMyConsents } from "@/lib/api-mock/consents";
import {
  cvStatisticsRoutes,
  mockCvStatisticsConsentRecords,
  resetMockCvStatistics,
} from "@/lib/api-mock/cv-statistics";
import { ApiError } from "@/lib/api-mock/errors";
import { jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { mockTailorConsentRecords, resetMockTailor, tailorRoutes } from "@/lib/api-mock/tailor";
import type { components, operations } from "@/types/api";

// The stand-in for the AI run routes (v0-42, `/v1/ai-run*`). One fixture per server state, picked by a scenario: a unit
// test calls `setMockAiRunScenario`, an e2e build reads `localStorage.tl.e2eAiRun` (only there, like the other
// `tl.e2e*` flags in `index.ts`). The routes answer the way the real ones do, errors included, so the page is driven by
// the server's `reason`, never by anything the stand-in lets the client guess.

export type AiRunScenario =
  | "fresh" // no consent yet, nothing used
  | "available" // consent given, nothing used
  | "unlimited" // an admin: no per-user limit
  | "used" // this month's run is done and its ranking exists
  | "paused" // the global budget is spent or the kill switch is on
  | "cooldown" // the CV part was replaced less than 30 days ago
  | "correction" // a CV was read and its correction window is open
  | "running" // a ranking is in progress and never ends
  | "runningEnds" // a ranking is in progress (a reload mid-run) and is done after the usual polls
  | "slowCv" // consent given, nothing used; reading a CV takes a few seconds (the "Reading CV" step stays on screen)
  | "cvFails" // consent given, nothing used; reading a CV fails with a server error (the file stays chosen)
  | "runFails" // consent given, nothing used; a started ranking ends failed
  | "unavailable" // OpenRouter has no zero-retention endpoint
  | "noMatches" // nothing to rank
  | "noMatchesNotYet" // nothing to rank, and the profile is not finished (so not eligible: no upload)
  | "noMatchesCooldown" // nothing to rank, eligible, but the CV part was replaced recently (no upload)
  | "failed" // the last ranking failed
  | "notYetAge" // the account is too young, otherwise ready
  | "notYetOnboarding" // the profile is not finished, otherwise ready
  | "notYetDays" // the account was active on too few days, otherwise ready
  | "notYetAll" // none of the three conditions is met
  | "tryTomorrow"; // the daily cap for new accounts is full

type State = components["schemas"]["AIRunState"];
type Result = components["schemas"]["AIRunResult"];
type Vote = components["schemas"]["AIRunVoteRequest"]["vote"];
type Latest = components["schemas"]["AIRunLatest"];
type ConsentRecord = components["schemas"]["ConsentRecord"];

/** When the consented scenarios consented: fixed, so the screenshots do not move. */
export const MOCK_AI_RUN_CONSENT_AT = "2026-11-20T15:30:00Z";

export const MOCK_AI_RUN_CONTACT = {
  name: "Ana Pérez",
  email: "ana.perez@example.test",
  phone: "+52 55 0000 0000",
  city: "Mexico City",
  links: ["https://example.test/ana"],
};

/** Polls a started ranking stays `running` before it is `done`, so the running state is seen. */
const POLLS_UNTIL_DONE = 2;
/** How long `slowCv` takes to read a CV. */
const SLOW_CV_MS = 4000;
const RANKING_ID = "00000000-0000-4000-8000-0000000000a1";
const CONSENT_VERSION = "ai-run-2026-12";
const HOUR_MS = 3_600_000;
const DAY_MS = 24 * HOUR_MS;

interface MockAiRun {
  scenario: AiRunScenario;
  /** When the consent was given; undefined while none is. */
  consentAt: string | undefined;
  /** The AI run consent records, newest first (`GET /v1/me/consents`): one per grant and per withdrawal. */
  consents: ConsentRecord[];
  used: number;
  ranking: { status: Latest["status"]; polls: number; createdAt: string } | undefined;
  vote: Vote | undefined;
  correctionUntil: string | undefined;
  nextUploadOn: string | undefined;
  /** Successful no-save reads (onboarding), counted against the per-person cap of `MOCK_ONBOARDING_READS_PER_DAY`. */
  draftReads: number;
}

let current: MockAiRun | undefined;
let forced: AiRunScenario | undefined;

function isoDate(ms: number): string {
  return new Date(ms).toISOString().slice(0, 10);
}

function e2eScenario(): AiRunScenario | undefined {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return undefined;
  try {
    return (window.localStorage.getItem("tl.e2eAiRun") as AiRunScenario | null) ?? undefined;
  } catch {
    return undefined;
  }
}

/** The ranking a scenario starts with, when it has one; how many runs it shows used; the state it pins, if it does. */
const RANKING_STATUS = new Map<AiRunScenario, Latest["status"]>([
  ["used", "done"],
  ["failed", "failed"],
  ["running", "running"],
  ["runningEnds", "running"],
]);
const USED = new Map<AiRunScenario, number>([
  ["used", 1],
  ["unlimited", 3],
]);
const STATE_OF = new Map<AiRunScenario, State["state"]>([
  ["paused", "paused"],
  ["unavailable", "unavailable"],
  ["noMatches", "no_matches"],
  ["noMatchesNotYet", "no_matches"],
  ["noMatchesCooldown", "no_matches"],
]);

function seed(scenario: AiRunScenario): MockAiRun {
  const now = Date.now();
  const consentAt = scenario === "fresh" ? undefined : MOCK_AI_RUN_CONSENT_AT;
  const status = RANKING_STATUS.get(scenario);
  return {
    scenario,
    consentAt,
    consents: consentAt
      ? [{ purpose: "ai_run", granted: true, text_version: CONSENT_VERSION, created_at: consentAt }]
      : [],
    used: USED.get(scenario) ?? 0,
    ranking: status ? { status, polls: 0, createdAt: new Date(now - 2 * DAY_MS).toISOString() } : undefined,
    vote: undefined,
    correctionUntil: scenario === "correction" ? new Date(now + 2 * HOUR_MS).toISOString() : undefined,
    nextUploadOn: scenario === "cooldown" || scenario === "noMatchesCooldown" ? isoDate(now + 12 * DAY_MS) : undefined,
    draftReads: 0,
  };
}

function world(): MockAiRun {
  current ??= seed(forced ?? e2eScenario() ?? "available");
  return current;
}

/** A unit test's way to pick the world; also clears what a previous test left. */
export function setMockAiRunScenario(scenario: AiRunScenario): void {
  forced = scenario;
  current = seed(scenario);
}

export function resetMockAiRun(): void {
  forcedCvRefusal = undefined;
  forced = undefined;
  current = undefined;
  resetMockTailor(); // the tailoring routes share this world's reset and consent history
  resetMockCvStatistics(); // and so do the CV statistics ones
}

function resetsOn(): string {
  const now = new Date();
  return isoDate(Date.UTC(now.getUTCFullYear(), now.getUTCMonth() + 1, 1));
}

function serverState(w: MockAiRun): State["state"] {
  const fixed = STATE_OF.get(w.scenario);
  if (fixed) return fixed;
  if (w.ranking?.status === "running") return "running";
  if (w.ranking?.status === "failed") return "failed";
  return w.used >= 1 && w.scenario !== "unlimited" ? "used" : "available";
}

type Missing = State["eligibility"]["missing"];

const AGE_MISSING: Missing[number] = { condition: "account_age", have: 3, need: 7 };
const ONBOARDING_MISSING: Missing[number] = { condition: "onboarding", have: 0, need: 1 };
const DAYS_MISSING: Missing[number] = { condition: "active_days", have: 1, need: 2 };

/** What each "not yet" scenario still lacks, in the order the server lists it. */
const MISSING = new Map<AiRunScenario, Missing>([
  ["notYetAge", [AGE_MISSING]],
  ["notYetOnboarding", [ONBOARDING_MISSING]],
  ["noMatchesNotYet", [ONBOARDING_MISSING]],
  ["notYetDays", [DAYS_MISSING]],
  ["notYetAll", [AGE_MISSING, ONBOARDING_MISSING, DAYS_MISSING]],
]);

function nextUtcMidnight(): string {
  const now = new Date();
  return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + 1)).toISOString();
}

function handleGetState(): State {
  const w = world();
  const ranking = w.ranking;
  return {
    state: serverState(w),
    used: w.used,
    ...(w.scenario === "unlimited" ? {} : { limit: 1 }),
    resets_on: resetsOn(),
    consent: {
      granted: w.consentAt !== undefined,
      ...(w.consentAt ? { text_version: CONSENT_VERSION, granted_at: w.consentAt } : {}),
      current_text_version: CONSENT_VERSION,
    },
    processor: {
      maker: "OpenRouter",
      hosts: [{ name: "OpenAI" }, { name: "Microsoft Azure" }],
      retention_copy: "Zero data retention.",
    },
    cv: {
      ...(w.nextUploadOn ? { next_upload_on: w.nextUploadOn } : {}),
      ...(w.correctionUntil ? { correction_until: w.correctionUntil } : {}),
    },
    eligibility: { eligible: !MISSING.has(w.scenario), missing: MISSING.get(w.scenario) ?? [] },
    new_account_cap: w.scenario === "tryTomorrow" ? { full: true, resets_at: nextUtcMidnight() } : { full: false },
    ...(ranking
      ? {
          latest_ranking: {
            id: RANKING_ID,
            month: isoDate(Date.now()).slice(0, 7),
            status: ranking.status,
            created_at: ranking.createdAt,
          },
        }
      : {}),
  };
}

const CV_UNREADABLE_MESSAGE = "The CV could not be read.";
const PAUSED_MESSAGE = "AI is paused.";
const CONSENT_MESSAGE = "Consent is needed.";
const UNAVAILABLE_MESSAGE = "AI is unavailable.";

function refuse(status: number, code: string, message: string): never {
  throw new ApiError(status, code, message, { error: { code, message } });
}

/** The abuse controls, after the global checks and consent and before the allowance (the server's order). */
function checkGate(w: MockAiRun): void {
  if (MISSING.has(w.scenario)) refuse(403, "not_eligible", "This account cannot start an AI run yet.");
  if (w.scenario === "tryTomorrow") refuse(403, "new_account_cap", "AI runs for new accounts are full today.");
}

/** Every reason `POST /v1/ai-run` (and the CV read) can refuse with, in the order the server checks them. */
function checkCanRun(w: MockAiRun): void {
  if (w.scenario === "paused") refuse(503, "paused", PAUSED_MESSAGE);
  if (!w.consentAt) refuse(403, "no_consent", CONSENT_MESSAGE);
  if (w.scenario === "unavailable") refuse(503, "unavailable", UNAVAILABLE_MESSAGE);
  checkGate(w);
  if (w.scenario === "noMatches") refuse(409, "no_matches", "Nothing to rank.");
  if (w.ranking?.status === "running") refuse(409, "running", "A ranking is running.");
  if (w.used >= 1 && w.scenario !== "unlimited") refuse(403, "used", "This month's run is used.");
}

function handleStart(): operations["startAIRun"]["responses"][202]["content"]["application/json"] {
  const w = world();
  checkCanRun(w);
  w.ranking = { status: "running", polls: 0, createdAt: new Date().toISOString() };
  w.vote = undefined;
  return { ranking_id: RANKING_ID };
}

function recordConsent(w: MockAiRun, granted: boolean, at: string): void {
  w.consents.unshift({ purpose: "ai_run", granted, text_version: CONSENT_VERSION, created_at: at });
}

function handleGrantConsent(): undefined {
  const w = world();
  w.consentAt = new Date().toISOString();
  recordConsent(w, true, w.consentAt);
  return undefined;
}

function handleWithdrawConsent(): undefined {
  const w = world();
  w.consentAt = undefined;
  recordConsent(w, false, new Date().toISOString());
  w.correctionUntil = undefined;
  w.nextUploadOn = undefined;
  return undefined;
}

const MAX_CV_BYTES = 5 * 1024 * 1024;

type CvAnswer = operations["readAIRunCV"]["responses"][200]["content"]["application/json"];

function checkCanReadCv(w: MockAiRun, file: File): void {
  if (w.scenario === "cvFails") refuse(500, "internal", CV_UNREADABLE_MESSAGE);
  if (file.size > MAX_CV_BYTES) refuse(413, "too_large", "The file is over 5 MB.");
  if (w.scenario === "paused") refuse(503, "paused", PAUSED_MESSAGE);
  if (!w.consentAt) refuse(403, "no_consent", CONSENT_MESSAGE);
  checkGate(w);
  if (w.nextUploadOn) refuse(403, "cv_cooldown", "The CV part was replaced recently.");
  if (w.ranking?.status === "running") refuse(409, "running", "A ranking is running.");
  // The stand-in's one unreadable CV: a file whose name says so (e2e and unit tests upload "scanned.pdf").
  if (file.name.toLowerCase().includes("scanned")) refuse(415, "unreadable_cv", "No text could be read.");
}

/** The settings default of `ai.onboarding_cv_reads_per_day`. */
export const MOCK_ONBOARDING_READS_PER_DAY = 3;

/** What a no-save read answers with: more than a saving read's one skill, so a filled form shows every field. */
const DRAFT_CV_PART: CvAnswer["profile_cv_part"] = {
  target_titles: ["Backend Engineer", "Platform Engineer"],
  seniority: "senior",
  years_experience: 8,
  skills: [{ name: "Go" }, { name: "PostgreSQL" }, { name: "AWS" }],
  languages: [
    { code: "es", level: "native" },
    { code: "en", level: "C1" },
  ],
  domains: ["fintech"],
};

/** A refusal a test or an e2e run forces on the next no-save reads (status and error code), until it is cleared. */
let forcedCvRefusal: { status: number; code: string } | undefined;

/** A unit test's way to make every no-save CV read refuse with `status` and `code`; `undefined` clears it. */
export function setMockCvReadRefusal(refusal: { status: number; code: string } | undefined): void {
  forcedCvRefusal = refusal;
}

/** An e2e run's way: `localStorage.tl.e2eCvRead` = "<status>:<code>", only in the e2e mock build, like `tl.e2eAiRun`. */
function e2eCvRefusal(): { status: number; code: string } | undefined {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return undefined;
  try {
    const [status, code] = (window.localStorage.getItem("tl.e2eCvRead") ?? "").split(":");
    return status && code ? { status: Number(status), code } : undefined;
  } catch {
    return undefined;
  }
}

/**
 * A read that saves nothing (`save=false`, onboarding): the same consent, pause and size checks, no eligibility gate (the
 * stand-in does not model a finished profile), no cooldown, and the per-person cap on successful reads.
 */
function checkCanReadDraft(w: MockAiRun, file: File): void {
  const forced = forcedCvRefusal ?? e2eCvRefusal();
  if (forced) refuse(forced.status, forced.code, CV_UNREADABLE_MESSAGE);
  if (w.scenario === "cvFails") refuse(500, "internal", CV_UNREADABLE_MESSAGE);
  if (file.size > MAX_CV_BYTES) refuse(413, "file_too_large", "The file is over 5 MB.");
  if (w.scenario === "paused") refuse(503, "paused", PAUSED_MESSAGE);
  if (!w.consentAt) refuse(403, "no_consent", CONSENT_MESSAGE);
  if (w.scenario === "unavailable") refuse(503, "unavailable", UNAVAILABLE_MESSAGE);
  if (w.draftReads >= MOCK_ONBOARDING_READS_PER_DAY) refuse(403, "used", "The daily limit of CV reads is used.");
  if (file.name.toLowerCase().includes("scanned")) refuse(415, "unreadable_cv", "No text could be read.");
}

function handleReadCv(body: unknown, save: boolean): CvAnswer | Promise<CvAnswer> {
  const w = world();
  const file = body instanceof FormData ? body.get("file") : null;
  if (!(file instanceof File)) refuse(400, "bad_request", "No file.");
  if (!save) {
    checkCanReadDraft(w, file);
    w.draftReads += 1; // nothing else: a no-save read stores no profile, no CV part and no dates
    const draft = { profile_cv_part: { ...DRAFT_CV_PART }, contact: { ...MOCK_AI_RUN_CONTACT } };
    return w.scenario === "slowCv" ? after(SLOW_CV_MS, draft) : draft;
  }
  checkCanReadCv(w, file);
  w.correctionUntil = new Date(Date.now() + 24 * HOUR_MS).toISOString();
  w.nextUploadOn = isoDate(Date.now() + 30 * DAY_MS);
  const answer = { profile_cv_part: { skills: [{ name: "Go" }] }, contact: { ...MOCK_AI_RUN_CONTACT } };
  return w.scenario === "slowCv" ? after(SLOW_CV_MS, answer) : answer;
}

function after<T>(ms: number, value: T): Promise<T> {
  return new Promise((resolve) => {
    setTimeout(() => {
      resolve(value);
    }, ms);
  });
}

function rankedJobs(): { regular: Result["regular"]; ai: Result["ai"] } {
  const picked = jobRecords.slice(3, 7).map((record) => record.job);
  const regular = picked.map((job, index) => ({
    job_id: job.id,
    title: job.title,
    company: job.company,
    score: 82 - index * 3,
    source: job.source,
  }));
  // The model left the first regular job out: the server appends it last with an empty reason (v1-10).
  const ai = [...picked.slice(1).reverse(), ...picked.slice(0, 1)].map((job, index, all) => ({
    job_id: job.id,
    title: job.title,
    company: job.company,
    reason: index === all.length - 1 ? "" : `strongest skills match for role ${String(index + 1)}.`,
    ...(index % 2 === 0 ? { concern: "on-call rotation not described." } : {}),
    source: job.source,
  }));
  return { regular, ai };
}

function handleGetResult(): Result {
  const w = world();
  const ranking = w.ranking;
  if (!ranking) refuse(404, "not_found", "No such ranking.");
  if (ranking.status === "running" && w.scenario !== "running") {
    ranking.polls += 1;
    if (ranking.polls >= POLLS_UNTIL_DONE) {
      ranking.status = w.scenario === "runFails" ? "failed" : "done";
      if (ranking.status === "done") w.used += 1;
    }
  }
  if (ranking.status !== "done") return { status: ranking.status, regular: [], ai: [] };
  return { status: "done", ...(w.vote ? { vote: w.vote } : {}), ...rankedJobs() };
}

function handleVote(body: unknown): undefined {
  const w = world();
  if (!w.ranking) refuse(404, "not_found", "No such ranking.");
  w.vote = (body as components["schemas"]["AIRunVoteRequest"]).vote;
  return undefined;
}

interface Init {
  body?: unknown;
  params?: { query?: { save?: boolean } };
}

/** The routes this module backs, merged into the stand-in's route table by `index.ts`. */
export const aiRunRoutes: Record<string, (init: Init | undefined) => unknown> = {
  "GET /v1/ai-run": () => handleGetState(),
  // The history holds every purpose's records: the AI run's, tailoring's and CV statistics' (`consents.ts` sorts them, newest first).
  "GET /v1/me/consents": () =>
    handleListMyConsents([...world().consents, ...mockTailorConsentRecords(), ...mockCvStatisticsConsentRecords()]),
  "POST /v1/ai-run": () => handleStart(),
  "POST /v1/ai-run/consent": () => {
    handleGrantConsent();
  },
  "DELETE /v1/ai-run/consent": () => {
    handleWithdrawConsent();
  },
  "POST /v1/ai-run/cv": (init) => handleReadCv(init?.body, init?.params?.query?.save ?? true),
  "GET /v1/ai-run/{id}": () => handleGetResult(),
  "PUT /v1/ai-run/{id}/vote": (init) => {
    handleVote(init?.body);
  },
  ...tailorRoutes,
  ...cvStatisticsRoutes,
};

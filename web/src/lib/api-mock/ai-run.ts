import { ApiError } from "@/lib/api-mock/errors";
import { jobRecords } from "@/lib/api-mock/fixtures/jobs";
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
  | "unavailable" // OpenRouter has no zero-retention endpoint
  | "noMatches" // nothing to rank
  | "failed"; // the last ranking failed

type State = components["schemas"]["AIRunState"];
type Result = components["schemas"]["AIRunResult"];
type Vote = components["schemas"]["AIRunVoteRequest"]["vote"];
type Latest = components["schemas"]["AIRunLatest"];

export const MOCK_AI_RUN_CONTACT = {
  name: "Ana Pérez",
  email: "ana.perez@example.test",
  phone: "+52 55 0000 0000",
  city: "Mexico City",
  links: ["https://example.test/ana"],
};

/** Polls a started ranking stays `running` before it is `done`, so the running state is seen. */
const POLLS_UNTIL_DONE = 2;
const RANKING_ID = "00000000-0000-4000-8000-0000000000a1";
const CONSENT_VERSION = "ai-run-2026-12";
const HOUR_MS = 3_600_000;
const DAY_MS = 24 * HOUR_MS;

interface MockAiRun {
  scenario: AiRunScenario;
  consent: boolean;
  used: number;
  ranking: { status: Latest["status"]; polls: number; createdAt: string } | undefined;
  vote: Vote | undefined;
  correctionUntil: string | undefined;
  nextUploadOn: string | undefined;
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
]);
const USED = new Map<AiRunScenario, number>([
  ["used", 1],
  ["unlimited", 3],
]);
const STATE_OF = new Map<AiRunScenario, State["state"]>([
  ["paused", "paused"],
  ["unavailable", "unavailable"],
  ["noMatches", "no_matches"],
]);

function seed(scenario: AiRunScenario): MockAiRun {
  const now = Date.now();
  const consent = scenario !== "fresh";
  const status = RANKING_STATUS.get(scenario);
  return {
    scenario,
    consent,
    used: USED.get(scenario) ?? 0,
    ranking: status ? { status, polls: 0, createdAt: new Date(now - 2 * DAY_MS).toISOString() } : undefined,
    vote: undefined,
    correctionUntil: scenario === "correction" ? new Date(now + 2 * HOUR_MS).toISOString() : undefined,
    nextUploadOn: scenario === "cooldown" ? isoDate(now + 12 * DAY_MS) : undefined,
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
  forced = undefined;
  current = undefined;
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

function handleGetState(): State {
  const w = world();
  const ranking = w.ranking;
  return {
    state: serverState(w),
    used: w.used,
    ...(w.scenario === "unlimited" ? {} : { limit: 1 }),
    resets_on: resetsOn(),
    consent: {
      granted: w.consent,
      ...(w.consent ? { text_version: CONSENT_VERSION } : {}),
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

function refuse(status: number, code: string, message: string): never {
  throw new ApiError(status, code, message, { error: { code, message } });
}

/** Every reason `POST /v1/ai-run` (and the CV read) can refuse with, in the order the server checks them. */
function checkCanRun(w: MockAiRun): void {
  if (w.scenario === "paused") refuse(503, "paused", "AI is paused.");
  if (!w.consent) refuse(403, "no_consent", "Consent is needed.");
  if (w.scenario === "unavailable") refuse(503, "unavailable", "AI is unavailable.");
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

function handleGrantConsent(): undefined {
  world().consent = true;
  return undefined;
}

function handleWithdrawConsent(): undefined {
  const w = world();
  w.consent = false;
  w.correctionUntil = undefined;
  w.nextUploadOn = undefined;
  return undefined;
}

const MAX_CV_BYTES = 5 * 1024 * 1024;

function handleReadCv(body: unknown): operations["readAIRunCV"]["responses"][200]["content"]["application/json"] {
  const w = world();
  const file = body instanceof FormData ? body.get("file") : null;
  if (!(file instanceof File)) refuse(400, "bad_request", "No file.");
  if (file.size > MAX_CV_BYTES) refuse(413, "too_large", "The file is over 5 MB.");
  if (w.scenario === "paused") refuse(503, "paused", "AI is paused.");
  if (!w.consent) refuse(403, "no_consent", "Consent is needed.");
  if (w.nextUploadOn) refuse(403, "cv_cooldown", "The CV part was replaced recently.");
  if (w.ranking?.status === "running") refuse(409, "running", "A ranking is running.");
  // The stand-in's one unreadable CV: a file whose name says so (e2e and unit tests upload "scanned.pdf").
  if (file.name.toLowerCase().includes("scanned")) refuse(415, "unreadable_cv", "No text could be read.");
  w.correctionUntil = new Date(Date.now() + 24 * HOUR_MS).toISOString();
  w.nextUploadOn = isoDate(Date.now() + 30 * DAY_MS);
  return { profile_cv_part: { skills: [{ name: "Go" }] }, contact: { ...MOCK_AI_RUN_CONTACT } };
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
  const ai = [...picked].reverse().map((job, index) => ({
    job_id: job.id,
    title: job.title,
    company: job.company,
    reason: `strongest skills match for role ${String(index + 1)}.`,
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
      ranking.status = "done";
      w.used += 1;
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
}

/** The routes this module backs, merged into the stand-in's route table by `index.ts`. */
export const aiRunRoutes: Record<string, (init: Init | undefined) => unknown> = {
  "GET /v1/ai-run": () => handleGetState(),
  "POST /v1/ai-run": () => handleStart(),
  "POST /v1/ai-run/consent": () => {
    handleGrantConsent();
  },
  "DELETE /v1/ai-run/consent": () => {
    handleWithdrawConsent();
  },
  "POST /v1/ai-run/cv": (init) => handleReadCv(init?.body),
  "GET /v1/ai-run/{id}": () => handleGetResult(),
  "PUT /v1/ai-run/{id}/vote": (init) => {
    handleVote(init?.body);
  },
};

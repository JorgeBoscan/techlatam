import { firstInvalid, validateAddJob } from "@/components/app/add-job/validate";
import { ApiError } from "@/lib/api-mock/errors";
import type { JobRecord } from "@/lib/api-mock/fixtures/jobs";
import { getMockRole } from "@/lib/api-mock/role";
import type { components, operations } from "@/types/api";

type Job = components["schemas"]["Job"];
type AddBody = operations["addJob"]["requestBody"]["content"]["application/json"];
type Usage = operations["getAddedJobsUsage"]["responses"][200]["content"]["application/json"];

/** The defaults the real service ships with (spec FR-007): 10 a day, 200 in total; an admin has none. */
export const MOCK_DAILY_LIMIT = 10;
export const MOCK_TOTAL_LIMIT = 200;

interface Stored {
  job: Job;
  createdAt: string;
}

// Same reason as `store.ts`'s `persistStatuses`: every in-app entry is a full page load, so the list of jobs one added
// has to survive in sessionStorage or Today would never show it.
function storageKey(): string {
  return `tl.mockAddedJobs.${getMockRole()}`;
}

function readStored(): Stored[] {
  if (typeof window === "undefined") return [];
  try {
    const raw = window.sessionStorage.getItem(storageKey());
    return raw ? (JSON.parse(raw) as Stored[]) : [];
  } catch {
    return [];
  }
}

function writeStored(all: readonly Stored[]): void {
  try {
    window.sessionStorage.setItem(storageKey(), JSON.stringify(all));
  } catch {
    // Storage unavailable: the job is lost on the next page load, which only affects this stand-in.
  }
}

/** Part of `resetMockState()`. */
export function clearStoredAddedJobs(): void {
  try {
    window.sessionStorage.removeItem("tl.mockAddedJobs.user");
    window.sessionStorage.removeItem("tl.mockAddedJobs.admin");
  } catch {
    // Nothing to clear.
  }
}

/**
 * Switches for the e2e build only (localStorage, written by an init script; the real service is what decides in
 * production): `tl.e2eAddedToday` is how many jobs the user already added today (the limit state), and
 * `tl.e2eAddJobFail` makes the next add answer 500 once (the server-error state).
 */
function e2eNumber(key: string): number {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return 0;
  try {
    return Number.parseInt(window.localStorage.getItem(key) ?? "0", 10) || 0;
  } catch {
    return 0;
  }
}

function takeE2eFailure(): boolean {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return false;
  try {
    const set = window.localStorage.getItem("tl.e2eAddJobFail") === "1";
    window.localStorage.removeItem("tl.e2eAddJobFail");
    return set;
  } catch {
    return false;
  }
}

function utcDay(iso: string): string {
  return iso.slice(0, 10);
}

/** The jobs this user added, newest first, as the fixture records the list handlers filter. */
export function addedRecords(): JobRecord[] {
  return readStored()
    .map(({ job }): JobRecord => ({
      job,
      workMode: "remote",
      roleFamily: "engineering",
      seniority: "mid",
      employmentType: "employee",
      languages: ["en"],
    }))
    .reverse();
}

export function handleGetAddedJobsUsage(): Usage {
  const today = utcDay(new Date().toISOString());
  const stored = readStored();
  const admin = getMockRole() === "admin";
  return {
    today: stored.filter((entry) => utcDay(entry.createdAt) === today).length + e2eNumber("tl.e2eAddedToday"),
    total: stored.length,
    daily_limit: admin ? null : MOCK_DAILY_LIMIT,
    total_limit: admin ? null : MOCK_TOTAL_LIMIT,
  };
}

function nextUtcMidnight(): string {
  const now = new Date();
  return new Date(Date.UTC(now.getUTCFullYear(), now.getUTCMonth(), now.getUTCDate() + 1)).toISOString();
}

/** The 429 of the contract: the uniform error body, `next_allowed_at` only for the daily limit. */
function limitError(limit: "daily" | "total"): ApiError {
  const code = `${limit}_limit_reached`;
  const message = "The limit for added jobs is reached.";
  const next = limit === "daily" ? { next_allowed_at: nextUtcMidnight() } : {};
  return new ApiError(429, code, message, { error: { code, message, ...next } });
}

function checkLimits(): void {
  const usage = handleGetAddedJobsUsage();
  if (typeof usage.total_limit === "number" && usage.total >= usage.total_limit) throw limitError("total");
  if (typeof usage.daily_limit === "number" && usage.today >= usage.daily_limit) throw limitError("daily");
}

function checkBody(body: AddBody): void {
  const values = { location: "", salary: "", notes: "", ...body };
  const errors = validateAddJob(values);
  const first = firstInvalid(errors);
  if (first) {
    const { field, code } = first;
    throw new ApiError(400, code, "A field is not valid.", {
      error: { code, message: "A field is not valid.", fields: [`/${field}`] },
    });
  }
}

export function handleAddJob(body: AddBody): Job {
  if (takeE2eFailure()) throw new ApiError(500, "internal", "Something went wrong.");
  checkBody(body);
  checkLimits();
  const url = body.url.trim();
  const now = new Date().toISOString();
  const job: Job = {
    id: crypto.randomUUID(),
    title: body.title.trim(),
    company: body.company.trim(),
    source: {
      name: new URL(url).hostname.replace(/^www\./, ""),
      type: "user_added",
      url,
      attribution: "Added by you",
      retrieved_at: now,
    },
  };
  if (body.location?.trim()) job.location = body.location.trim();
  if (body.notes?.trim()) job.summary = body.notes.trim().slice(0, 500);
  writeStored([...readStored(), { job, createdAt: now }]);
  return job;
}

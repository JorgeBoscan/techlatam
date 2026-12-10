import { ApiError } from "@/lib/api-mock/errors";
import { jobById, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { getMockRole } from "@/lib/api-mock/role";
import type { components, operations } from "@/types/api";

type Job = components["schemas"]["Job"];
type ApplyKit = components["schemas"]["ApplyKit"];
type Problem = components["schemas"]["ReportProblem"];
type Group = components["schemas"]["AdminReportGroup"];
type GroupStatus = Group["status"];
type ReportList = components["schemas"]["AdminReportList"];
type ReportFiled = components["schemas"]["JobReportFiled"];
type CreateBody = operations["createJobReport"]["requestBody"]["content"]["application/json"];
type ResolveBody = components["schemas"]["ReportResolve"];

/** One filed report, as the stand-in keeps it (the real API also keeps the user and a snapshot). */
interface StoredReport {
  jobId: string;
  problem: Problem;
  at: string;
  /** Filed by the signed-in user (the seed reports are other people's). */
  mine?: boolean;
}

interface ReportsState {
  reports: StoredReport[];
  /** Jobs the reporter no longer sees (`closed` and `location` reports hide the job for its reporter only). */
  hidden: string[];
  /** The outcome of the groups an admin has closed. A group not listed here is open. */
  outcomes: Record<string, "resolved" | "not_a_problem">;
}

/** A parsing-rules folder of an example repository, so the "Fix with a rule" link has somewhere to point locally. */
export const MOCK_RULES_URL = "https://github.com/example-org/example-data/tree/main/parsing-rules";

const STORAGE_KEY = "tl.mockReports";
const HIDING_PROBLEMS: readonly Problem[] = ["closed", "location"];

/** Three groups, as the render's table shows them: two open (Wrong location, Closed) and one resolved (Wrong salary). */
function seed(): ReportsState {
  const at = (days: number): string => new Date(Date.UTC(2026, 11, 4 - days, 9)).toISOString();
  const id = (index: number): string => jobRecords.at(index)?.job.id ?? "";
  return {
    reports: [
      { jobId: id(11), problem: "location", at: at(2) },
      { jobId: id(11), problem: "location", at: at(1) },
      { jobId: id(11), problem: "other", at: at(0) },
      { jobId: id(12), problem: "closed", at: at(3) },
      { jobId: id(13), problem: "salary", at: at(5) },
    ],
    hidden: [],
    outcomes: { [id(13)]: "resolved" },
  };
}

let state: ReportsState | undefined;

function load(): ReportsState {
  if (state) return state;
  try {
    const raw = typeof window === "undefined" ? null : window.sessionStorage.getItem(STORAGE_KEY);
    state = raw ? (JSON.parse(raw) as ReportsState) : seed();
  } catch {
    state = seed();
  }
  return state;
}

function save(next: ReportsState): void {
  state = next;
  try {
    window.sessionStorage.setItem(STORAGE_KEY, JSON.stringify(next));
  } catch {
    // Blocked storage: the change lives for this page only.
  }
}

/** Forgets every report and goes back to the seed (`resetMockState`, so suites don't leak into each other). */
export function resetMockReports(): void {
  state = undefined;
  try {
    window.sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // Nothing stored to clear.
  }
}

/** True when the signed-in user reported this job as closed or in the wrong location: the list leaves it out. */
export function isHiddenByReport(jobId: string): boolean {
  return load().hidden.includes(jobId);
}

/** When the signed-in user reported this job (`Job.reported_at`), undefined when they have not. */
export function myReportedAt(jobId: string): string | undefined {
  return load().reports.find((r) => r.mine === true && r.jobId === jobId)?.at;
}

function requireJob(id: string): NonNullable<ReturnType<typeof jobById>> {
  const record = jobById(id);
  if (!record) throw new ApiError(404, "not_found", "Job not found.");
  return record;
}

/**
 * `GET /v1/jobs/{id}/apply-kit`. Jobs with an odd position in the fixture list carry application questions and the
 * others none, so both states of the card can be shown.
 */
export function handleGetApplyKit(id: string): ApplyKit {
  const record = requireJob(id);
  const hasQuestions = jobRecords.indexOf(record) % 2 === 1;
  return {
    job: withReportedAt(record.job),
    official_url: record.job.source.url,
    meets: [
      { kind: "skill", label: "Go, PostgreSQL, AWS, gRPC, Terraform" },
      { kind: "seniority", label: "Senior level", value: "senior" },
      { kind: "language", label: "English C1", value: "en", level: "C1" },
    ],
    to_confirm: [
      { kind: "skill", label: "Kubernetes" },
      { kind: "eligibility", label: "Contractor arrangement", value: "contractor" },
    ],
    questions: hasQuestions
      ? [
          { label: "Why are you interested in this role?", required: true },
          { label: "Years of experience with Go?", required: true },
          { label: "Expected compensation (USD)?", required: false },
        ]
      : [],
    checklist: [],
  };
}

/** A job as the signed-in user sees it: with `reported_at` once they reported it. */
export function withReportedAt<T extends Job>(job: T): T {
  const at = myReportedAt(job.id);
  return at ? { ...job, reported_at: at } : job;
}

/** `POST /v1/jobs/{id}/reports`: a new report reopens a closed group, like the real API. */
export function handleCreateReport(id: string, body: CreateBody): ReportFiled {
  requireJob(id);
  const current = load();
  // One report per user per job, as the API's unique index says.
  if (myReportedAt(id)) throw new ApiError(409, "already_reported", "You already reported this job.");
  const hidden = HIDING_PROBLEMS.includes(body.problem);
  const outcomes = { ...current.outcomes };
  Reflect.deleteProperty(outcomes, id);
  save({
    reports: [...current.reports, { jobId: id, problem: body.problem, at: new Date().toISOString(), mine: true }],
    hidden: hidden && !current.hidden.includes(id) ? [...current.hidden, id] : current.hidden,
    outcomes,
  });
  return { id: crypto.randomUUID(), hidden };
}

function mostFrequent(problems: Problem[]): Problem {
  const counts = new Map<Problem, number>();
  for (const problem of problems) counts.set(problem, (counts.get(problem) ?? 0) + 1);
  return [...counts.entries()].sort((a, b) => b[1] - a[1])[0]?.[0] ?? "other";
}

/** The job's published salary as the parser stores it (`job_features.v1`), or null when the posting names none. */
function salaryOf(job: Job): Record<string, unknown> | null {
  const { salary } = job;
  if (!salary) return null;
  return {
    min: salary.min ?? null,
    max: salary.max ?? null,
    currency: salary.currency,
    period: salary.period,
    basis: salary.basis ?? "unknown",
  };
}

/**
 * What the real API puts in `snapshot` (WP01, `internal/reports`): the job as it was read, with its analysis minus the
 * `why` line. `job_now` is the same job today and carries no analysis.
 */
function groupOf(jobId: string, reports: StoredReport[], status: GroupStatus): Group | undefined {
  const record = jobById(jobId);
  if (!record) return undefined;
  const { job } = record;
  const facts = {
    title: job.title,
    company: job.company,
    location: job.location ?? "",
    source: job.source,
    features: { seniority: { value: job.seniority ?? "unknown" }, salary: salaryOf(job) },
    eligibility: {
      countries: [],
      regions: [],
      work_mode: job.work_mode ?? "unknown",
      status: job.eligibility ?? "unknown",
    },
  };
  const a = job.analysis;
  const analysis = a
    ? {
        score: a.score,
        confidence: a.confidence,
        components: a.components ?? [],
        ...(a.skills ? { skills: a.skills } : {}),
      }
    : null;
  return {
    job_id: jobId,
    title: job.title,
    company: job.company,
    problem: mostFrequent(reports.map((r) => r.problem)),
    reports: reports.length,
    first_reported_at: reports.map((r) => r.at).sort((a, b) => a.localeCompare(b))[0] ?? "",
    status,
    snapshot: { ...facts, analysis },
    job_now: { ...facts, status: "open" },
  };
}

/** `GET /v1/admin/reports`: admins only, the oldest first report first. */
export function handleListAdminReports(query: { status?: "open" | "resolved" } | undefined): ReportList {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
  const { reports, outcomes } = load();
  const wantOpen = (query?.status ?? "open") === "open";
  const byJob = new Map<string, StoredReport[]>();
  for (const report of reports) byJob.set(report.jobId, [...(byJob.get(report.jobId) ?? []), report]);
  const groups = [...byJob.entries()]
    // eslint-disable-next-line security/detect-object-injection -- the key is a job id read from the stand-in's own list.
    .map(([jobId, list]) => groupOf(jobId, list, outcomes[jobId] ?? "open"))
    .filter((group): group is Group => group !== undefined && (group.status === "open") === wantOpen)
    .sort((a, b) => a.first_reported_at.localeCompare(b.first_reported_at));
  return { groups, rules_url: MOCK_RULES_URL };
}

/** `POST /v1/admin/reports/{job_id}/resolve`: 404 when the job has no open reports. */
export function handleResolveReports(jobId: string, body: ResolveBody): undefined {
  if (getMockRole() !== "admin") throw new ApiError(403, "forbidden", "Admins only.");
  const current = load();
  const open = current.reports.some((r) => r.jobId === jobId) && !(jobId in current.outcomes);
  if (!open) throw new ApiError(404, "not_found", "No open reports on this job.");
  save({ ...current, outcomes: { ...current.outcomes, [jobId]: body.outcome } });
  return undefined;
}

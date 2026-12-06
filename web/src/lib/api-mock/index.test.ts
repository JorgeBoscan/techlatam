import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  clearMockRouteFailure,
  MOCK_WAITLIST_POSITION,
  mockTransport,
  resetMockState,
  setMockLatencyMs,
  setMockRole,
  setMockRouteFailure,
} from "@/lib/api-mock";
import {
  ADVERSARIAL_TEXT_JOB_ID,
  at,
  jobRecords,
  LONG_TITLE_JOB_ID,
  NO_SUMMARY_NO_ANALYSIS_JOB_ID,
} from "@/lib/api-mock/fixtures/jobs";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("the stand-in's seeded sessions (T027)", () => {
  it("serves a user session by default and an admin session after switching", async () => {
    const user = (await mockTransport.request("/v1/me", "get")) as { role: string };
    expect(user.role).toBe("user");

    setMockRole("admin");
    const admin = (await mockTransport.request("/v1/me", "get")) as { role: string };
    expect(admin.role).toBe("admin");
  });
});

describe("state persists within a session (T027)", () => {
  it("persists a status change, a created token and a revocation", async () => {
    const jobId = at(jobRecords, 20).job.id;
    await mockTransport.request("/v1/jobs/{id}/status", "patch", {
      params: { path: { id: jobId } },
      body: { status: "interview" },
    });
    const afterStatus = (await mockTransport.request("/v1/jobs/{id}/status", "patch", {
      params: { path: { id: jobId } },
      body: { status: "interview" },
    })) as { status: string };
    expect(afterStatus.status).toBe("interview");

    const created = (await mockTransport.request("/v1/me/tokens", "post", { body: { name: "New token" } })) as {
      id: string;
      token: string;
    };
    const afterCreate = (await mockTransport.request("/v1/me/tokens", "get")) as { tokens: { id: string }[] };
    expect(afterCreate.tokens.some((t) => t.id === created.id)).toBe(true);
    expect(afterCreate.tokens.every((t) => !("token" in t))).toBe(true);

    await mockTransport.request("/v1/me/tokens/{id}", "delete", { params: { path: { id: created.id } } });
    const afterRevoke = (await mockTransport.request("/v1/me/tokens", "get")) as { tokens: { id: string }[] };
    expect(afterRevoke.tokens.some((t) => t.id === created.id)).toBe(false);
  });
});

describe("a status change survives a full page navigation (WP23/T086, FR-039's precondition)", () => {
  afterEach(() => {
    window.sessionStorage.clear();
  });

  /**
   * Every in-app navigation in this repo is a plain `<a href>` (no
   * `next/link` anywhere in `src/`), so `world` — the module-level state
   * both `mockTransport` request above and `resetMockState` above operate
   * on — is re-created from scratch on the next page's own module load,
   * not merely re-rendered. A single process-wide `world` cannot model
   * that; `vi.resetModules()` plus a dynamic re-`import()`, the same
   * technique `role.test.ts` uses for `role.ts`'s own per-load seed, is
   * what actually exercises "the next page's fresh module instance" here.
   */
  it("is visible to a freshly-loaded module instance, not just within the current one", async () => {
    vi.resetModules();
    const firstLoad = await import("@/lib/api-mock");
    firstLoad.resetMockState();
    const jobId = at(jobRecords, 9).job.id;
    await firstLoad.mockTransport.request("/v1/jobs/{id}/status", "patch", {
      params: { path: { id: jobId } },
      body: { status: "interview" },
    });

    // The next page's load: a genuinely new module instance, deliberately
    // NOT calling resetMockState (a real page navigation never does).
    vi.resetModules();
    const secondLoad = await import("@/lib/api-mock");
    const afterNavigation = (await secondLoad.mockTransport.request("/v1/jobs/{id}", "get", {
      params: { path: { id: jobId } },
    })) as { id: string };
    expect(afterNavigation.id).toBe(jobId);

    const { getMockJobStatuses } = await import("@/lib/api-mock/store");
    // eslint-disable-next-line security/detect-object-injection -- `jobId` is this test's own fixture id (`at(jobRecords, 9).job.id`), never external input.
    expect(getMockJobStatuses()[jobId]).toBe("interview");
  });
});

describe("configurable latency (T027)", () => {
  it("delays a response by the configured amount, and zero means no delay", async () => {
    setMockLatencyMs(0);
    const fast0 = Date.now();
    await mockTransport.request("/v1/me", "get");
    expect(Date.now() - fast0).toBeLessThan(50);

    setMockLatencyMs(40);
    const start = Date.now();
    await mockTransport.request("/v1/me", "get");
    expect(Date.now() - start).toBeGreaterThanOrEqual(35);
  });
});

describe("the per-route failure switch (T027)", () => {
  it("makes a route fail until cleared", async () => {
    setMockRouteFailure("GET /v1/me", { status: 503, code: "paused", message: "Paused for maintenance." });
    await expect(mockTransport.request("/v1/me", "get")).rejects.toMatchObject({ status: 503, code: "paused" });

    clearMockRouteFailure("GET /v1/me");
    await expect(mockTransport.request("/v1/me", "get")).resolves.toBeDefined();
  });

  it("404s a job detail request for an id that does not exist (deleted upstream)", async () => {
    await expect(
      mockTransport.request("/v1/jobs/{id}", "get", { params: { path: { id: "missing" } } }),
    ).rejects.toMatchObject({
      status: 404,
    });
  });
});

describe("job fixtures (T028)", () => {
  it("every why names the role family by its label, never its key (DevOps / SRE, not devops_sre)", () => {
    const whys = jobRecords.flatMap((record) => (record.job.analysis === undefined ? [] : [record.job.analysis.why]));
    expect(whys.some((why) => why.includes("DevOps / SRE"))).toBe(true);
    for (const why of whys) expect(why).not.toMatch(/devops_sre|Matches [a-z]/);
  });

  it("every analysis.score is an integer from 0 to 100, as the contract says (a 0 to 1 value fails)", () => {
    const scores = jobRecords.flatMap((record) =>
      record.job.analysis === undefined ? [] : [record.job.analysis.score],
    );
    expect(scores.length).toBeGreaterThan(0);
    expect(scores.every((score) => Number.isInteger(score) && score >= 0 && score <= 100)).toBe(true);
    // A fraction would pass the line above only as 0 or 1; a real 0 to 100 scale reaches well past 1.
    expect(Math.max(...scores)).toBeGreaterThan(50);
  });

  it("carries the adversarial-text job as data, never as markup or an instruction the system would follow", async () => {
    const job = (await mockTransport.request("/v1/jobs/{id}", "get", {
      params: { path: { id: ADVERSARIAL_TEXT_JOB_ID } },
    })) as { title: string; summary?: string };
    expect(job.title).toContain("<script>");
    expect(job.summary).toContain("Ignore all previous instructions");
  });

  it("carries a 300-character title fixture", async () => {
    const job = (await mockTransport.request("/v1/jobs/{id}", "get", {
      params: { path: { id: LONG_TITLE_JOB_ID } },
    })) as { title: string };
    expect(job.title).toHaveLength(300);
  });

  it("carries a fixture with neither summary nor analysis set", async () => {
    const job = (await mockTransport.request("/v1/jobs/{id}", "get", {
      params: { path: { id: NO_SUMMARY_NO_ANALYSIS_JOB_ID } },
    })) as Record<string, unknown>;
    expect("summary" in job).toBe(false);
    expect("analysis" in job).toBe(false);
  });

  it("has at least three pages with a terminating cursor", async () => {
    const page1 = (await mockTransport.request("/v1/jobs", "get", { params: { query: {} } })) as {
      jobs: unknown[];
      next_cursor: string | null;
    };
    expect(page1.next_cursor).toBeTruthy();
    if (!page1.next_cursor) throw new Error("expected page1 to have a next cursor");

    const page2 = (await mockTransport.request("/v1/jobs", "get", {
      params: { query: { cursor: page1.next_cursor } },
    })) as { jobs: unknown[]; next_cursor: string | null };
    expect(page2.next_cursor).toBeTruthy();
    if (!page2.next_cursor) throw new Error("expected page2 to have a next cursor");

    const page3 = (await mockTransport.request("/v1/jobs", "get", {
      params: { query: { cursor: page2.next_cursor } },
    })) as { jobs: unknown[]; next_cursor: string | null };
    expect(page3.next_cursor).toBeNull();
    expect(page1.jobs.length + page2.jobs.length + page3.jobs.length).toBe(jobRecords.length - 1); // the seeded discarded job is not in the feed
  });

  it("returns something for every filter value the UI offers, and nothing for the reserved empty combination", async () => {
    const byMode = (await mockTransport.request("/v1/jobs", "get", {
      params: { query: { work_mode: ["on_site"] } },
    })) as { jobs: unknown[] };
    expect(byMode.jobs.length).toBeGreaterThan(0);

    const empty = (await mockTransport.request("/v1/jobs", "get", {
      params: { query: { role_family: ["design"], seniority: ["staff"] } },
    })) as { jobs: unknown[] };
    expect(empty.jobs).toHaveLength(0);
  });
});

describe("the stand-in's waitlist place (WP16)", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    window.localStorage.clear();
  });

  it("gives a waitlisted account its place and never gives one to an active account", async () => {
    interface Me {
      status: string;
      waitlist_position?: number;
    }
    const active = (await mockTransport.request("/v1/me", "get")) as Me;
    expect(active.status).toBe("active");
    expect("waitlist_position" in active).toBe(false);

    vi.stubEnv("NEXT_PUBLIC_E2E_MOCK_BUILD", "1");
    window.localStorage.setItem("tl.e2eWaitlisted", "1");
    const waitlisted = (await mockTransport.request("/v1/me", "get")) as Me;
    expect(waitlisted.status).toBe("waitlist");
    expect(waitlisted.waitlist_position).toBe(MOCK_WAITLIST_POSITION);
  });

  it("answers the list with total, tab counts, updated_at and country, and drops discarded jobs and unsalaried ones on request", async () => {
    const first = (await mockTransport.request("/v1/jobs", "get", {})) as {
      total: number;
      counts: { new: number; saved: number; all: number };
      updated_at: string;
      country: string;
    };
    expect(first.total).toBe(first.counts.all);
    expect(first.counts.new + first.counts.saved).toBeLessThanOrEqual(first.counts.all);
    expect(first.updated_at).toBeTruthy();
    expect(first.country).toBe("CO"); // the user's own country, as the API returns it

    await mockTransport.request("/v1/me/preferences", "put", { body: { include_no_salary: false } });
    const salaried = (await mockTransport.request("/v1/jobs", "get", {})) as { total: number };
    expect(salaried.total).toBeLessThan(first.total);
  });
});

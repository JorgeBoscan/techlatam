import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  clearMockRouteFailure,
  MOCK_WAITLIST_POSITION,
  mockTransport,
  resetMockState,
  setMockLatencyMs,
  setMockRole,
  setMockRouteFailure,
  simulateMockSetProfile,
} from "@/lib/api-mock";
import {
  ADVERSARIAL_TEXT_JOB_ID,
  at,
  EUR_SALARY_JOB_ID,
  jobRecords,
  LONG_TITLE_JOB_ID,
  NO_SUMMARY_NO_ANALYSIS_JOB_ID,
} from "@/lib/api-mock/fixtures/jobs";
import { missingPointers, REQUIRED_POINTERS } from "@/lib/api-mock/profile-rules";
import { canonicalWorkMode } from "@/lib/api-mock/work-mode";

import setProfileSchema from "../../../../schemas/mcp/set_profile.input.json";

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
      params: { query: { work_mode: ["onsite"] } },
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

interface Onboarding {
  has_profile: boolean;
  has_preferences: boolean;
  profile_source: string | null;
  profile_complete: boolean;
}
const COMPLETE_BODY = {
  schema: "profile.v1",
  target_titles: ["Backend Engineer"],
  skills: [{ name: "Go" }],
  languages: [{ code: "en", level: "B2" }],
  location: { country: "CL" },
  work_modes: ["remote"],
};
const onboarding = async (): Promise<Onboarding> =>
  ((await mockTransport.request("/v1/me", "get")) as { onboarding: Onboarding }).onboarding;
const putProfile = (body: object, source?: "paste") =>
  mockTransport.request("/v1/me/profile", "put", {
    body: body as never,
    ...(source ? { params: { query: { source } } } : {}),
  });

describe("the required profile set and the profile source (v0-36)", () => {
  it("reads the required list from the schema file, never from a copy", () => {
    // the generated copy (scripts/write-required-profile.ts) must equal the schema keyword: fails on any drift
    expect(REQUIRED_POINTERS).toEqual(setProfileSchema["x-required-profile"]);
    expect(REQUIRED_POINTERS.length).toBeGreaterThan(0);
    expect(missingPointers({ schema: "profile.v1" } as never)).toEqual(REQUIRED_POINTERS);
  });

  it("reports source and completeness: seeded user, blank admin, form, paste", async () => {
    expect(await onboarding()).toMatchObject({ profile_source: "form", profile_complete: true });

    setMockRole("admin");
    expect(await onboarding()).toMatchObject({ has_profile: false, profile_source: null, profile_complete: false });

    await putProfile({ schema: "profile.v1", target_titles: ["Dev"], skills: [{ name: "Go" }] });
    expect(await onboarding()).toMatchObject({ profile_source: "form", profile_complete: false });
  });

  it("source=paste refuses an incomplete result with 422 naming every missing pointer, and stores nothing", async () => {
    setMockRole("admin");
    const refused = await putProfile(
      { schema: "profile.v1", target_titles: ["Dev"], skills: [{ name: "Go" }] },
      "paste",
    ).catch((e: unknown) => e as { status: number; code: string; body: { error: { fields: string[] } } });
    expect(refused).toMatchObject({ status: 422, code: "invalid_profile" });
    expect((refused as { body: { error: { fields: string[] } } }).body.error.fields).toEqual([
      "/location/country",
      "/work_modes",
      "/languages",
    ]);
    expect((await onboarding()).has_profile).toBe(false);

    await putProfile(
      {
        schema: "profile.v1",
        target_titles: ["Dev"],
        skills: [{ name: "Go" }],
        languages: [{ code: "en", level: "B2" }],
        location: { country: "CL" },
        work_modes: ["remote"],
      },
      "paste",
    );
    expect(await onboarding()).toMatchObject({ profile_source: "paste", profile_complete: true });
  });

  it("a paste without preferences keeps the stored ones, like set_profile", async () => {
    await putProfile(
      {
        schema: "profile.v1",
        target_titles: ["Dev"],
        skills: [{ name: "Go" }],
        languages: [{ code: "en", level: "B2" }],
      },
      "paste",
    );
    const stored = (await mockTransport.request("/v1/me/profile", "get")) as { location?: { country?: string } };
    expect(stored.location?.country).toBe("CO");
  });

  it("a save without source keeps the stored source; step 1 sends form explicitly", async () => {
    setMockRole("admin");
    simulateMockSetProfile();
    await putProfile({ ...COMPLETE_BODY, target_titles: ["Dev"] });
    expect(await onboarding()).toMatchObject({ profile_source: "mcp" });
    await mockTransport.request("/v1/me/profile", "put", {
      body: COMPLETE_BODY as never,
      params: { query: { source: "form" } },
    });
    expect(await onboarding()).toMatchObject({ profile_source: "form" });
  });

  it("the e2e hook simulates an assistant's set_profile: complete, source mcp", async () => {
    setMockRole("admin");
    simulateMockSetProfile();
    expect(await onboarding()).toMatchObject({ has_profile: true, profile_source: "mcp", profile_complete: true });
  });
});

describe("the mock seeds, the complete-never-incomplete rule and canonical work modes (v0-36)", () => {
  afterEach(() => {
    window.sessionStorage.clear();
  });

  it("the profile-saved seed is step 1 only: titles, skills and languages, no location, no work modes", async () => {
    window.sessionStorage.setItem("tl.mockProfileSaved.admin", "1");
    resetMockState();
    setMockRole("admin");
    expect(await onboarding()).toMatchObject({ has_profile: true, has_preferences: false, profile_complete: false });
    const stored = (await mockTransport.request("/v1/me/profile", "get")) as Record<string, unknown>;
    expect(stored).toHaveProperty("target_titles");
    expect(stored).toHaveProperty("skills");
    expect(stored).toHaveProperty("languages");
    expect(stored).not.toHaveProperty("location");
    expect(stored).not.toHaveProperty("work_modes");
  });

  it("the profile-complete seed is a finished onboarding", async () => {
    window.sessionStorage.setItem("tl.mockProfileComplete.admin", "1");
    resetMockState();
    setMockRole("admin");
    expect(await onboarding()).toMatchObject({ has_preferences: true, profile_source: "form", profile_complete: true });
  });

  it("refuses a write that would turn a complete profile into an incomplete one, from any path, and stores nothing", async () => {
    const refusals = [
      () => putProfile({ ...COMPLETE_BODY, skills: [] }),
      () => putProfile({ ...COMPLETE_BODY, location: {} }),
      () => mockTransport.request("/v1/me/preferences", "put", { body: { work_modes: [] } }),
    ];
    for (const attempt of refusals) {
      const refused = (await attempt().catch((e: unknown) => e)) as {
        status?: number;
        body?: { error: { fields: string[] } };
      };
      expect(refused.status).toBe(422);
      expect(refused.body?.error.fields.length).toBeGreaterThan(0);
    }
    expect(await onboarding()).toMatchObject({ profile_complete: true });
    const stored = (await mockTransport.request("/v1/me/profile", "get")) as {
      skills: unknown[];
      work_modes: string[];
    };
    expect(stored.skills.length).toBeGreaterThan(0);
    expect(stored.work_modes.length).toBeGreaterThan(0);
  });

  it("still lets an incomplete profile save its halves (onboarding steps 1 and 2)", async () => {
    window.sessionStorage.setItem("tl.mockProfileSaved.admin", "1");
    resetMockState();
    setMockRole("admin");
    await mockTransport.request("/v1/me/preferences", "put", { body: { country: "CL" } });
    expect(await onboarding()).toMatchObject({ profile_complete: false });
    await mockTransport.request("/v1/me/preferences", "put", { body: { work_modes: ["Remote"] } });
    expect(await onboarding()).toMatchObject({ profile_complete: true });
  });

  it("stores work modes canonical on every write path", async () => {
    expect(canonicalWorkMode("On Site")).toBe("onsite");
    expect(canonicalWorkMode("on_site")).toBe("onsite");
    expect(canonicalWorkMode("ON-SITE")).toBe("onsite");
    expect(canonicalWorkMode(" Hy brid ")).toBe("hybrid");
    expect(canonicalWorkMode("REMOTE")).toBe("remote");
    expect(canonicalWorkMode("Part Time")).toBe("part time");
    // Only space, hyphen and underscore are ignored, as on the server: a tab is not.
    expect(canonicalWorkMode("on\tsite")).toBe("on\tsite");

    await putProfile({ ...COMPLETE_BODY, work_modes: ["ON_SITE", "on-site", "Remote"] });
    const afterProfile = (await mockTransport.request("/v1/me/profile", "get")) as { work_modes: string[] };
    expect(afterProfile.work_modes).toEqual(["onsite", "remote"]);

    const saved = (await mockTransport.request("/v1/me/preferences", "put", {
      body: { work_modes: ["on site", "HYBRID"] },
    })) as { work_modes: string[] };
    expect(saved.work_modes).toEqual(["onsite", "hybrid"]);
    const afterPrefs = (await mockTransport.request("/v1/me/profile", "get")) as { work_modes: string[] };
    expect(afterPrefs.work_modes).toEqual(["onsite", "hybrid"]);
  });
});

describe("the admin sources routes", () => {
  const rerun = (source: string) =>
    mockTransport.request("/v1/admin/sources/{source}/rerun", "post", { params: { path: { source } } });

  it("lists four sources for an admin and answers a user session with 403", async () => {
    setMockRole("admin");
    const list = (await mockTransport.request("/v1/admin/sources", "get")) as { sources: { source: string }[] };
    expect(list.sources.map((s) => s.source)).toEqual(["ashby", "getonbrd", "greenhouse", "lever"]);
    setMockRole("user");
    await expect(mockTransport.request("/v1/admin/sources", "get")).rejects.toMatchObject({ status: 403 });
  });

  it("a re-run is a 202 that starts the wait; a second one is a 409 cooldown with the time; an unknown source is a 404", async () => {
    setMockRole("admin");
    await expect(rerun("lever")).resolves.toMatchObject({ source: "lever" });
    await expect(rerun("lever")).rejects.toMatchObject({ status: 409, body: { reason: "cooldown" } });
    await expect(rerun("ashby")).rejects.toMatchObject({ status: 409, body: { reason: "cooldown" } });
    await expect(rerun("nope")).rejects.toMatchObject({ status: 404 });
  });

  it("tl.e2eRerunFail makes the next re-run a 503", async () => {
    vi.stubEnv("NEXT_PUBLIC_E2E_MOCK_BUILD", "1");
    window.localStorage.setItem("tl.e2eRerunFail", "1");
    setMockRole("admin");
    try {
      await expect(rerun("lever")).rejects.toMatchObject({ status: 503 });
    } finally {
      window.localStorage.removeItem("tl.e2eRerunFail");
      vi.unstubAllEnvs();
    }
  });
});

describe("min_salary is yearly USD and getJob converts (v1-59)", () => {
  interface Listed {
    total: number;
    jobs: { id: string; salary?: { min?: number } }[];
  }
  interface Detail {
    salary?: { converted?: { currency: string; min?: number; max?: number; rate_date: string } | null };
  }
  const list = (min_salary: number) =>
    mockTransport.request("/v1/jobs", "get", { params: { query: { min_salary, limit: 100 } } }) as Promise<Listed>;
  const detail = (id: string) =>
    mockTransport.request("/v1/jobs/{id}", "get", { params: { path: { id } } }) as Promise<Detail>;

  it("filters on 12 times the fixtures' monthly figure", async () => {
    const all = await list(1);
    // 36,000 a year is 3,000 a month: some fixtures pass, some do not (read as monthly it would leave none).
    const some = await list(36000);
    expect(some.total).toBeGreaterThan(0);
    expect(some.total).toBeLessThan(all.total);
    // A job that publishes no salary is kept under min_salary (the contract); one that does must reach it.
    for (const job of some.jobs) {
      if (job.salary) expect((job.salary.min ?? 0) * 12).toBeGreaterThanOrEqual(36000);
    }
  });

  it("has_salary drops the jobs that publish no salary; min_salary alone keeps them", async () => {
    const all = (await mockTransport.request("/v1/jobs", "get", {
      params: { query: { limit: 100 } },
    })) as Listed;
    const unknown = all.jobs.filter((job) => !job.salary).length;
    expect(unknown).toBeGreaterThan(0);

    const kept = await list(1);
    expect(kept.jobs.filter((job) => !job.salary)).toHaveLength(unknown);

    const only = (await mockTransport.request("/v1/jobs", "get", {
      params: { query: { has_salary: true, limit: 100 } },
    })) as Listed;
    expect(only.total).toBe(all.total - unknown);
    expect(only.jobs.every((job) => job.salary)).toBe(true);
  });

  it("has_salary keeps a minimum-only or maximum-only salary and drops one with no amount, as the API does", async () => {
    const [none, currencyOnly, minOnly, maxOnly] = jobRecords.filter((record) => !record.job.salary);
    if (!none || !currencyOnly || !minOnly || !maxOnly) throw new Error("fixtures: need four jobs with no salary");
    const base = { currency: "USD", period: "month" } as const;
    currencyOnly.job.salary = { ...base };
    minOnly.job.salary = { ...base, min: 1000 };
    maxOnly.job.salary = { ...base, max: 2000, min: null };
    try {
      const only = (await mockTransport.request("/v1/jobs", "get", {
        params: { query: { has_salary: true, limit: 100 } },
      })) as Listed;
      const ids = only.jobs.map((job) => job.id);
      expect(ids).toContain(minOnly.job.id);
      expect(ids).toContain(maxOnly.job.id);
      expect(ids).not.toContain(currencyOnly.job.id);
      expect(ids).not.toContain(none.job.id);
      // "Show jobs without a salary" off hides the same jobs, by the same rule.
      await mockTransport.request("/v1/me/preferences", "put", { body: { include_no_salary: false } });
      const shown = (await mockTransport.request("/v1/jobs", "get", { params: { query: { limit: 100 } } })) as Listed;
      expect(shown.jobs.map((job) => job.id)).not.toContain(currencyOnly.job.id);
      expect(shown.jobs.map((job) => job.id)).toContain(minOnly.job.id);
    } finally {
      for (const record of [currencyOnly, minOnly, maxOnly]) delete record.job.salary;
    }
  });

  it("returns salary.converted on getJob only when the job's currency differs from the profile minimum's", async () => {
    const eur = await detail(EUR_SALARY_JOB_ID); // the profile minimum is in USD
    expect(eur.salary?.converted).toMatchObject({ currency: "USD", rate_date: "2026-12-22" });
    expect(eur.salary?.converted?.min).toBeGreaterThan(0);

    const same = await detail(jobRecords[9]?.job.id ?? "");
    expect(same.salary?.converted ?? null).toBeNull();

    await mockTransport.request("/v1/me/preferences", "put", {
      body: { min_salary: { amount: 15000, currency: "BRL" } },
    });
    expect((await detail(jobRecords[9]?.job.id ?? "")).salary?.converted).toMatchObject({ currency: "BRL" });
  });

  it("never puts converted on a list item", async () => {
    const listed = await list(1);
    expect(JSON.stringify(listed.jobs)).not.toContain("converted");
  });
});

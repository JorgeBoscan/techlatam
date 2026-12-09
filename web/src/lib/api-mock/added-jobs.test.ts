process.env.NEXT_PUBLIC_API_MOCK = "1";

import { beforeEach, describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api-client";
import { mockTransport, resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

const GOOD = { url: "https://example.org/jobs/42", company: "Acme", title: "Backend Engineer" };

function add(body: Record<string, string>): Promise<unknown> {
  return mockTransport.request("/v1/me/added-jobs", "post", { body: body as typeof GOOD });
}

async function failure(body: Record<string, string>): Promise<ApiError> {
  try {
    await add(body);
  } catch (error) {
    if (error instanceof ApiError) return error;
    throw error;
  }
  throw new Error("expected the add to fail");
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  window.localStorage.clear();
});

describe("POST /v1/me/added-jobs (stand-in)", () => {
  it("stores a user_added job with its source and shows it in the user's New list, first", async () => {
    const job = (await add({ ...GOOD, location: "Chile", notes: "Referred by Ana" })) as {
      id: string;
      source: { name: string; type: string; attribution: string; url: string };
    };
    expect(job.source).toMatchObject({ name: "example.org", type: "user_added", attribution: "Added by you" });

    const list = await mockTransport.request("/v1/jobs", "get", { params: { query: { status: "new" } } });
    expect(list.jobs[0]?.id).toBe(job.id);
    expect(list.counts?.new).toBeGreaterThan(0);
    const detail = await mockTransport.request("/v1/jobs/{id}", "get", { params: { path: { id: job.id } } });
    expect(detail.company).toBe("Acme");
  });

  it("answers 400 with the field's code and pointer, never the value", async () => {
    const cases: [Record<string, string>, string, string][] = [
      [{ ...GOOD, url: "http://example.org/x" }, "invalid_url", "/url"],
      [{ ...GOOD, url: "https://192.168.0.1/x" }, "invalid_url", "/url"],
      [{ ...GOOD, url: "https://localhost/x" }, "invalid_url", "/url"],
      [{ ...GOOD, company: "  " }, "required", "/company"],
      [{ ...GOOD, title: "" }, "required", "/title"],
      [{ ...GOOD, notes: "x".repeat(2001) }, "too_long", "/notes"],
    ];
    for (const [body, code, pointer] of cases) {
      const error = await failure(body);
      expect(error.status).toBe(400);
      expect(error.code).toBe(code);
      expect(error.body).toMatchObject({ error: { code, fields: [pointer] } });
      expect(JSON.stringify(error.body)).not.toContain("example.org");
    }
    const list = await mockTransport.request("/v1/me/added-jobs/usage", "get");
    expect(list.total).toBe(0);
  });

  it("counts the day: 10 a day for a user, then 429 daily_limit_reached with next_allowed_at; the usage says so", async () => {
    for (let i = 0; i < 10; i += 1) await add({ ...GOOD, title: `Job ${String(i)}` });
    expect(await mockTransport.request("/v1/me/added-jobs/usage", "get")).toEqual({
      today: 10,
      total: 10,
      daily_limit: 10,
      total_limit: 200,
    });
    const error = await failure(GOOD);
    expect(error.status).toBe(429);
    expect(error.code).toBe("daily_limit_reached");
    expect(error.body).toMatchObject({ error: { code: "daily_limit_reached" } });
    const next = (error.body as { error: { next_allowed_at: string } }).error.next_allowed_at;
    expect(next).toMatch(/T00:00:00\.000Z$/);
  });

  it("answers total_limit_reached, with no next_allowed_at, after 200 jobs across days", async () => {
    const day = "2026-01-01T00:00:00.000Z";
    const old = Array.from({ length: 200 }, (_, i) => ({
      createdAt: day,
      job: { id: `00000000-0000-4000-9000-${String(i).padStart(12, "0")}`, title: "t", company: "c", source: {} },
    }));
    window.sessionStorage.setItem("tl.mockAddedJobs.user", JSON.stringify(old));
    const error = await failure(GOOD);
    expect(error.status).toBe(429);
    expect(error.code).toBe("total_limit_reached");
    expect((error.body as { error: object }).error).not.toHaveProperty("next_allowed_at");
  });

  it("gives an admin no limit: null limits, and the 11th add succeeds", async () => {
    setMockRole("admin");
    for (let i = 0; i < 11; i += 1) await add(GOOD);
    const usage = await mockTransport.request("/v1/me/added-jobs/usage", "get");
    expect(usage).toEqual({ today: 11, total: 11, daily_limit: null, total_limit: null });
  });

  it("keeps each role's added jobs apart", async () => {
    await add(GOOD);
    setMockRole("admin");
    expect((await mockTransport.request("/v1/me/added-jobs/usage", "get")).total).toBe(0);
  });

  it("e2e switches: tl.e2eAddedToday seeds the day's count, tl.e2eAddJobFail fails the next add once with 500", async () => {
    process.env.NEXT_PUBLIC_E2E_MOCK_BUILD = "1";
    try {
      window.localStorage.setItem("tl.e2eAddedToday", "10");
      expect((await mockTransport.request("/v1/me/added-jobs/usage", "get")).today).toBe(10);
      window.localStorage.setItem("tl.e2eAddedToday", "0");
      window.localStorage.setItem("tl.e2eAddJobFail", "1");
      expect((await failure(GOOD)).status).toBe(500);
      await expect(add(GOOD)).resolves.toBeTruthy();
    } finally {
      delete process.env.NEXT_PUBLIC_E2E_MOCK_BUILD;
    }
  });
});

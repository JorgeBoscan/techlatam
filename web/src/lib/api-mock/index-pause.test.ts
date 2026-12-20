import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { beforeEach, describe, expect, it, vi } from "vitest";

import { mockTransport, resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { PAUSED_ALLOWED } from "@/lib/api-mock/index-pause";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

/** The server's list, written out again (internal/auth/middleware.go `pausedAllowed`): the mock's must equal it. */
const SERVER_PAUSED_ALLOWED = [
  "GET /v1/me",
  "DELETE /v1/me",
  "GET /v1/me/settings",
  "PATCH /v1/me/settings",
  "GET /v1/me/export",
  "GET /v1/me/consents",
  "GET /v1/ai-run",
  "GET /v1/tailor",
  "POST /v1/ai-run/consent",
  "DELETE /v1/ai-run/consent",
  "POST /v1/tailor/consent",
  "DELETE /v1/tailor/consent",
  "GET /v1/cv-statistics/consent",
  "POST /v1/cv-statistics/consent",
  "DELETE /v1/cv-statistics/consent",
  "POST /v1/me/pause",
  "POST /v1/me/resume",
];

/** The keys of `pausedAllowed` in the Go middleware, read from disk (read-only), so a server-only change fails here. */
function serverPausedAllowed(): string[] {
  const source = readFileSync(resolve(process.cwd(), "../internal/auth/middleware.go"), "utf8");
  const consts = new Map(
    [...source.matchAll(/const (\w+) = "([^"]+)"/g)].map(([, name = "", value = ""]) => [name, value]),
  );
  const body = source.split("var pausedAllowed = map[string]bool{")[1]?.split("\n}")[0] ?? "";
  return body
    .split("\n")
    .map((line) => line.trim().split(":")[0] ?? "")
    .filter((key) => key !== "")
    .map((key) => (key.startsWith('"') ? key.slice(1, -1) : (consts.get(key) ?? `unresolved ${key}`)));
}

const get = (path: string): Promise<unknown> => mockTransport.request(path as never, "get" as never, undefined);
const post = (path: string): Promise<unknown> => mockTransport.request(path as never, "post" as never, undefined);

describe("the stand-in's paused account (F21)", () => {
  it("allows exactly the routes the server allows", () => {
    expect(new Set(PAUSED_ALLOWED)).toStrictEqual(new Set(SERVER_PAUSED_ALLOWED));
  });

  it("equals the keys of pausedAllowed in internal/auth/middleware.go", () => {
    const server = serverPausedAllowed();
    expect(server).toHaveLength(SERVER_PAUSED_ALLOWED.length);
    expect(new Set(PAUSED_ALLOWED)).toStrictEqual(new Set(server));
  });

  it("pauses, refuses the feed with 403 account_inactive, still serves the export, and resumes", async () => {
    expect(await post("/v1/me/pause")).toStrictEqual({ status: "paused" });
    expect(await post("/v1/me/pause")).toStrictEqual({ status: "paused" }); // idempotent
    await expect(get("/v1/jobs")).rejects.toMatchObject({ status: 403, code: "account_inactive" });
    await expect(get("/v1/me/profile")).rejects.toMatchObject({ status: 403, code: "account_inactive" });
    await expect(get("/v1/me/export")).resolves.toHaveProperty("exported_at");
    await expect(get("/v1/me")).resolves.toMatchObject({ status: "paused" });
    expect(await post("/v1/me/resume")).toStrictEqual({ status: "active" });
    await expect(get("/v1/jobs")).resolves.toHaveProperty("jobs");
    await expect(get("/v1/me")).resolves.toMatchObject({ status: "active" });
  });

  it("lets a paused account read, grant and withdraw the CV statistics consent", async () => {
    await post("/v1/me/pause");
    await expect(get("/v1/cv-statistics/consent")).resolves.toMatchObject({ granted: false });
    await expect(post("/v1/cv-statistics/consent")).resolves.toBeUndefined();
    await expect(get("/v1/cv-statistics/consent")).resolves.toMatchObject({ granted: true });
    await expect(
      mockTransport.request("/v1/cv-statistics/consent" as never, "delete" as never, undefined),
    ).resolves.toBe(undefined);
    await expect(get("/v1/cv-statistics/consent")).resolves.toMatchObject({ granted: false });
  });

  it("refuses the admin routes for a paused admin", async () => {
    setMockRole("admin");
    await post("/v1/me/pause");
    await expect(get("/v1/admin/metrics")).rejects.toMatchObject({ status: 403, code: "account_inactive" });
  });
});

describe("POST /v1/admin/service/resume in the stand-in", () => {
  it("refuses a user session", async () => {
    await expect(post("/v1/admin/service/resume")).rejects.toMatchObject({ status: 403 });
  });

  it("ends an open ceiling trip once", async () => {
    setMockRole("admin");
    localStorage.setItem("tl.e2eCeilingTrip", "1");
    vi.stubEnv("NEXT_PUBLIC_E2E_MOCK_BUILD", "1");
    try {
      const open = (await get("/v1/admin/metrics")) as { pause: { ceiling: unknown } };
      expect(open.pause.ceiling).not.toBeNull();
      expect(await post("/v1/admin/service/resume")).toStrictEqual({ resumed: true });
      expect(await post("/v1/admin/service/resume")).toStrictEqual({ resumed: false });
      expect(await get("/v1/admin/metrics")).toMatchObject({ status: "running", pause: { ceiling: null } });
    } finally {
      vi.unstubAllEnvs();
      localStorage.clear();
    }
  });
});

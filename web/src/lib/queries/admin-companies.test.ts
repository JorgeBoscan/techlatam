process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError, createRealTransport } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import {
  type AdminCompanies,
  checkConflictOf,
  companiesPollDelay,
  exportPendingChanges,
  failureCodeOf,
  fieldErrorsOf,
  useAddCompany,
  useAdminCompanies,
  useCompanyAction,
  useSetSourceEnabled,
} from "./admin-companies";

const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;

function wrapper({ children }: { children: ReactNode }) {
  return createElement(QueryClientProvider, { client: new QueryClient() }, children);
}

beforeEach(() => {
  vi.restoreAllMocks();
  window.sessionStorage.clear();
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("companiesPollDelay", () => {
  const list = (state?: "starting" | "running" | "dropped"): AdminCompanies => ({
    generated_at: "2026-12-18T10:00:00Z",
    cooldown_hours: 6,
    tiles: { active: 1, ats_count: 1, discovered: 0, failing: 0 },
    pending_count: 0,
    companies: [
      {
        name: "A",
        source: "greenhouse",
        board: "a",
        origin: "curated",
        status: "failing",
        pending: false,
        ...(state ? { check: { requested_at: "2026-12-18T09:59:00Z", state } } : {}),
      },
    ],
  });

  it("asks again only while a check is starting or running, backing off 3, 4.5, 6.75, 10 s", () => {
    expect(companiesPollDelay(undefined, 1)).toBe(0);
    expect(companiesPollDelay(list(), 1)).toBe(0);
    expect(companiesPollDelay(list("dropped"), 1)).toBe(0);
    expect(companiesPollDelay(list("starting"), 1)).toBe(3000);
    expect(companiesPollDelay(list("running"), 2)).toBe(4500);
    expect(companiesPollDelay(list("starting"), 3)).toBe(6750);
    expect(companiesPollDelay(list("starting"), 9)).toBe(10_000);
  });
});

describe("the companies list and its writes", () => {
  it("reads GET /v1/admin/companies", async () => {
    const { result } = renderHook(() => useAdminCompanies(true), { wrapper });
    await waitFor(() => {
      expect(result.current.isSuccess).toBe(true);
    });
    expect(result.current.data?.companies.length).toBeGreaterThan(0);
    expect(result.current.data?.tiles.active).toBeGreaterThan(0);
  });

  it("does not ask while disabled", () => {
    const { result } = renderHook(() => useAdminCompanies(false), { wrapper });
    expect(result.current.fetchStatus).toBe("idle");
  });

  it.each([
    ["activate", "/v1/admin/companies/{source}/{board}/activate"],
    ["disable", "/v1/admin/companies/{source}/{board}/disable"],
    ["check", "/v1/admin/companies/{source}/{board}/check"],
  ] as const)("%s calls its route with the raw board id and reads the list again", async (action, route) => {
    const request = vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) => {
      if (path === route) return Promise.resolve({});
      return real(path, ...rest);
    });
    const { result } = renderHook(() => ({ list: useAdminCompanies(true), act: useCompanyAction() }), { wrapper });
    await waitFor(() => {
      expect(result.current.list.isSuccess).toBe(true);
    });
    await act(async () => {
      await result.current.act.mutateAsync({ action, source: "workday", board: "acme.wd5.myworkdayjobs.com/Site" });
    });
    const call = request.mock.calls.find(([path]) => path === route);
    expect(call?.[1]).toBe("post");
    expect(call?.[2]).toEqual({
      params: { path: { source: "workday", board: "acme.wd5.myworkdayjobs.com/Site" } },
    });
    await waitFor(() => {
      expect(request.mock.calls.filter(([path]) => path === "/v1/admin/companies")).toHaveLength(2);
    });
  });

  it("sends a Workday id as one path segment: the slash is %2F on the wire", async () => {
    const fetchMock = vi.fn(() => Promise.resolve(new Response("{}", { status: 200 })));
    vi.stubGlobal("fetch", fetchMock);
    await createRealTransport({ baseUrl: "https://api.example.test" }).request(
      "/v1/admin/companies/{source}/{board}/disable",
      "post",
      { params: { path: { source: "workday", board: "acme.wd5.myworkdayjobs.com/Site" } } },
    );
    const url = (fetchMock.mock.calls as unknown as [string][])[0]?.[0];
    expect(url).toBe("https://api.example.test/v1/admin/companies/workday/acme.wd5.myworkdayjobs.com%2FSite/disable");
  });

  it("add posts name, source and board, and reads the list again", async () => {
    const request = vi.spyOn(apiClient, "request");
    const { result } = renderHook(() => ({ list: useAdminCompanies(true), add: useAddCompany() }), { wrapper });
    await waitFor(() => {
      expect(result.current.list.isSuccess).toBe(true);
    });
    await act(async () => {
      await result.current.add.mutateAsync({ name: "Soylent", source: "lever", board: "soylent" });
    });
    const call = request.mock.calls.find(([path, method]) => path === "/v1/admin/companies" && method === "post");
    expect(call?.[2]).toEqual({ body: { name: "Soylent", source: "lever", board: "soylent" } });
    await waitFor(() => {
      expect(result.current.list.data?.companies.some((c) => c.name === "Soylent")).toBe(true);
    });
  });

  it("the source switch calls PUT …/enabled and reads both lists again", async () => {
    const request = vi.spyOn(apiClient, "request");
    const { result } = renderHook(() => useSetSourceEnabled(), { wrapper });
    await act(async () => {
      await result.current.mutateAsync({ source: "lever", enabled: false });
    });
    const call = request.mock.calls.find(([path]) => path === "/v1/admin/sources/{source}/enabled");
    expect(call?.[1]).toBe("put");
    expect(call?.[2]).toEqual({ params: { path: { source: "lever" } }, body: { enabled: false } });
  });
});

describe("error readers", () => {
  it("failureCodeOf reads the code from either error shape", () => {
    expect(failureCodeOf(new ApiError(422, "multi_match", "m", { error: { code: "multi_match", message: "m" } }))).toBe(
      "multi_match",
    );
    // The body the coordinator described: `error` is the code itself, so the client's own code is `http_422`.
    expect(failureCodeOf(new ApiError(422, "http_422", "Unprocessable", { error: "multi_match" }))).toBe("multi_match");
    expect(failureCodeOf(new Error("x"))).toBeUndefined();
  });

  it("checkConflictOf reads the 409 reason and wait, and nothing else", () => {
    const conflict = new ApiError(409, "http_409", "c", { error: "conflict", reason: "cooldown", next_check_at: "t" });
    expect(checkConflictOf(conflict)).toEqual({ error: "conflict", reason: "cooldown", next_check_at: "t" });
    expect(checkConflictOf(new ApiError(409, "exists", "e", { error: { code: "exists" } }))).toBeUndefined();
    expect(checkConflictOf(new ApiError(503, "x", "x"))).toBeUndefined();
  });

  it("fieldErrorsOf returns the JSON pointers of a 400", () => {
    const error = new ApiError(400, "invalid", "bad", {
      error: { code: "invalid", message: "bad", fields: ["/board"] },
    });
    expect(fieldErrorsOf(error)).toEqual(["/board"]);
    expect(fieldErrorsOf(new ApiError(400, "invalid", "bad"))).toEqual([]);
  });
});

describe("exportPendingChanges", () => {
  it("downloads the YAML as techlatam-pending-<date>.yaml", async () => {
    const created: Blob[] = [];
    vi.stubGlobal("URL", {
      ...URL,
      createObjectURL: vi.fn((blob: Blob) => {
        created.push(blob);
        return "blob:mock";
      }),
      revokeObjectURL: vi.fn(),
    });
    const names: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      names.push(this.download);
    });
    await exportPendingChanges(new Date("2026-12-18T12:00:00Z"));
    expect(names).toEqual(["techlatam-pending-2026-12-18.yaml"]);
    expect(created).toHaveLength(1);
    expect(await created[0]?.text()).toContain("companies");
  });
});

process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";

import { type AdminSources, isBusy, sourcesPollDelay, useAdminMetrics } from "./admin";

function wrapper({ children }: { children: ReactNode }) {
  return createElement(QueryClientProvider, { client: new QueryClient() }, children);
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

describe("useAdminMetrics", () => {
  it("returns the contract's AdminMetrics, with 30 points in each series", async () => {
    const { result } = renderHook(() => useAdminMetrics(true), { wrapper });
    await waitFor(() => {
      expect(result.current.isSuccess).toBe(true);
    });
    expect(result.current.data?.cost_by_day).toHaveLength(30);
    expect(result.current.data?.usage_by_day).toHaveLength(30);
  });

  it("does not ask the API while disabled (a user session never requests it)", () => {
    setMockRole("user");
    const { result } = renderHook(() => useAdminMetrics(false), { wrapper });
    expect(result.current.fetchStatus).toBe("idle");
  });

  it("surfaces a 403 at once instead of retrying", async () => {
    setMockRouteFailure("GET /v1/admin/metrics", { status: 403, code: "forbidden" });
    const { result } = renderHook(() => useAdminMetrics(true), { wrapper });
    await waitFor(() => {
      expect(result.current.isError).toBe(true);
    });
    expect(result.current.failureCount).toBe(1);
  });
});

/** The item at `i`, failing the test when it is missing (the lint rules allow neither `!` nor a cast). */
function nth<T>(items: readonly T[], i: number): T {
  const item = items.at(i);
  if (item === undefined) throw new Error(`no item at ${String(i)}`);
  return item;
}

type Row = AdminSources["sources"][number];

function list(...sources: Partial<Row>[]): AdminSources {
  return {
    generated_at: "2026-12-16T12:00:00Z",
    cooldown_hours: 6,
    sources: sources.map((s, i) => ({ source: `s${String(i)}`, enabled: true, next_rerun_at: null, run: null, ...s })),
  };
}

const unfinished = { source: "s0", enabled: true, jobs: 1, status: "ok", finished_at: null };

describe("sourcesPollDelay (FR-002, NFR-002)", () => {
  it("backs off from 3 s to 10 s while a source is starting or running, never faster than 3 s", () => {
    const starting = list({ rerun: { requested_at: "2026-12-16T11:59:00Z", state: "starting" } });
    expect([1, 2, 3, 4, 5, 50].map((n) => sourcesPollDelay(starting, n))).toEqual([
      3000, 4500, 6750, 10000, 10000, 10000,
    ]);
    expect(sourcesPollDelay(starting, 0)).toBe(3000);
    expect(sourcesPollDelay(list({ run: unfinished }), 1)).toBe(3000); // an unfinished run row is running too
  });

  it("stops (0) when nothing is starting or running, and for no data", () => {
    expect(sourcesPollDelay(undefined, 1)).toBe(0);
    expect(sourcesPollDelay(list({}, { run: { ...unfinished, finished_at: "2026-12-16T11:00:00Z" } }), 1)).toBe(0);
    // Dropped is final; an interrupted run is not running; a disabled source never polls.
    expect(sourcesPollDelay(list({ rerun: { requested_at: "2026-12-16T09:00:00Z", state: "dropped" } }), 1)).toBe(0);
    expect(sourcesPollDelay(list({ run: { ...unfinished, status: "interrupted" } }), 1)).toBe(0);
    expect(sourcesPollDelay(list({ enabled: false, run: unfinished }), 1)).toBe(0);
  });

  it("isBusy is the same rule per row", () => {
    expect(isBusy(nth(list({ rerun: { requested_at: "x", state: "running" } }).sources, 0))).toBe(true);
    expect(isBusy(nth(list({}).sources, 0))).toBe(false);
  });
});

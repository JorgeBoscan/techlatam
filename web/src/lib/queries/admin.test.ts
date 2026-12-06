process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";

import { useAdminMetrics } from "./admin";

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

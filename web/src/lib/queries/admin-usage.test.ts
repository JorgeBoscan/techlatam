process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { MOCK_ADMIN_USAGE_KEY } from "@/lib/api-mock/admin-usage";

import { useUsageOperations, useUsageProduct, useUsageTraffic } from "./admin-usage";

function wrapper({ children }: { readonly children: ReactNode }) {
  return createElement(QueryClientProvider, { client: new QueryClient() }, children);
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
  window.sessionStorage.removeItem(MOCK_ADMIN_USAGE_KEY);
});
afterEach(() => {
  window.sessionStorage.removeItem(MOCK_ADMIN_USAGE_KEY);
});

describe("the usage hooks", () => {
  it("ask for the chosen range and answer with that many days", async () => {
    const { result, rerender } = renderHook(({ days }: { days: 7 | 30 | 90 }) => useUsageOperations(days), {
      wrapper,
      initialProps: { days: 7 },
    });
    await waitFor(() => {
      expect(result.current.data?.days).toBe(7);
    });
    expect(result.current.data?.requests.api.points).toHaveLength(7);
    rerender({ days: 30 });
    // A new range is a new key: the old figures are not shown while it loads.
    expect(result.current.data).toBeUndefined();
    await waitFor(() => {
      expect(result.current.data?.days).toBe(30);
    });
    expect(result.current.data?.requests.api.points).toHaveLength(30);
  });

  it("do not ask while their tab is hidden", () => {
    const { result } = renderHook(() => useUsageTraffic(30, false), { wrapper });
    expect(result.current.fetchStatus).toBe("idle");
  });

  it("serve the traffic and product tabs", async () => {
    const traffic = renderHook(() => useUsageTraffic(90), { wrapper });
    const product = renderHook(() => useUsageProduct(7), { wrapper });
    await waitFor(() => {
      expect(traffic.result.current.data?.visits.points).toHaveLength(90);
    });
    await waitFor(() => {
      expect(product.result.current.data?.days).toBe(7);
    });
  });

  it("do not retry by themselves: a 500 stays an error until Try again", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_USAGE_KEY, "error");
    const { result } = renderHook(() => useUsageOperations(7), { wrapper });
    await waitFor(() => {
      expect(result.current.isError).toBe(true);
    });
    expect(result.current.failureCount).toBe(1);
    window.sessionStorage.removeItem(MOCK_ADMIN_USAGE_KEY);
    await result.current.refetch();
    await waitFor(() => {
      expect(result.current.data?.days).toBe(7);
    });
  });

  it("are refused for a user session", async () => {
    setMockRole("user");
    const { result } = renderHook(() => useUsageProduct(30), { wrapper });
    await waitFor(() => {
      expect(result.current.isError).toBe(true);
    });
    expect(result.current.error).toMatchObject({ status: 403 });
  });
});

process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { apiClient } from "@/lib/api-client";
import { clearMockRouteFailure, resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";
import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { useJobList, useSetJobStatus } from "@/lib/queries/jobs";
import { applicationsListPrefix, jobsListPrefix, keys } from "@/lib/queries/keys";

function renderWithClient<T>(hook: () => T, client: QueryClient) {
  return renderHook(hook, {
    wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("useJobList (T030)", () => {
  it("accumulates pages across fetchNextPage and terminates on a null cursor", async () => {
    const client = new QueryClient();
    const { result } = renderWithClient(() => useJobList({}), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });
    expect(result.current.jobs.length).toBeGreaterThan(0);
    expect(result.current.hasNextPage).toBe(true);

    await result.current.fetchNextPage();
    await waitFor(() => {
      expect(result.current.isFetchingNextPage).toBe(false);
    });
    const afterSecondPage = result.current.jobs.length;
    expect(afterSecondPage).toBeGreaterThan(0);

    await result.current.fetchNextPage();
    await waitFor(() => {
      expect(result.current.isFetchingNextPage).toBe(false);
    });

    // 45 fixture jobs at 20/page: three pages, the third partial, then a
    // terminating (null) cursor (T028).
    expect(result.current.jobs).toHaveLength(jobRecords.length - 1); // the seeded discarded job is not in the feed
    expect(result.current.hasNextPage).toBe(false);
  });
});

describe("useSetJobStatus — the three-way invalidation (FR-039, T030)", () => {
  it("invalidates the Today list, the job detail and the applications list together", async () => {
    // A generous `staleTime` so the three seeded queries below are
    // unambiguously fresh before the mutation, and the only way any of
    // them becomes stale is the mutation's own invalidation — not the
    // clock.
    const client = new QueryClient({ defaultOptions: { queries: { staleTime: 60_000 } } });
    const jobId = at(jobRecords, 10).job.id;

    // Seed all three so invalidation has something to mark stale.
    client.setQueryData(keys.jobs.list(), await apiClient.request("/v1/jobs", "get"));
    client.setQueryData(
      keys.jobs.detail(jobId),
      await apiClient.request("/v1/jobs/{id}", "get", { params: { path: { id: jobId } } }),
    );
    client.setQueryData(
      keys.applications.list(),
      await apiClient.request("/v1/jobs", "get", { params: { query: { status: "all" } } }),
    );

    expect(
      client
        .getQueryCache()
        .findAll({ queryKey: jobsListPrefix })
        .some((q) => q.isStale()),
    ).toBe(false);
    expect(
      client
        .getQueryCache()
        .find({ queryKey: keys.jobs.detail(jobId) })
        ?.isStale(),
    ).toBe(false);
    expect(
      client
        .getQueryCache()
        .findAll({ queryKey: applicationsListPrefix })
        .some((q) => q.isStale()),
    ).toBe(false);

    const { result } = renderWithClient(() => useSetJobStatus(), client);
    await result.current.mutateAsync({ id: jobId, status: "applied" });

    // The key relationship existing is not proof the mutation uses it —
    // assert every one of the three families was actually marked stale.
    expect(
      client
        .getQueryCache()
        .findAll({ queryKey: jobsListPrefix })
        .every((q) => q.isStale()),
    ).toBe(true);
    expect(
      client
        .getQueryCache()
        .find({ queryKey: keys.jobs.detail(jobId) })
        ?.isStale(),
    ).toBe(true);
    expect(
      client
        .getQueryCache()
        .findAll({ queryKey: applicationsListPrefix })
        .every((q) => q.isStale()),
    ).toBe(true);
  });

  it("applies the status optimistically, then rolls back when the mutation fails", async () => {
    const client = new QueryClient();
    const jobId = at(jobRecords, 11).job.id;
    client.setQueryData(keys.me.jobStatuses(), { [jobId]: "saved" });

    setMockRouteFailure("PATCH /v1/jobs/{id}/status", { status: 503, code: "paused" });
    try {
      const { result } = renderWithClient(() => useSetJobStatus(), client);

      // `onMutate` runs synchronously before the (failing) request even
      // starts, so the optimistic write is already in the cache by the
      // time `mutateAsync`'s promise settles — no need to race it.
      await expect(result.current.mutateAsync({ id: jobId, status: "discarded" })).rejects.toThrow();

      // eslint-disable-next-line security/detect-object-injection -- `jobId` is this test's own fixture id, not request input.
      expect(client.getQueryData<Record<string, string>>(keys.me.jobStatuses())?.[jobId]).toBe("saved");
    } finally {
      clearMockRouteFailure("PATCH /v1/jobs/{id}/status");
    }
  });

  it("lets the later of two in-flight changes for the same job win (T030 edge case)", async () => {
    const client = new QueryClient();
    const jobId = at(jobRecords, 12).job.id;

    const { result: first } = renderWithClient(() => useSetJobStatus(), client);
    const { result: second } = renderWithClient(() => useSetJobStatus(), client);

    setMockRouteFailure("PATCH /v1/jobs/{id}/status", { status: 503, code: "paused" });
    const firstMutation = first.current.mutateAsync({ id: jobId, status: "applied" }).catch(() => undefined);
    clearMockRouteFailure("PATCH /v1/jobs/{id}/status");
    const secondMutation = second.current.mutateAsync({ id: jobId, status: "interview" });

    await secondMutation;
    await firstMutation;

    // The first mutation's rollback must not clobber the second,
    // newer optimistic value once the first settles after it.
    // eslint-disable-next-line security/detect-object-injection -- `jobId` is this test's own fixture id, not request input.
    expect(client.getQueryData<Record<string, string>>(keys.me.jobStatuses())?.[jobId]).toBe("interview");
  });
});

process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createQueryClient } from "@/components/providers/query-provider";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { USER_INITIAL_STATUSES } from "@/lib/api-mock/fixtures/users";
import { normalizeForSearch, useApplications } from "@/lib/queries/applications";
import { useSetJobStatus } from "@/lib/queries/jobs";
import { keys } from "@/lib/queries/keys";

function renderWithClient<T>(hook: () => T, client: QueryClient) {
  return renderHook(hook, {
    wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("useApplications (FR-038/FR-039, review cycle 1 finding 1)", () => {
  it("surfaces the mock store's seeded statuses, not an empty map", async () => {
    const client = new QueryClient();
    const { result } = renderWithClient(() => useApplications({ showClosed: true }), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    // The seeded fixture (`USER_INITIAL_STATUSES`) is six jobs across all
    // five statuses with two closed — previously this returned 0 because
    // the queryFn was `Promise.resolve({})`.
    expect(result.current.applications).toHaveLength(USER_INITIAL_STATUSES.length);
  });

  it("hides closed jobs unless showClosed is set, against the seeded fixture", async () => {
    const client = new QueryClient();
    const { result } = renderWithClient(() => useApplications({}), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    const closedSeeded = USER_INITIAL_STATUSES.filter(
      ([, status]) => status === "rejected" || status === "discarded",
    ).length;
    expect(result.current.applications).toHaveLength(USER_INITIAL_STATUSES.length - closedSeeded);
  });

  it("fetches the jobs list exactly once regardless of which filters are passed (finding 4)", async () => {
    const client = new QueryClient();

    function TwoFilterCombos(): null {
      useApplications({ showClosed: true });
      useApplications({ showClosed: false, status: ["applied"] });
      return null;
    }
    render(
      <QueryClientProvider client={client}>
        <TwoFilterCombos />
      </QueryClientProvider>,
    );

    await waitFor(() => {
      expect(client.getQueryCache().findAll({ queryKey: ["applications", "list"] })).toHaveLength(1);
    });
  });
});

describe("normalizeForSearch (T084)", () => {
  it("strips combining diacritics so an unaccented query finds an accented title", () => {
    expect(normalizeForSearch("José")).toBe(normalizeForSearch("jose"));
    expect(normalizeForSearch("José").includes(normalizeForSearch("jose"))).toBe(true);
  });

  it("is case-insensitive independently of accents", () => {
    expect(normalizeForSearch("SÃO PAULO")).toBe(normalizeForSearch("são paulo"));
  });
});

describe("useApplications search (T084)", () => {
  it("filters by a case-insensitive title/company match against the loaded set", async () => {
    const client = new QueryClient();
    const seededId = USER_INITIAL_STATUSES[0]?.[0];
    if (!seededId) throw new Error("fixture must seed at least one status");
    const seededRecord = jobRecords.find((record) => record.job.id === seededId);
    if (!seededRecord) throw new Error("seeded job id must exist in jobRecords");
    const needle = seededRecord.job.title.slice(0, 10).toUpperCase();

    const { result } = renderWithClient(() => useApplications({ q: needle, showClosed: true }), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.applications.some((entry) => entry.job.id === seededId)).toBe(true);
  });

  it("returns no matches for a query that matches nothing loaded", async () => {
    const client = new QueryClient();
    const { result } = renderWithClient(() => useApplications({ q: "zzz-no-such-job-zzz", showClosed: true }), client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.applications).toHaveLength(0);
  });
});

describe("the status map survives navigating away and back (review cycle 1, finding 2)", () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it("is still readable after an unmount and a remount, past the default gcTime", async () => {
    // Fake timers must be installed *before* `createQueryClient()` —
    // TanStack's `Query` constructor calls `scheduleGc()` immediately, so
    // the garbage-collection timeout is scheduled against whichever timer
    // implementation is active at creation time. Installing fake timers
    // afterward leaves that collection timeout on real timers, so
    // `vi.advanceTimersByTime` below is a no-op against it and the test
    // cannot fail even with the `gcTime: Infinity` pin removed (review
    // cycle 2, finding 1).
    vi.useFakeTimers();

    // Uses the production `createQueryClient` (not a bare `new QueryClient()`)
    // so this exercises the actual `gcTime` pinning shipped in
    // `query-provider.tsx`, not just the hook's own options.
    const client = createQueryClient();
    const jobId = USER_INITIAL_STATUSES[0]?.[0];
    if (!jobId) throw new Error("fixture must seed at least one status");

    const mutate = renderWithClient(() => useSetJobStatus(), client);
    await mutate.result.current.mutateAsync({ id: jobId, status: "applied" });
    mutate.unmount();

    // No observer at all holds `keys.me.jobStatuses()` here — this is
    // exactly the gap the previous version of this test (FR-039's, which
    // never unmounted) could not catch.
    expect(client.getQueryCache().find({ queryKey: keys.me.jobStatuses() })).toBeDefined();

    vi.advanceTimersByTime(10 * 60 * 1000); // past TanStack's 5-minute default gcTime

    // Assert the cache entry's survival directly, before re-rendering.
    // Without this, a refetch below would mask eviction: the mock
    // store's own state keeps the "applied" status regardless of
    // whether the query cache entry survived, so checking only the
    // final rendered status (as the previous version of this test did)
    // cannot distinguish a pinned `gcTime` from an evicted-and-refetched
    // one (review cycle 2, finding 1).
    expect(client.getQueryCache().find({ queryKey: keys.me.jobStatuses() })).toBeDefined();
    vi.useRealTimers();

    const after = renderWithClient(() => useApplications({ showClosed: true }), client);
    await waitFor(() => {
      expect(after.result.current.isLoading).toBe(false);
    });
    const marked = after.result.current.applications.find((entry) => entry.job.id === jobId);
    expect(marked?.status).toBe("applied");
  });
});

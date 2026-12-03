process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { createQueryClient } from "@/components/providers/query-provider";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { at, jobRecords } from "@/lib/api-mock/fixtures/jobs";
import { useApplications } from "@/lib/queries/applications";
import { useJob, useJobList, useSetJobStatus } from "@/lib/queries/jobs";
import { applicationsListPrefix, jobsListPrefix, keys } from "@/lib/queries/keys";

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

/**
 * T081's own validation line: "The three-way invalidation is asserted
 * here as well as in WP06 — this is the page where a regression would
 * show, so the assertion belongs here too." `jobs.test.tsx` (WP06) proves
 * the mutation marks the three query-key families stale; this proves the
 * consequence a user actually sees. The list and detail legs go through a
 * real network refetch (their `dataUpdatedAt` moves because `useJobList`/
 * `useJob` re-ran their `queryFn`). The applications leg is different:
 * `useApplications` reads status from `keys.me.jobStatuses()`, which
 * `onMutate` already wrote optimistically at `staleTime: Infinity`, so its
 * own `GET /v1/jobs` read (`keys.applications.list()`) never changes
 * status — `applicationsListPrefix`'s invalidation only refetches that
 * job data. This test asserts that refetch happens (the cache entry's
 * `dataUpdatedAt` moves) and, separately, that `useApplications`'s
 * rendered output reflects the new status (via the optimistic write) —
 * not that the invalidation itself carries the status.
 */
describe("the shared status mutation, seen from Today/detail/applications together (T081, FR-039)", () => {
  it("updates useJobList, useJob and useApplications from a single useSetJobStatus call", async () => {
    const client = createQueryClient();
    const jobId = at(jobRecords, 12).job.id;
    const wrapper = ({ children }: { children: React.ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    );

    const list = renderHook(() => useJobList({ status: "all" }), { wrapper });
    const detail = renderHook(() => useJob(jobId), { wrapper });
    const applications = renderHook(() => useApplications({ showClosed: true }), { wrapper });
    const mutation = renderHook(() => useSetJobStatus(), { wrapper });

    await waitFor(() => {
      expect(list.result.current.isLoading).toBe(false);
      expect(detail.result.current.isLoading).toBe(false);
      expect(applications.result.current.isLoading).toBe(false);
    });

    // `Job` carries no client-side status field itself (the status map is
    // tracked separately — `keys.ts`'s `me.jobStatuses()` comment), so the
    // refetch timestamp is what proves the mutation's invalidation reached
    // `useJobList`/`useJob` — not just that they loaded once at mount,
    // which would pass even if `useSetJobStatus` invalidated nothing.
    const listUpdatedAtBefore = client
      .getQueryCache()
      .findAll({ queryKey: jobsListPrefix })
      .map((q) => q.state.dataUpdatedAt);
    const detailUpdatedAtBefore = client.getQueryCache().find({ queryKey: keys.jobs.detail(jobId) })
      ?.state.dataUpdatedAt;
    const applicationsUpdatedAtBefore = client
      .getQueryCache()
      .findAll({ queryKey: applicationsListPrefix })
      .map((q) => q.state.dataUpdatedAt);

    await mutation.result.current.mutateAsync({ id: jobId, status: "interview" });

    await waitFor(() => {
      expect(applications.result.current.applications.find((entry) => entry.job.id === jobId)?.status).toBe(
        "interview",
      );
    });

    await waitFor(() => {
      const listUpdatedAtAfter = client
        .getQueryCache()
        .findAll({ queryKey: jobsListPrefix })
        .map((q) => q.state.dataUpdatedAt);
      expect(
        listUpdatedAtAfter.every(
          (updatedAt, i) =>
            // eslint-disable-next-line security/detect-object-injection -- `i` is `Array.every`'s own index into an array this test built two lines above, never external input.
            updatedAt > (listUpdatedAtBefore[i] ?? 0),
        ),
      ).toBe(true);
      const detailUpdatedAtAfter = client.getQueryCache().find({ queryKey: keys.jobs.detail(jobId) })
        ?.state.dataUpdatedAt;
      expect(detailUpdatedAtAfter).toBeGreaterThan(detailUpdatedAtBefore ?? 0);
      const applicationsUpdatedAtAfter = client
        .getQueryCache()
        .findAll({ queryKey: applicationsListPrefix })
        .map((q) => q.state.dataUpdatedAt);
      expect(
        applicationsUpdatedAtAfter.every(
          (updatedAt, i) =>
            // eslint-disable-next-line security/detect-object-injection -- `i` is `Array.every`'s own index into an array this test built two lines above, never external input.
            updatedAt > (applicationsUpdatedAtBefore[i] ?? 0),
        ),
      ).toBe(true);
    });

    expect(list.result.current.error).toBeNull();
    expect(detail.result.current.isError).toBe(false);
    expect(detail.result.current.data?.id).toBe(jobId);
  });
});

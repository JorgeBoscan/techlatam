"use client";

import { useQuery } from "@tanstack/react-query";

import { useSetJobStatus } from "@/lib/queries/jobs";
import { keys } from "@/lib/queries/keys";
import type { components } from "@/types/api";

import type { DiscardReason } from "./discard-reasons";

type ApplicationStatus = components["schemas"]["ApplicationStatus"];

export interface JobStatusApi {
  /** `undefined` means "no status set" (the job is still in Today's "New" tab). */
  readonly status: ApplicationStatus | undefined;
  readonly setStatus: (status: ApplicationStatus, reason?: DiscardReason) => void;
  readonly isPending: boolean;
  /**
   * `true` right after a change fails, until the next `setStatus` call —
   * the rollback-is-visible signal T080 asks for (WP06's mutation
   * already reverts the optimistic cache value; this is what tells the
   * user that happened, rather than the UI silently snapping back).
   */
  readonly isError: boolean;
}

/**
 * The stand-in's status map, loaded only when the build enables the mock.
 *
 * There is no `GET` endpoint for application statuses (see
 * `keys.me.jobStatuses()`), so this reads the mock store directly rather
 * than going through `apiClient`. The `import()` sits behind the inlined
 * `NEXT_PUBLIC_API_MOCK` literal (pinned in `next.config.ts`) so the
 * whole branch is statically dead in a production build and the bundler
 * never pulls `api-mock/**` — fixtures included — into it, lazily or
 * otherwise (C-011; `scripts/check-no-job-text.ts` enforces it).
 */
function mockJobStatuses(): Promise<Record<string, ApplicationStatus>> {
  if (process.env.NEXT_PUBLIC_API_MOCK === "1") {
    return import("@/lib/api-mock/store").then((store) => store.getMockJobStatuses());
  }
  return Promise.resolve({});
}

/**
 * The one read and the one write every status control in this WP goes
 * through — from the card (T077) and the detail view (T078) alike
 * (T080). The read is the same `keys.me.jobStatuses()` query
 * `useApplications` (`queries/applications.ts`) already uses, so a
 * change made here is visible there without a second cache entry. The
 * write is WP06's `useSetJobStatus`, which already invalidates Today's
 * list, this job's detail and the applications list together (FR-039).
 * No second mutation and no second invalidation rule are defined here —
 * FR-039 only holds with one path.
 */
export function useJobStatus(jobId: string): JobStatusApi {
  const statusesQuery = useQuery({
    queryKey: keys.me.jobStatuses(),
    // See `applications.ts`'s identical query: not a network call
    // (there is no `GET` endpoint for this — `keys.ts`'s comment), and
    // guarded against touching the mock store outside mock mode.
    queryFn: mockJobStatuses,
    staleTime: Number.POSITIVE_INFINITY,
  });
  const mutation = useSetJobStatus();

  return {
    // eslint-disable-next-line security/detect-object-injection -- `jobId` identifies the job this hook was called for, not external input used to probe arbitrary keys.
    status: statusesQuery.data?.[jobId],
    setStatus: (status: ApplicationStatus, reason?: DiscardReason) => {
      mutation.mutate({ id: jobId, status, ...(reason ? { reason } : {}) });
    },
    isPending: mutation.isPending,
    isError: mutation.isError,
  };
}

"use client";

import { useSetJobStatus } from "@/lib/queries/jobs";
import type { components } from "@/types/api";

import type { DiscardReason } from "./discard-reasons";

type Job = components["schemas"]["Job"];
type ApplicationStatus = components["schemas"]["ApplicationStatus"];

export interface JobStatusApi {
  /** `undefined` means "no status set" (the job is still in Today's "New" tab). */
  readonly status: ApplicationStatus | undefined;
  readonly setStatus: (status: ApplicationStatus, reason?: DiscardReason) => void;
  readonly isPending: boolean;
  /**
   * `true` right after a change fails, until the next `setStatus` call: the rollback-is-visible signal T080 asks for
   * (the shown status goes back to the job's own once the request ends; this tells the user why).
   */
  readonly isError: boolean;
}

/**
 * The one read and the one write every status control goes through: the card, the detail view, the applications
 * board (T080). The read is the job's own `status` from the API, so it survives a reload and needs no client copy;
 * while a change for this job is pending, the requested value shows instead. The write is `useSetJobStatus`, which
 * invalidates Today's list, this job's detail and the applications list together (FR-039) and stays pending until
 * they have refetched. No second mutation and no second invalidation rule: FR-039 only holds with one path.
 */
export function useJobStatus(job: Pick<Job, "id" | "status">): JobStatusApi {
  const mutation = useSetJobStatus();
  const requested = mutation.isPending && mutation.variables.id === job.id ? mutation.variables.status : job.status;

  return {
    // "new" clears the user's status, so it reads as no status.
    status: requested === "new" ? undefined : requested,
    setStatus: (status: ApplicationStatus, reason?: DiscardReason) => {
      mutation.mutate({ id: job.id, status, ...(reason ? { reason } : {}) });
    },
    isPending: mutation.isPending,
    isError: mutation.isError,
  };
}

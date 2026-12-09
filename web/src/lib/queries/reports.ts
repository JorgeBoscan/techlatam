"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiClient } from "@/lib/api-client";
import { applicationsListPrefix, jobsListPrefix, keys } from "@/lib/queries/keys";
import type { components } from "@/types/api";

export type ApplyKit = components["schemas"]["ApplyKit"];
export type ReportProblem = components["schemas"]["ReportProblem"];
type ReportFiled = components["schemas"]["JobReportFiled"];

/** `GET /v1/jobs/{id}/apply-kit` (F13): computed on each request, so it is never kept stale for long. */
export function useApplyKit(jobId: string): UseQueryResult<ApplyKit> {
  return useQuery({
    queryKey: ["jobs", "apply-kit", jobId],
    queryFn: () => apiClient.request("/v1/jobs/{id}/apply-kit", "get", { params: { path: { id: jobId } } }),
    retry: false,
  });
}

interface ReportInput {
  problem: ReportProblem;
  note?: string;
}

/**
 * `POST /v1/jobs/{id}/reports` (F14). A report that hides the job changes what every list shows, so the lists and the
 * detail are refetched whatever the answer says.
 */
export function useReportJob(jobId: string): UseMutationResult<ReportFiled, Error, ReportInput> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: ReportInput) =>
      apiClient.request("/v1/jobs/{id}/reports", "post", { params: { path: { id: jobId } }, body }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: jobsListPrefix });
      void queryClient.invalidateQueries({ queryKey: keys.jobs.detail(jobId) });
      void queryClient.invalidateQueries({ queryKey: applicationsListPrefix });
    },
  });
}

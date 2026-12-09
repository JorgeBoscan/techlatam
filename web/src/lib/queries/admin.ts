"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiClient } from "@/lib/api-client";
import type { operations } from "@/types/api";

export type AdminMetrics = operations["getAdminMetrics"]["responses"][200]["content"]["application/json"];

/** `GET /v1/admin/metrics`, the Admin overview. Admins only, and every call is audited: no automatic retries or refetches. */
export function useAdminMetrics(enabled: boolean): UseQueryResult<AdminMetrics> {
  return useQuery({
    queryKey: ["admin", "metrics"],
    queryFn: () => apiClient.request("/v1/admin/metrics", "get"),
    enabled,
    retry: false,
    staleTime: 0,
    gcTime: 0,
  });
}

export type AdminReportList = operations["adminListReports"]["responses"][200]["content"]["application/json"];
export type AdminReportGroup = AdminReportList["groups"][number];
export type ReportsTab = "open" | "resolved";

/** `GET /v1/admin/reports`, the Job reports page (F14): one tab at a time, no automatic retries (every call is audited). */
export function useAdminReports(status: ReportsTab, enabled: boolean): UseQueryResult<AdminReportList> {
  return useQuery({
    queryKey: ["admin", "reports", status],
    queryFn: () => apiClient.request("/v1/admin/reports", "get", { params: { query: { status } } }),
    enabled,
    retry: false,
    staleTime: 0,
  });
}

/** `POST /v1/admin/reports/{job_id}/resolve`: closes every open report on a job and moves the group to Resolved. */
export function useResolveReports(): UseMutationResult<
  undefined,
  Error,
  { jobId: string; outcome: "resolved" | "not_a_problem" }
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ jobId, outcome }) =>
      apiClient.request("/v1/admin/reports/{job_id}/resolve", "post", {
        params: { path: { job_id: jobId } },
        body: { outcome },
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["admin", "reports"] });
    },
  });
}

"use client";

import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";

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

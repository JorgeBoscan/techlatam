"use client";

import { useQuery, type UseQueryResult } from "@tanstack/react-query";

import { apiClient } from "@/lib/api-client";
import type { operations } from "@/types/api";

export type UsageOperations = operations["getAdminUsageOperations"]["responses"][200]["content"]["application/json"];
export type UsageTraffic = operations["getAdminUsageTraffic"]["responses"][200]["content"]["application/json"];
export type UsageProduct = operations["getAdminUsageProduct"]["responses"][200]["content"]["application/json"];
export type UsageRange = 7 | 30 | 90;

/**
 * The three Usage tabs' figures (`GET /v1/admin/usage/{operations,traffic,product}?days=`), one request per tab. Every
 * call is audited, so a failure is only retried by the person ("Try again"), and nothing is refetched in the
 * background. The range is in the key: a new range asks again and shows the loading state, like a first visit. A tab
 * asks only while it is `enabled` (shown), so the two hidden tabs cost nothing.
 */
function options(enabled: boolean) {
  return { enabled, retry: false, staleTime: 0, gcTime: 0, refetchOnWindowFocus: false } as const;
}

export function useUsageOperations(days: UsageRange, enabled = true): UseQueryResult<UsageOperations> {
  return useQuery({
    queryKey: ["admin", "usage", "operations", days],
    queryFn: () => apiClient.request("/v1/admin/usage/operations", "get", { params: { query: { days } } }),
    ...options(enabled),
  });
}

export function useUsageTraffic(days: UsageRange, enabled = true): UseQueryResult<UsageTraffic> {
  return useQuery({
    queryKey: ["admin", "usage", "traffic", days],
    queryFn: () => apiClient.request("/v1/admin/usage/traffic", "get", { params: { query: { days } } }),
    ...options(enabled),
  });
}

export function useUsageProduct(days: UsageRange, enabled = true): UseQueryResult<UsageProduct> {
  return useQuery({
    queryKey: ["admin", "usage", "product", days],
    queryFn: () => apiClient.request("/v1/admin/usage/product", "get", { params: { query: { days } } }),
    ...options(enabled),
  });
}

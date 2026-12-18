"use client";

import type { UseQueryResult } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";

import { apiClient } from "@/lib/api-client";
import type { components } from "@/types/api";

export type ConsentRecord = components["schemas"]["ConsentRecord"];

export const consentKeys = {
  history: () => ["me", "consents"] as const,
};

/**
 * `GET /v1/me/consents`: the caller's own consent records, newest first (F21 consent history). Always read again when
 * the page opens, and by the AI run consent switch after it changes (`ai-run.ts`), so the table never shows an old
 * answer.
 */
export function useConsentHistory(): UseQueryResult<ConsentRecord[]> {
  return useQuery({
    queryKey: consentKeys.history(),
    queryFn: async () => (await apiClient.request("/v1/me/consents", "get")).consents,
    staleTime: 0,
  });
}

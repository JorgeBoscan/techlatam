"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiClient, ApiError } from "@/lib/api-client";
import { consentKeys } from "@/lib/queries/consents";
import type { components } from "@/types/api";

export type CVStatisticsConsent = components["schemas"]["AIRunConsent"];

const CONSENT_PATH = "/v1/cv-statistics/consent";

const cvStatisticsKeys = {
  state: () => ["cv-statistics", "state"] as const,
};

/** Consent counts only for the text version in force now: a new version asks again. */
export function cvStatisticsConsentIsCurrent(consent: CVStatisticsConsent): boolean {
  return consent.granted && consent.text_version === consent.current_text_version;
}

/** An answer from the server (a refusal, `unavailable` included) is final; only a network failure or a 5xx is retried. */
function retryState(failureCount: number, error: Error): boolean {
  return !(error instanceof ApiError && error.status < 500) && failureCount < 2;
}

/** `GET /v1/cv-statistics/consent`: always fresh. A 503 `unavailable` (no text version configured) is an error here. */
export function useCVStatisticsState(): UseQueryResult<CVStatisticsConsent> {
  return useQuery({
    queryKey: cvStatisticsKeys.state(),
    queryFn: () => apiClient.request(CONSENT_PATH, "get"),
    staleTime: 0,
    retry: retryState,
  });
}

/** A consent granted or withdrawn adds a record to the history (F21) and changes the state, so both are read again. */
function useRefreshAfterConsent(): () => Promise<void> {
  const queryClient = useQueryClient();
  return async () => {
    await queryClient.invalidateQueries({ queryKey: cvStatisticsKeys.state() });
    await queryClient.invalidateQueries({ queryKey: consentKeys.history() });
  };
}

export function useGrantCVStatisticsConsent(): UseMutationResult<undefined, Error, void> {
  const refresh = useRefreshAfterConsent();
  return useMutation({
    mutationFn: () => apiClient.request(CONSENT_PATH, "post"),
    onSuccess: refresh,
  });
}

export function useWithdrawCVStatisticsConsent(): UseMutationResult<undefined, Error, void> {
  const refresh = useRefreshAfterConsent();
  return useMutation({
    mutationFn: () => apiClient.request(CONSENT_PATH, "delete"),
    onSuccess: refresh,
  });
}

"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiClient, ApiError } from "@/lib/api-client";
import { consentKeys } from "@/lib/queries/consents";
import type { components } from "@/types/api";

export type TailoringState = components["schemas"]["TailoringState"];
export type Tailoring = components["schemas"]["Tailoring"];

const tailorKeys = {
  state: () => ["tailor", "state"] as const,
};

/** Consent counts only for the text version in force now: a new version asks again. */
export function tailoringConsentIsCurrent(state: TailoringState): boolean {
  return state.consent.granted && state.consent.text_version === state.consent.current_text_version;
}

/**
 * A 503 with a pause code is the paused card, not a read error to retry. `GET /v1/tailor` is on the service pause's
 * allowlist (v1-46: privacy only while paused), so the server no longer answers it with `service_paused`; this stays for
 * the `paused` code the account pause's state read can carry, and for a stand-in that still answers either.
 */
export function pausedStateRead(error: unknown): boolean {
  return error instanceof ApiError && error.status === 503 && ["service_paused", "paused"].includes(error.code);
}

/** An answer from the server (a refusal) is final; only a network failure or a 5xx is worth one more try. */
function retryState(failureCount: number, error: Error): boolean {
  return !(error instanceof ApiError && error.status < 500) && !pausedStateRead(error) && failureCount < 2;
}

/** `GET /v1/tailor`: consent, this month's allowance and whether a CV is stored. Always fresh. */
export function useTailoringState(): UseQueryResult<TailoringState> {
  return useQuery({
    queryKey: tailorKeys.state(),
    queryFn: () => apiClient.request("/v1/tailor", "get"),
    staleTime: 0,
    retry: retryState,
  });
}

/** A consent granted or withdrawn adds a record to the history (F21) and changes the state, so both are read again. */
function useRefreshAfterConsent(): () => Promise<void> {
  const queryClient = useQueryClient();
  return async () => {
    await queryClient.invalidateQueries({ queryKey: tailorKeys.state() });
    await queryClient.invalidateQueries({ queryKey: consentKeys.history() });
  };
}

export function useGrantTailoringConsent(): UseMutationResult<undefined, Error, void> {
  const refresh = useRefreshAfterConsent();
  return useMutation({
    mutationFn: () => apiClient.request("/v1/tailor/consent", "post"),
    onSuccess: refresh,
  });
}

export function useWithdrawTailoringConsent(): UseMutationResult<undefined, Error, void> {
  const refresh = useRefreshAfterConsent();
  return useMutation({
    mutationFn: () => apiClient.request("/v1/tailor/consent", "delete"),
    onSuccess: refresh,
  });
}

/**
 * `POST /v1/tailor/{job_id}`: no body, ever (the server reads the stored CV content and the job itself). The tailored
 * content is kept only in the mutation's result, never in the query cache, and the state is read again because the
 * allowance changed (a refusal can change it too).
 */
export function useTailor(jobId: string): UseMutationResult<Tailoring, Error, void> {
  const queryClient = useQueryClient();
  const refresh = () => queryClient.invalidateQueries({ queryKey: tailorKeys.state() });
  return useMutation({
    mutationFn: () => apiClient.request("/v1/tailor/{job_id}", "post", { params: { path: { job_id: jobId } } }),
    onSuccess: refresh,
    onError: refresh,
  });
}

"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiClient, ApiError } from "@/lib/api-client";
import { type Contact, contactStore } from "@/lib/contact-store";
import { consentKeys } from "@/lib/queries/consents";
import type { components } from "@/types/api";

export type AIRunState = components["schemas"]["AIRunState"];
export type AIRunResult = components["schemas"]["AIRunResult"];
export type AIRunVote = components["schemas"]["AIRunVoteRequest"]["vote"];

export const aiRunKeys = {
  all: ["ai-run"] as const,
  state: () => [...aiRunKeys.all, "state"] as const,
  result: (id: string) => [...aiRunKeys.all, "result", id] as const,
};

/** Consent counts only for the text version in force now: a new version asks again. */
export function consentIsCurrent(state: AIRunState): boolean {
  return state.consent.granted && state.consent.text_version === state.consent.current_text_version;
}

const POLL_START_MS = 3000;
const POLL_FACTOR = 1.5;
const POLL_MAX_MS = 10_000;

/**
 * How long to wait before asking again: 3 s, then a little longer each time (3, 4.5, 6.75, then 10 s at most), and never
 * once the ranking is `done` or `failed` (0, which TanStack Query reads as "stop"). `polls` is how many answers came
 * back so far.
 */
export function nextPollDelay(status: AIRunResult["status"] | undefined, polls: number): number {
  if (status === "done" || status === "failed") return 0;
  return Math.min(POLL_START_MS * POLL_FACTOR ** Math.max(polls - 1, 0), POLL_MAX_MS);
}

/** An answer from the server (a refusal) is final; only a network failure or a 5xx is worth one more try. */
function retryState(failureCount: number, error: Error): boolean {
  return !(error instanceof ApiError && error.status < 500) && failureCount < 2;
}

/** `GET /v1/ai-run`: always fresh (a run can finish while the page sits open), never retried on a refusal. */
export function useAIRunState(): UseQueryResult<AIRunState> {
  return useQuery({
    queryKey: aiRunKeys.state(),
    queryFn: () => apiClient.request("/v1/ai-run", "get"),
    staleTime: 0,
    retry: retryState,
  });
}

/** `GET /v1/ai-run/{id}`: polls with backoff while the ranking runs. Without an id it asks nothing. */
export function useAIRunResult(id: string | undefined): UseQueryResult<AIRunResult> {
  return useQuery({
    queryKey: aiRunKeys.result(id ?? ""),
    queryFn: () => apiClient.request("/v1/ai-run/{id}", "get", { params: { path: { id: id ?? "" } } }),
    enabled: id !== undefined,
    staleTime: 0,
    retry: retryState,
    refetchInterval: (query) =>
      query.state.status === "error" ? 0 : nextPollDelay(query.state.data?.status, query.state.dataUpdateCount),
  });
}

function useInvalidateState(): () => void {
  const queryClient = useQueryClient();
  return () => {
    void queryClient.invalidateQueries({ queryKey: aiRunKeys.state() });
  };
}

/** A consent granted or withdrawn adds a record to the history (F21), so the Privacy center's table reads it again. */
function useInvalidateConsentHistory(): () => Promise<void> {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries({ queryKey: consentKeys.history() });
}

/**
 * `POST /v1/ai-run/consent`. Once it is recorded the cached state says so at once (the current text version, now), so
 * the box stays ticked while the state is read again; that read also cancels any read still in flight from before the
 * consent (invalidating does, by default), so an old "not granted" answer cannot arrive late and untick the box. The
 * server's own date then replaces the local one.
 */
export function useGrantConsent(): UseMutationResult<undefined, Error, void> {
  const queryClient = useQueryClient();
  const invalidateHistory = useInvalidateConsentHistory();
  return useMutation({
    mutationFn: () => apiClient.request("/v1/ai-run/consent", "post"),
    onSuccess: async () => {
      queryClient.setQueryData<AIRunState>(aiRunKeys.state(), (old) =>
        old
          ? {
              ...old,
              consent: {
                granted: true,
                text_version: old.consent.current_text_version,
                granted_at: new Date().toISOString(),
                current_text_version: old.consent.current_text_version,
              },
            }
          : old,
      );
      // A read that starts now is fresh: it replaces the date set above with the server's own.
      await queryClient.invalidateQueries({ queryKey: aiRunKeys.state() });
      await invalidateHistory();
    },
  });
}

export function useWithdrawConsent(): UseMutationResult<undefined, Error, void> {
  const invalidate = useInvalidateState();
  const invalidateHistory = useInvalidateConsentHistory();
  return useMutation({
    mutationFn: () => apiClient.request("/v1/ai-run/consent", "delete"),
    onSuccess: async () => {
      invalidate();
      await invalidateHistory();
    },
  });
}

/**
 * Reads a CV (`POST /v1/ai-run/cv`). The response carries the contact details; they go straight into the device's
 * encrypted store and nowhere else: not into the query cache (the mutation resolves with nothing), not into state, and
 * never into a later request. A failure to store them does not fail the run: the CV part is saved either way.
 */
export function useReadCv(): UseMutationResult<void, Error, File> {
  const invalidate = useInvalidateState();
  return useMutation({
    mutationFn: async (file: File) => {
      const form = new FormData();
      form.append("file", file);
      const { contact } = await apiClient.request("/v1/ai-run/cv", "post", { body: form });
      try {
        await contactStore().save(contact);
      } catch {
        // IndexedDB blocked (a private window, say): the contact is simply not kept on this device.
      }
    },
    onSuccess: invalidate,
    onError: invalidate,
  });
}

/** What a read that saves nothing answers with: the CV part of the profile and the contact details, kept by the caller. */
export interface CvDraft {
  cvPart: Record<string, unknown>;
  contact: Contact;
}

/**
 * Reads a CV without saving it (`POST /v1/ai-run/cv?save=false`, onboarding). The answer is the CV part and the contact
 * details, handed to the caller and nowhere else: nothing is stored on the server, the result is not cached (`gcTime`
 * 0; the caller resets the mutation once it has taken the answer) and the contact store is not touched here: the
 * details are kept on the device only after the profile is saved. There is no client timeout (the server's CV read
 * budget decides); the caller's `signal` is the only way to stop it.
 */
export function useReadCvDraft(): UseMutationResult<CvDraft, Error, { file: File; signal: AbortSignal }> {
  return useMutation({
    gcTime: 0,
    mutationFn: async ({ file, signal }) => {
      const form = new FormData();
      form.append("file", file);
      const answer = await apiClient.request("/v1/ai-run/cv", "post", {
        params: { query: { save: false } },
        body: form,
        signal,
      });
      return { cvPart: answer.profile_cv_part, contact: answer.contact };
    },
  });
}

/** `POST /v1/ai-run`: no body, ever; the CV part was saved by `useReadCv` and the server reads it from the profile. */
export function useStartRun(): UseMutationResult<string, Error, void> {
  const invalidate = useInvalidateState();
  return useMutation({
    mutationFn: async () => (await apiClient.request("/v1/ai-run", "post")).ranking_id,
    onSuccess: invalidate,
    onError: invalidate,
  });
}

export function useVote(rankingId: string | undefined): UseMutationResult<void, Error, AIRunVote> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (vote: AIRunVote) => {
      await apiClient.request("/v1/ai-run/{id}/vote", "put", {
        params: { path: { id: rankingId ?? "" } },
        body: { vote },
      });
    },
    onSuccess: (_data, vote) => {
      if (!rankingId) return;
      queryClient.setQueryData<AIRunResult>(aiRunKeys.result(rankingId), (old) => (old ? { ...old, vote } : old));
    },
  });
}

"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useMutation, useQuery } from "@tanstack/react-query";

import { apiClient } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";
import type { operations } from "@/types/api";

type OAuthRequest = operations["getOauthRequest"]["responses"][200]["content"]["application/json"];
type OAuthRedirect = operations["approveOauthRequest"]["responses"][200]["content"]["application/json"];

export type OAuthDecision = "approve" | "deny";

/** What the consent page shows for one authorization request (`GET /v1/oauth/requests/{id}`). */
export function useOAuthRequest(id: string | undefined): UseQueryResult<OAuthRequest> {
  return useQuery({
    queryKey: keys.oauth.request(id ?? ""),
    queryFn: () => apiClient.request("/v1/oauth/requests/{id}", "get", { params: { path: { id: id ?? "" } } }),
    enabled: id !== undefined,
    // No automatic retry: a 4xx is an answer, and a failure shows a "Try again" button instead of a long spinner.
    retry: false,
    staleTime: Infinity,
  });
}

/**
 * Approve or deny. The answer's `redirect_to` is where the browser goes, exactly as the API built it. Not retried and
 * not cached: a request is decided once (the second try would get a 404).
 */
export function useDecideOAuthRequest(): UseMutationResult<
  OAuthRedirect,
  Error,
  { id: string; decision: OAuthDecision }
> {
  return useMutation({
    mutationFn: ({ id, decision }) =>
      decision === "approve"
        ? apiClient.request("/v1/oauth/requests/{id}/approve", "post", { params: { path: { id } } })
        : apiClient.request("/v1/oauth/requests/{id}/deny", "post", { params: { path: { id } } }),
  });
}

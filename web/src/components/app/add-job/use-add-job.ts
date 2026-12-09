"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { apiClient, ApiError } from "@/lib/api-client";
import { applicationsListPrefix, jobsListPrefix } from "@/lib/queries/keys";
import type { components, operations } from "@/types/api";

import { type AddJobErrors, type AddJobField, type AddJobFieldCode, FIELDS } from "./validate";

type AddBody = operations["addJob"]["requestBody"]["content"]["application/json"];
type AddedJob = operations["addJob"]["responses"][201]["content"]["application/json"];
type Usage = components["schemas"]["AddedJobsUsage"];
type ErrorBody = components["schemas"]["Error"];

const USAGE_KEY = ["me", "addedJobsUsage"] as const;

/** The counter ("3 of 10 added today"): fresh every time the dialog opens, since the number changes on every add. */
export function useAddedJobsUsage(): UseQueryResult<Usage> {
  return useQuery({
    queryKey: USAGE_KEY,
    queryFn: () => apiClient.request("/v1/me/added-jobs/usage", "get"),
    staleTime: 0,
  });
}

/**
 * Not optimistic (like token creation): a job the server refused must not appear. On success the Today and
 * applications lists and the counter are stale, so the list the user returns to refetches and shows the new job.
 */
export function useAddJob(): UseMutationResult<AddedJob, Error, AddBody> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: AddBody) => apiClient.request("/v1/me/added-jobs", "post", { body }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: jobsListPrefix });
      void queryClient.invalidateQueries({ queryKey: applicationsListPrefix });
      void queryClient.invalidateQueries({ queryKey: USAGE_KEY });
    },
  });
}

/** What a refused add means for the dialog: a field to mark, a limit state, or a plain server error. */
export type AddFailure =
  | { readonly kind: "field"; readonly errors: AddJobErrors }
  | { readonly kind: "limit"; readonly limit: "daily" | "total"; readonly resetsAt: Date | undefined }
  | { readonly kind: "server" };

const LIMIT_CODES = new Set(["daily_limit_reached", "total_limit_reached"]);

const CODES: readonly string[] = ["invalid_url", "required", "too_long"] satisfies AddJobFieldCode[];

function fieldOf(body: unknown): AddJobField | undefined {
  const fields = (body as { error?: { fields?: unknown } } | undefined)?.error?.fields;
  const pointer = Array.isArray(fields) ? (fields[0] as unknown) : undefined;
  return FIELDS.find((name) => `/${name}` === pointer);
}

function limitFailure(error: ApiError): AddFailure {
  const next = (error.body as Partial<ErrorBody> | undefined)?.error?.next_allowed_at;
  return {
    kind: "limit",
    limit: error.code === "total_limit_reached" ? "total" : "daily",
    resetsAt: next ? new Date(next) : undefined,
  };
}

export function classifyFailure(error: unknown): AddFailure {
  if (!(error instanceof ApiError)) return { kind: "server" };
  if (error.status === 429 && LIMIT_CODES.has(error.code)) return limitFailure(error);
  const field = error.status === 400 ? fieldOf(error.body) : undefined;
  if (field && CODES.includes(error.code)) {
    return { kind: "field", errors: { [field]: error.code as AddJobFieldCode } };
  }
  return { kind: "server" };
}

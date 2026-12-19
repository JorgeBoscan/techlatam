"use client";

import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef } from "react";

import { apiClient, ApiError } from "@/lib/api-client";
import type { operations } from "@/types/api";

import { backoffDelay, SOURCES_KEY } from "./admin";

export type AdminCompanies = operations["listAdminCompanies"]["responses"][200]["content"]["application/json"];
export type AdminCompany = AdminCompanies["companies"][number];
export type NewCompany = operations["addAdminCompany"]["requestBody"]["content"]["application/json"];
export type CompanyConflict = operations["checkAdminCompany"]["responses"][409]["content"]["application/json"];
export type CompanyAction = "activate" | "disable" | "check";

const COMPANIES_KEY = ["admin", "companies"] as const;

/** A Check accepted and not yet answered: the row says "Checking…" and the page keeps asking. */
export function isChecking(company: AdminCompany): boolean {
  return company.check?.state === "starting" || company.check?.state === "running";
}

/** Like `sourcesPollDelay`: 0 (stop) unless a check is starting or running, then 3 s growing to 10 s. */
export function companiesPollDelay(data: AdminCompanies | undefined, polls: number): number {
  return data?.companies.some(isChecking) ? backoffDelay(polls) : 0;
}

/**
 * `GET /v1/admin/companies`. Every call is audited (`companies.view`): no automatic retries, no refetch on focus, and it
 * asks again only while a check is starting or running, stopping on an error.
 */
export function useAdminCompanies(enabled: boolean): UseQueryResult<AdminCompanies> {
  const polls = useRef(0);
  return useQuery({
    queryKey: COMPANIES_KEY,
    queryFn: () => apiClient.request("/v1/admin/companies", "get"),
    enabled,
    retry: false,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchInterval: (query) => {
      const n = polls.current + 1;
      const delay = query.state.status === "error" ? 0 : companiesPollDelay(query.state.data, n);
      polls.current = delay === 0 ? 0 : n;
      return delay;
    },
  });
}

/** `POST /v1/admin/companies`: a pending change; the list is read again whatever the answer (a 409 means it changed). */
export function useAddCompany(): UseMutationResult<AdminCompany, Error, NewCompany> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (body: NewCompany) => apiClient.request("/v1/admin/companies", "post", { body }),
    onSettled: () => queryClient.invalidateQueries({ queryKey: COMPANIES_KEY }),
  });
}

export interface CompanyTarget {
  readonly action: CompanyAction;
  readonly source: string;
  readonly board: string;
}

/** One row's Activate, Disable or Check. The client puts the board id in the path as one encoded segment (a Workday id has a `/`). */
function companyRequest({ action, source, board }: CompanyTarget): Promise<unknown> {
  const init = { params: { path: { source, board } } };
  if (action === "activate") return apiClient.request("/v1/admin/companies/{source}/{board}/activate", "post", init);
  if (action === "disable") return apiClient.request("/v1/admin/companies/{source}/{board}/disable", "post", init);
  return apiClient.request("/v1/admin/companies/{source}/{board}/check", "post", init);
}

/** Activate, Disable or Check; the list is read again after any answer, because the server's row is the truth. */
export function useCompanyAction(): UseMutationResult<unknown, Error, CompanyTarget> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: companyRequest,
    onSettled: () => queryClient.invalidateQueries({ queryKey: COMPANIES_KEY }),
  });
}

/** `PUT /v1/admin/sources/{source}/enabled`: answers the source, never a run, so both lists are read again. */
export function useSetSourceEnabled(): UseMutationResult<unknown, Error, { source: string; enabled: boolean }> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ source, enabled }) =>
      apiClient.request("/v1/admin/sources/{source}/enabled", "put", {
        params: { path: { source } },
        body: { enabled },
      }),
    onSettled: async () => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: COMPANIES_KEY }),
        queryClient.invalidateQueries({ queryKey: SOURCES_KEY }),
      ]);
    },
  });
}

/** The error's code from either body shape: `{error: {code}}` (the client's own `code`) or `{error: "<code>"}`. */
export function failureCodeOf(error: unknown): string | undefined {
  if (!(error instanceof ApiError)) return undefined;
  const raw = (error.body as { error?: unknown } | undefined)?.error;
  return typeof raw === "string" ? raw : error.code;
}

/** The JSON pointers (`/name`, `/source`, `/board`) a 400 `invalid` names; empty for any other error. */
export function fieldErrorsOf(error: unknown): readonly string[] {
  if (!(error instanceof ApiError) || error.status !== 400) return [];
  const fields = (error.body as { error?: { fields?: unknown } } | undefined)?.error?.fields;
  return Array.isArray(fields) ? fields.filter((f): f is string => typeof f === "string") : [];
}

/** The 409 body of a refused Check (`cooldown`, `running` or `disabled`), `undefined` for any other failure. */
export function checkConflictOf(error: unknown): CompanyConflict | undefined {
  if (!(error instanceof ApiError) || error.status !== 409) return undefined;
  const body = error.body as Partial<CompanyConflict> | undefined;
  const reason = body?.reason;
  return reason === "cooldown" || reason === "running" || reason === "disabled"
    ? { error: "conflict", reason, next_check_at: body?.next_check_at ?? null }
    : undefined;
}

/** The stand-in answers with a value, the real transport with a `Blob`; both end as a YAML blob. */
function asYaml(response: unknown): Blob {
  if (response instanceof Blob) return response;
  return new Blob([typeof response === "string" ? response : JSON.stringify(response)], { type: "application/yaml" });
}

/**
 * `GET /v1/admin/companies/export`: the pending changes as YAML, saved by the browser as `techlatam-pending-<date>.yaml`
 * (a Blob and an `<a download>`, as the account export does: nothing is rendered, nothing is kept).
 */
export async function exportPendingChanges(now: Date = new Date()): Promise<void> {
  const response = await (apiClient.request("/v1/admin/companies/export", "get", {
    responseType: "blob",
  }) as Promise<unknown>);
  const url = URL.createObjectURL(asYaml(response));
  const link = document.createElement("a");
  link.href = url;
  link.download = `techlatam-pending-${now.toISOString().slice(0, 10)}.yaml`;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  URL.revokeObjectURL(url);
}

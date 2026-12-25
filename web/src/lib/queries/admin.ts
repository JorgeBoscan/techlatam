"use client";

import type { InfiniteData, UseInfiniteQueryResult, UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { keepPreviousData, useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRef } from "react";

import { apiClient, ApiError, type ApiRequestInit, type DefinedMethods } from "@/lib/api-client";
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

/**
 * `POST /v1/admin/service/resume`: ends an open cost-ceiling pause (audited server side). The overview is read again
 * afterwards, because the metrics, not this answer, say whether the service now runs.
 */
export function useResumeService(): UseMutationResult<{ resumed: boolean }, Error, void> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: () => apiClient.request("/v1/admin/service/resume", "post"),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["admin", "metrics"] }),
  });
}

export type SettingsRefreshResult = operations["refreshSettings"]["responses"][200]["content"]["application/json"];

/** The one key every refresh press shares, so the result line can read the latest press without a prop. */
export const REFRESH_KEY = ["admin", "settings-refresh"] as const;

/**
 * `POST /v1/admin/settings/refresh`: reads the settings from the data repository and activates them if every file
 * passes (audited server side). The overview is read again afterwards, success or an answer that may have gone
 * through (5xx, no answer): the metrics say whether the manual pause is still on. A POST is never retried.
 */
export function useRefreshSettings(): UseMutationResult<SettingsRefreshResult, Error, void> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationKey: REFRESH_KEY,
    mutationFn: () => apiClient.request("/v1/admin/settings/refresh", "post"),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["admin", "metrics"] }),
    onError: (error) =>
      error instanceof ApiError && error.status < 500
        ? undefined
        : queryClient.invalidateQueries({ queryKey: ["admin", "metrics"] }),
  });
}

export type AdminUserList = operations["adminListUsers"]["responses"][200]["content"]["application/json"];
export type AdminUserRow = AdminUserList["items"][number];
export type AdminUserSuggestions =
  operations["adminSuggestUserEmails"]["responses"][200]["content"]["application/json"];
export type AdminBanResult = operations["adminBanUser"]["responses"][200]["content"]["application/json"];
export type UserTab = NonNullable<NonNullable<operations["adminListUsers"]["parameters"]["query"]>["status"]>;

/** Fewer characters than this and the server answers 400 (and writes no suggestion for it). */
export const SUGGEST_MIN_CHARS = 2;

/**
 * `GET /v1/admin/users`, one tab, one email prefix and optionally only the accounts created today, paged by
 * `next_cursor`. Every call is audited (`users.list`), so no automatic retries or refetches; the previous page of
 * results stays on screen while the next tab loads.
 */
export function useAdminUsers(
  status: UserTab,
  q: string,
  enabled: boolean,
  createdToday = false,
): UseInfiniteQueryResult<InfiniteData<AdminUserList, string | undefined>> {
  return useInfiniteQuery({
    queryKey: ["admin", "users", "list", status, q, createdToday],
    queryFn: ({ pageParam }: { pageParam: string | undefined }) =>
      apiClient.request("/v1/admin/users", "get", {
        params: {
          query: {
            status,
            ...(q ? { q } : {}),
            ...(createdToday ? { created: "today" as const } : {}),
            ...(pageParam ? { cursor: pageParam } : {}),
          },
        },
      }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last: AdminUserList) => last.next_cursor ?? undefined,
    enabled,
    retry: false,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
    placeholderData: keepPreviousData,
  });
}

/**
 * `GET /v1/admin/users/suggest`: ids and emails only. Each request is audited and rate limited (429), so the caller
 * debounces; an answer is reused for a minute and nothing is retried.
 */
export function useAdminUserSuggestions(prefix: string): UseQueryResult<AdminUserSuggestions> {
  const q = prefix.trim();
  return useQuery({
    queryKey: ["admin", "users", "suggest", q.toLowerCase()],
    queryFn: () => apiClient.request("/v1/admin/users/suggest", "get", { params: { query: { q } } }),
    enabled: q.length >= SUGGEST_MIN_CHARS,
    retry: false,
    staleTime: 60_000,
    refetchOnWindowFocus: false,
  });
}

/** What the dialog sends and which action it is for. */
export interface BanVariables {
  readonly id: string;
  readonly reason: string;
  readonly action: "ban" | "unban";
}

const USERS_LIST_KEY = ["admin", "users", "list"] as const;

/** `POST /v1/admin/users/{id}/ban` or `/unban`; the list (rows and tab counts) is read again afterwards. */
export function useBanAction(): UseMutationResult<AdminBanResult | { user: AdminUserRow }, Error, BanVariables> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id, reason, action }: BanVariables) =>
      apiClient.request(action === "ban" ? "/v1/admin/users/{id}/ban" : "/v1/admin/users/{id}/unban", "post", {
        params: { path: { id } },
        body: { reason },
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: USERS_LIST_KEY }),
    // 409: the account's status already changed (another admin got there first); the dialog says so and the list is
    // read again, so the row and the tab counts show the server's current state.
    onError: (error) =>
      error instanceof ApiError && error.status === 409
        ? queryClient.invalidateQueries({ queryKey: USERS_LIST_KEY })
        : undefined,
  });
}

/** What the grant dialog sends: the account, whether to give or take the pass, and the optional audit note. */
export interface GrantVariables {
  readonly id: string;
  readonly action: "grant" | "revoke" | "letIn";
  readonly note: string;
}

/**
 * The client types a request body only for a required `requestBody`; the note is optional in the contract, so the
 * init is asserted here. A missing note sends no body at all.
 */
function grantInit<
  P extends "/v1/admin/users/{id}/ai-grant" | "/v1/admin/users/{id}/let-in",
  M extends DefinedMethods<P>,
>(id: string, note: string): ApiRequestInit<P, M> {
  return { params: { path: { id } }, ...(note ? { body: { note } } : {}) } as unknown as ApiRequestInit<P, M>;
}

/** The request of one grant-dialog action: the AI pass, taken or given, or letting a waitlisted account in. */
function grantRequest({ id, action, note }: GrantVariables): Promise<unknown> {
  if (action === "letIn") {
    return apiClient.request(
      "/v1/admin/users/{id}/let-in",
      "post",
      grantInit<"/v1/admin/users/{id}/let-in", "post">(id, note),
    );
  }
  const path = "/v1/admin/users/{id}/ai-grant";
  return action === "grant"
    ? apiClient.request(path, "put", grantInit<typeof path, "put">(id, note))
    : apiClient.request(path, "delete", grantInit<typeof path, "delete">(id, note));
}

/**
 * `PUT` or `DELETE /v1/admin/users/{id}/ai-grant`: the pass through the AI run's eligibility gate. Either is a no-op on
 * the server when there is nothing to change, so a repeat is safe; the list is read again so the marker follows. A
 * let-in (`POST /v1/admin/users/{id}/let-in`) shares the dialog; its 409 (the account is no longer waitlisted) reads
 * the list again too, so the row shows its real status.
 */
export function useGrantAction(): UseMutationResult<unknown, Error, GrantVariables> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: grantRequest,
    onSuccess: () => queryClient.invalidateQueries({ queryKey: USERS_LIST_KEY }),
    onError: (error) =>
      error instanceof ApiError && error.status === 409
        ? queryClient.invalidateQueries({ queryKey: USERS_LIST_KEY })
        : undefined,
  });
}

/** `POST /v1/admin/users/{id}/reset`: deletes the account's data and keeps the account; the list is read again. */
export function useResetAction(): UseMutationResult<{ user: AdminUserRow }, Error, { readonly id: string }> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({ id }: { readonly id: string }) =>
      apiClient.request("/v1/admin/users/{id}/reset", "post", { params: { path: { id } } }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: USERS_LIST_KEY }),
  });
}

/** What the support view of a profile sends: the user and the reason (1 to 500 characters, trimmed by the dialog). */
export interface OpenProfileVariables {
  readonly id: string;
  readonly reason: string;
}

export type AdminUserProfile = operations["adminOpenUserProfile"]["responses"][200]["content"]["application/json"];

/**
 * `POST /v1/admin/users/{id}/profile` (F11): the stored profile, for a reason, audited by the server. A mutation, never
 * a query, with `gcTime: 0` and no cache write, so neither the profile (`data`) nor the reason (`variables`) outlives
 * the flow: the caller reads `data` from `mutate`'s callback and calls `reset()` when the view closes.
 */
export function useOpenUserProfile(): UseMutationResult<AdminUserProfile, Error, OpenProfileVariables> {
  return useMutation({
    gcTime: 0,
    mutationFn: ({ id, reason }: OpenProfileVariables) =>
      apiClient.request("/v1/admin/users/{id}/profile", "post", { params: { path: { id } }, body: { reason } }),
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

export type AdminSources = operations["listAdminSources"]["responses"][200]["content"]["application/json"];
export type AdminSourceStatus = AdminSources["sources"][number];
export type AdminSourceRerun = operations["rerunAdminSource"]["responses"][202]["content"]["application/json"];
export type AdminSourceRerunConflict = operations["rerunAdminSource"]["responses"][409]["content"]["application/json"];

export const SOURCES_KEY = ["admin", "sources"] as const;

const POLL_START_MS = 3000;
const POLL_FACTOR = 1.5;
const POLL_MAX_MS = 10_000;

/** A source whose run is on its way or in progress: a queued re-run not yet running, a running one, or an unfinished row. */
export function isBusy(s: AdminSourceStatus): boolean {
  if (!s.enabled) return false;
  if (s.rerun?.state === "starting" || s.rerun?.state === "running") return true;
  return s.run?.finished_at === null && s.run.status !== "interrupted";
}

/**
 * How long to wait before reading the sources again while one is starting or running: 3 s, then a little longer each
 * time (3, 4.5, 6.75, then 10 s at most); 0, which TanStack Query reads as "stop", when none is. `polls` is how many
 * answers came back since the page began asking. Never faster than 3 s.
 */
export function sourcesPollDelay(data: AdminSources | undefined, polls: number): number {
  return data?.sources.some(isBusy) ? backoffDelay(polls) : 0;
}

/** The wait before the `polls`-th read in a row: 3 s, 4.5, 6.75, then 10 s at most (the Companies page uses it too). */
export function backoffDelay(polls: number): number {
  return Math.min(POLL_START_MS * POLL_FACTOR ** Math.max(polls - 1, 0), POLL_MAX_MS);
}

/**
 * `GET /v1/admin/sources`, the Sources tab. Every call is audited (`sources.view`): no automatic retries, no refetch on
 * focus, and it asks again only while a source is starting or running (`sourcesPollDelay`), and stops on an error.
 */
export function useAdminSources(enabled: boolean): UseQueryResult<AdminSources> {
  const polls = useRef(0);
  return useQuery({
    queryKey: SOURCES_KEY,
    queryFn: () => apiClient.request("/v1/admin/sources", "get"),
    enabled,
    retry: false,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchInterval: (query) => {
      const n = polls.current + 1;
      const delay = query.state.status === "error" ? 0 : sourcesPollDelay(query.state.data, n);
      polls.current = delay === 0 ? 0 : n;
      return delay;
    },
  });
}

export type AdminSourceFailures = operations["getAdminSourceFailures"]["responses"][200]["content"]["application/json"];

/**
 * `GET /v1/admin/sources/{source}/failures`, the failure dialog. Asks only while a source is chosen, once per opening
 * (each call is audited: no retries, no refetch, nothing kept after the dialog closes).
 */
export function useAdminSourceFailures(source: string | undefined): UseQueryResult<AdminSourceFailures> {
  return useQuery({
    queryKey: ["admin", "source-failures", source ?? ""],
    queryFn: () =>
      apiClient.request("/v1/admin/sources/{source}/failures", "get", { params: { path: { source: source ?? "" } } }),
    enabled: source !== undefined,
    retry: false,
    staleTime: 0,
    gcTime: 0,
    refetchOnWindowFocus: false,
  });
}

/**
 * `POST /v1/admin/sources/{source}/rerun`. The list is read again after a 202 and after a 409, because the server's
 * `next_rerun_at` is the truth; the 409 body (`reason`, `next_rerun_at`) is on the thrown `ApiError` (`rerunConflictOf`).
 */
export function useRerunSource(): UseMutationResult<AdminSourceRerun, Error, string> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (source: string) =>
      apiClient.request("/v1/admin/sources/{source}/rerun", "post", { params: { path: { source } } }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: SOURCES_KEY }),
    onError: (error) =>
      error instanceof ApiError && error.status === 409
        ? queryClient.invalidateQueries({ queryKey: SOURCES_KEY })
        : undefined,
  });
}

/** The 409 body of a refused re-run (`cooldown`, `running` or `disabled`), `undefined` for any other failure. */
export function rerunConflictOf(error: unknown): AdminSourceRerunConflict | undefined {
  if (!(error instanceof ApiError) || error.status !== 409) return undefined;
  const body = error.body as Partial<AdminSourceRerunConflict> | undefined;
  const reason = body?.reason;
  return reason === "cooldown" || reason === "running" || reason === "disabled"
    ? { error: "conflict", reason, next_rerun_at: body?.next_rerun_at ?? null }
    : undefined;
}

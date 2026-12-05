"use client";

import type { QueryClient, UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useParams } from "next/navigation";

import type { DiscardReason } from "@/components/app/job/discard-reasons";
import { isSupportedLocale } from "@/i18n/locales";
import { apiClient, ApiError } from "@/lib/api-client";
import { applicationsListPrefix, type JobListFilters, jobsListPrefix, keys } from "@/lib/queries/keys";
import type { components, operations } from "@/types/api";

type Job = components["schemas"]["Job"];
type ApplicationStatus = components["schemas"]["ApplicationStatus"];
type ListJobsResponse = operations["listJobs"]["responses"][200]["content"]["application/json"];
type UpdateStatusResponse = operations["updateJobStatus"]["responses"][200]["content"]["application/json"];

type JobListQuery = NonNullable<operations["listJobs"]["parameters"]["query"]>;

const JOB_LIST_QUERY_FIELDS = [
  "status",
  "q",
  "sort",
  "work_mode",
  "role_family",
  "seniority",
  "employment_type",
  "language",
  "min_salary",
] as const satisfies readonly (keyof JobListFilters)[];

/**
 * The site language of the current `[locale]` route, sent as `locale` so `analysis.why` is written in it.
 * Undefined outside a locale route (the server then answers in English).
 */
export function useRouteLocale(): string | undefined {
  // Typed non-null, but null outside the app router (unit tests render hooks without it).
  const params = useParams() as ReturnType<typeof useParams> | null;
  const value = params?.["locale"];
  return typeof value === "string" && isSupportedLocale(value) ? value : undefined;
}

function toJobListQuery(filters: JobListFilters, cursor: string | undefined, locale?: string): JobListQuery {
  // `exactOptionalPropertyTypes` means an optional field set to `undefined`
  // is a different (invalid) type than the field being absent, so this
  // builds the query by only assigning fields that are actually present.
  // A loop over the known field names (rather than one `if` per field)
  // keeps this function's complexity flat as fields are added.
  const query: Record<string, unknown> = {};
  for (const field of JOB_LIST_QUERY_FIELDS) {
    // eslint-disable-next-line security/detect-object-injection -- `field` comes from the fixed list above, never request input.
    const value = filters[field];
    if (value !== undefined) {
      // eslint-disable-next-line security/detect-object-injection -- see above.
      query[field] = value;
    }
  }
  if (cursor !== undefined) query["cursor"] = cursor;
  if (locale !== undefined) query["locale"] = locale;
  return query;
}

/** What the first page says about the whole result (total, Today tab counts, freshness, eligibility country). */
export type JobListMeta = Pick<ListJobsResponse, "total" | "counts" | "updated_at" | "country">;

export interface JobListResult {
  jobs: Job[];
  meta: JobListMeta;
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  fetchNextPage: () => Promise<unknown>;
  isLoading: boolean;
  error: Error | null;
}

/**
 * The Today list (FR-034): pages accumulate via `useInfiniteQuery`,
 * `next_cursor` drives `getNextPageParam`, and a `null`/absent cursor
 * ends the list — exactly what the mock's three-plus pages exist to
 * prove (T027/T028).
 */
function listMeta(first: ListJobsResponse | undefined): JobListMeta {
  return {
    ...(first?.total === undefined ? {} : { total: first.total }),
    ...(first?.counts ? { counts: first.counts } : {}),
    ...(first?.updated_at ? { updated_at: first.updated_at } : {}),
    ...(first?.country ? { country: first.country } : {}),
  };
}

export function useJobList(filters: JobListFilters = {}): JobListResult {
  const locale = useRouteLocale();
  const query = useInfiniteQuery({
    queryKey: keys.jobs.list(filters, locale),
    queryFn: ({ pageParam }: { pageParam: string | undefined }) =>
      apiClient.request("/v1/jobs", "get", { params: { query: toJobListQuery(filters, pageParam, locale) } }),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage: ListJobsResponse) => lastPage.next_cursor ?? undefined,
  });

  const jobs: Job[] = query.data?.pages.flatMap((page) => page.jobs) ?? [];

  const meta = listMeta(query.data?.pages[0]);

  return {
    jobs,
    meta,
    hasNextPage: query.hasNextPage,
    isFetchingNextPage: query.isFetchingNextPage,
    fetchNextPage: query.fetchNextPage,
    isLoading: query.isLoading,
    error: query.error,
  };
}

function findJobInListCaches(queryClient: QueryClient, id: string): Job | undefined {
  const cached = queryClient.getQueriesData<{ pages: ListJobsResponse[] }>({ queryKey: jobsListPrefix });
  for (const [, data] of cached) {
    const found = data?.pages.flatMap((page) => page.jobs).find((job) => job.id === id);
    if (found) return found;
  }
  return undefined;
}

// A 4xx (404 chief among them, T078's "an id absent from the fixtures"
// state) won't exist on a second or third attempt either, so retrying it
// only stalls the "not found" message behind several seconds of spinner
// (observed: ~1s+2s+4s of retries before settling, review cycle 5 finding
// 4). Scoped to that status range, not every error: a 5xx or a network
// blip is exactly the kind of transient failure `useJobList` (same file,
// unchanged) still retries, and this query shouldn't lose that resilience
// just because its 404 case needed a different answer.
function isRetryableJobError(error: unknown): boolean {
  return !(error instanceof ApiError && error.status >= 400 && error.status < 500);
}

/**
 * The job detail view. Seeded from whatever Today list already holds the
 * job (`findJobInListCaches`), so opening a job from Today does not show
 * a spinner for data already in hand.
 */
export function useJob(id: string): UseQueryResult<Job> {
  const queryClient = useQueryClient();
  const locale = useRouteLocale();
  return useQuery({
    queryKey: keys.jobs.detail(id, locale),
    queryFn: () =>
      apiClient.request("/v1/jobs/{id}", "get", { params: { path: { id }, ...(locale ? { query: { locale } } : {}) } }),
    initialData: () => findJobInListCaches(queryClient, id),
    retry: (count, error) => isRetryableJobError(error) && count < 3,
  });
}

interface SetJobStatusInput {
  id: string;
  status: ApplicationStatus;
  /** Only with `discarded`. */
  reason?: DiscardReason;
}

interface SetJobStatusContext {
  previousStatuses: Record<string, ApplicationStatus> | undefined;
  jobId: string;
  version: number;
}

// Guards the rollback below against the "two status changes for the same
// job in flight" edge case (T030): only the most recent mutation for a
// given job id is allowed to roll it back, so an older request's failure
// can never clobber a newer optimistic value.
const pendingStatusVersion = new Map<string, number>();

/**
 * The one mutation that matters (T029/T030): it invalidates Today's list,
 * the job detail and My applications together, which is FR-039. Optimistic
 * because the user expects immediate feedback moving a job between
 * statuses; rolls back on error.
 */
export function useSetJobStatus(): UseMutationResult<
  UpdateStatusResponse,
  Error,
  SetJobStatusInput,
  SetJobStatusContext
> {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: ({ id, status, reason }: SetJobStatusInput) =>
      apiClient.request("/v1/jobs/{id}/status", "patch", {
        params: { path: { id } },
        body: { status, ...(status === "discarded" && reason ? { reason } : {}) },
      }),
    onMutate: ({ id, status }): SetJobStatusContext => {
      const version = (pendingStatusVersion.get(id) ?? 0) + 1;
      pendingStatusVersion.set(id, version);
      const previousStatuses = queryClient.getQueryData<Record<string, ApplicationStatus>>(keys.me.jobStatuses());
      // "new" clears the user's status (the API deletes the row), so the optimistic map drops the key.
      queryClient.setQueryData<Record<string, ApplicationStatus>>(keys.me.jobStatuses(), (old = {}) => {
        const next = { ...old, [id]: status };
        if (status === "new") Reflect.deleteProperty(next, id);
        return next;
      });
      return { previousStatuses, jobId: id, version };
    },
    onError: (_error, _variables, context) => {
      if (context && pendingStatusVersion.get(context.jobId) === context.version) {
        queryClient.setQueryData(keys.me.jobStatuses(), context.previousStatuses);
      }
    },
    onSettled: (_data, _error, variables) => {
      void queryClient.invalidateQueries({ queryKey: jobsListPrefix });
      void queryClient.invalidateQueries({ queryKey: keys.jobs.detail(variables.id) });
      void queryClient.invalidateQueries({ queryKey: applicationsListPrefix });
    },
  });
}

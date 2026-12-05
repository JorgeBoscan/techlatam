"use client";

import { useQuery } from "@tanstack/react-query";

import { APPLICATION_STATUS_ORDER, CLOSED_STATUSES } from "@/components/app/applications/status";
import { apiClient } from "@/lib/api-client";
import { useRouteLocale } from "@/lib/queries/jobs";
import { type ApplicationsFilters, keys } from "@/lib/queries/keys";
import type { components } from "@/types/api";

type Job = components["schemas"]["Job"];
type ApplicationStatus = components["schemas"]["ApplicationStatus"];

// The contract's own page-size ceiling (api/openapi.yaml, `Limit` schema:
// `maximum: 100`), not a number we chose. There is no status-filtered
// endpoint to page through instead (see the hook's own comment below), so
// a user with more than 100 Today jobs silently loses the overflow from
// My applications until the read side below lands. Undocumented until
// review cycle 1, finding 4 — now documented here.
const APPLICATIONS_FETCH_LIMIT = 100;

/**
 * Search (T084) is case- and accent-insensitive: Spanish and Portuguese
 * titles carry accents ("José"), and a naive `.toLowerCase()` comparison
 * (what this function replaced) never matches an unaccented query
 * against one. `normalize("NFD")` decomposes each accented character
 * into its base letter plus a separate combining-mark codepoint, which
 * the following `replace` then strips — leaving only the base letters
 * to compare.
 */
const COMBINING_DIACRITICAL_MARKS = /[̀-ͯ]/g;

export function normalizeForSearch(value: string): string {
  return value.normalize("NFD").replace(COMBINING_DIACRITICAL_MARKS, "").toLowerCase();
}

/**
 * The stand-in's status map, loaded only when the build enables the mock.
 *
 * There is no `GET` endpoint for application statuses (see
 * `keys.me.jobStatuses()`), so this reads the mock store directly rather
 * than going through `apiClient`. The `import()` sits behind the inlined
 * `NEXT_PUBLIC_API_MOCK` literal (pinned in `next.config.ts`) so the
 * whole branch is statically dead in a production build and the bundler
 * never pulls `api-mock/**` — fixtures included — into it, lazily or
 * otherwise (C-011; `scripts/check-no-job-text.ts` enforces it).
 */
function mockJobStatuses(): Promise<Record<string, ApplicationStatus>> {
  if (process.env.NEXT_PUBLIC_API_MOCK === "1") {
    return import("@/lib/api-mock/store").then((store) => store.getMockJobStatuses());
  }
  return Promise.resolve({});
}

/**
 * My applications (FR-038/FR-039). There is no `GET` endpoint in the
 * current contract for "my jobs by application status" — see
 * `keys.ts`'s `me.jobStatuses()` comment for the gap. This hook composes
 * two things the contract does provide: `GET /v1/jobs` (status=all, a
 * wide page) for job data, and the client-tracked status map that
 * `useSetJobStatus` (`queries/jobs.ts`) writes on every status change and
 * the mock store seeds (`getMockJobStatuses`). That composition is what
 * makes the three-way invalidation testable here and now; the maintainer
 * may want a dedicated endpoint later.
 */
export interface ApplicationsResult {
  applications: { job: Job; status: ApplicationStatus }[];
  isLoading: boolean;
  error: Error | null;
}

export function useApplications(filters: ApplicationsFilters = {}): ApplicationsResult {
  const statusesQuery = useQuery({
    queryKey: keys.me.jobStatuses(),
    // Reads the mock store's status map directly (review cycle 1, finding
    // 1) — there is no `GET` endpoint for it, so this is not a network
    // call through `apiClient`, the same category as `setMockRole`. The
    // map's lifetime is pinned in `query-provider.tsx`'s `setQueryDefaults`
    // (finding 2), not here.
    // Guard against reading mock state on the production path (review
    // cycle 2, note 2) — harmless today since fixture ids never match
    // real ids, but a real build must not touch the mock store at all.
    queryFn: mockJobStatuses,
    staleTime: Number.POSITIVE_INFINITY,
  });

  // The request never varies by `filters` — it always asks for every
  // status at the contract's page-size ceiling, then filters client-side
  // below — so the query key must not vary by `filters` either (review
  // cycle 1, finding 4): keying on filters the fetch ignores produced one
  // duplicate cache entry, and one duplicate fetch, per filter
  // combination.
  const locale = useRouteLocale();
  const jobsQuery = useQuery({
    queryKey: keys.applications.list({}, locale),
    queryFn: () =>
      apiClient.request("/v1/jobs", "get", {
        params: {
          query: {
            status: "all",
            application_status: [...APPLICATION_STATUS_ORDER],
            limit: APPLICATIONS_FETCH_LIMIT,
            ...(locale ? { locale } : {}),
          },
        },
      }),
  });

  const statuses = statusesQuery.data ?? {};
  const search = filters.q ? normalizeForSearch(filters.q) : undefined;

  const applications: { job: Job; status: ApplicationStatus }[] = (jobsQuery.data?.jobs ?? [])
    .map((job) => ({ job, status: statuses[job.id] }))
    .filter((entry): entry is { job: Job; status: ApplicationStatus } => {
      if (!entry.status) return false;
      if (!filters.showClosed && CLOSED_STATUSES.includes(entry.status)) return false;
      if (filters.status && filters.status.length > 0 && !filters.status.includes(entry.status)) return false;
      if (
        search &&
        !normalizeForSearch(entry.job.title).includes(search) &&
        !normalizeForSearch(entry.job.company).includes(search)
      ) {
        return false;
      }
      return true;
    });

  return {
    applications,
    isLoading: jobsQuery.isLoading || statusesQuery.isLoading,
    error: jobsQuery.error ?? statusesQuery.error,
  };
}

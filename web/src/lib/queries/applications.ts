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
// endpoint to page through instead, so a user with more than 100 statused
// jobs silently loses the overflow from My applications.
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
 * My applications (FR-038/FR-039): `GET /v1/jobs` with `status=all` and every `application_status`, at the contract's
 * page-size ceiling. Each job carries the user's own `status`, which groups it here; a job without one is not listed.
 */
export interface ApplicationsResult {
  applications: { job: Job; status: ApplicationStatus }[];
  isLoading: boolean;
  error: Error | null;
}

export function useApplications(filters: ApplicationsFilters = {}): ApplicationsResult {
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

  const search = filters.q ? normalizeForSearch(filters.q) : undefined;

  const applications: { job: Job; status: ApplicationStatus }[] = (jobsQuery.data?.jobs ?? [])
    .map((job) => ({ job, status: job.status }))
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
    isLoading: jobsQuery.isLoading,
    error: jobsQuery.error,
  };
}

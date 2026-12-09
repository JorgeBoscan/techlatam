import type { components } from "@/types/api";

type ApplicationStatus = components["schemas"]["ApplicationStatus"];

// The query-key scheme every signed-in screen inherits (T029). Keys are
// functions, never string literals — a grep for a literal query key
// anywhere outside this file should find nothing (Review Guidance #4).
//
// Normalisation (T029 edge case): filters go through `normalize*` below
// before becoming part of a key, so two semantically identical filter
// objects — different property order, an omitted field vs. its default,
// the same multi-select array in a different order — hash to the same
// key. TanStack Query's default key hashing already sorts object
// property order for us; what it does NOT do is treat an omitted field
// as equal to an explicit default, or ignore array element order, so
// `normalize*` exists to produce one canonical object for those two
// cases before the key is built.
//
// Invalidation relationships (not derivable from the key shapes, so
// written down here): a job status change (`useSetJobStatus`,
// `queries/jobs.ts`) invalidates `jobs.list`, `jobs.detail(id)` and
// `applications.list` together — that is FR-039, and it is wired in
// exactly one place. A profile or preferences write invalidates its own
// key and `me.session()` (the session response carries the computed
// `onboarding` flags). Account deletion clears the whole cache rather
// than invalidating individual keys.

export interface JobListFilters {
  status?: "new" | "saved" | "all";
  q?: string;
  sort?: "match" | "newest" | "salary";
  work_mode?: string[];
  role_family?: string[];
  seniority?: string[];
  employment_type?: string[];
  language?: string[];
  min_salary?: number;
}

const JOB_LIST_ARRAY_FILTERS = ["work_mode", "role_family", "seniority", "employment_type", "language"] as const;

function normalizeJobListFilters(filters: JobListFilters): Record<string, unknown> {
  const normalized: Record<string, unknown> = {
    status: filters.status ?? "all",
    sort: filters.sort ?? "match",
  };
  if (filters.q) normalized["q"] = filters.q;
  if (filters.min_salary !== undefined) normalized["min_salary"] = filters.min_salary;
  for (const key of JOB_LIST_ARRAY_FILTERS) {
    // eslint-disable-next-line security/detect-object-injection -- `key` comes from the fixed `JOB_LIST_ARRAY_FILTERS` list above, never request input.
    const value = filters[key];
    // Array-valued filters are order-insensitive (T029 edge case):
    // selecting the same two languages in a different order must not
    // miss the cache, so the array is sorted before it becomes part of
    // the key. An empty array is treated the same as an omitted filter.
    if (value && value.length > 0) {
      // eslint-disable-next-line security/detect-object-injection -- see above.
      normalized[key] = [...value].sort((a, b) => a.localeCompare(b));
    }
  }
  return normalized;
}

export interface ApplicationsFilters {
  status?: ApplicationStatus[];
  showClosed?: boolean;
  q?: string;
}

function normalizeApplicationsFilters(filters: ApplicationsFilters): Record<string, unknown> {
  const normalized: Record<string, unknown> = {
    showClosed: filters.showClosed ?? false,
  };
  if (filters.q) normalized["q"] = filters.q;
  if (filters.status && filters.status.length > 0) {
    normalized["status"] = [...filters.status].sort((a, b) => a.localeCompare(b));
  }
  return normalized;
}

export const keys = {
  jobs: {
    // `locale` is the language of `analysis.why`; it is part of the key so a language switch refetches.
    list: (filters: JobListFilters = {}, locale?: string) =>
      ["jobs", "list", { ...normalizeJobListFilters(filters), ...(locale ? { locale } : {}) }] as const,
    detail: (id: string, locale?: string): readonly string[] =>
      locale ? ["jobs", "detail", id, locale] : ["jobs", "detail", id],
  },
  applications: {
    list: (filters: ApplicationsFilters = {}, locale?: string) =>
      ["applications", "list", { ...normalizeApplicationsFilters(filters), ...(locale ? { locale } : {}) }] as const,
  },
  oauth: {
    request: (id: string) => ["oauth", "request", id] as const,
  },
  me: {
    session: () => ["me", "session"] as const,
    /**
     * `GET /v1/me/settings` (WP22's account locale/theme read), kept
     * deliberately separate from `session()` even though both return
     * the same `Session` shape: binding a second `queryFn` to
     * `session()`'s key made that key's shared query state (fetched by
     * `useSession`, `queries/me.ts`) go to `error` whenever the
     * settings read failed, taking the whole signed-in shell's session
     * down with it (WP22 review cycle 1, finding 2). One key per
     * endpoint; `useAccountLocale`/`useAccountTheme` additionally
     * write a successful write-mutation's response into `session()`
     * too, matching what `GET /v1/me` would have returned.
     */
    settings: () => ["me", "settings"] as const,
    profile: () => ["me", "profile"] as const,
    preferences: () => ["me", "preferences"] as const,
    tokens: () => ["me", "tokens"] as const,
    /**
     * Not fetched from the network — there is no `GET` endpoint in the
     * current contract for "my jobs by application status" (`api.d.ts`
     * only has `GET /v1/jobs`, which filters by Today's New/Saved/All,
     * not by `ApplicationStatus`). This key holds the client-tracked
     * status of every job the user has moved: seeded from the mock
     * store's `getMockJobStatuses()` (`api-mock/store.ts`) and written by
     * `useSetJobStatus` (`queries/jobs.ts`); `useApplications`
     * (`queries/applications.ts`) reads it to group jobs by status. See
     * the WP06 handover note — this is a real contract gap for the
     * maintainer, not a local workaround for a shape that exists. Its
     * `gcTime` is pinned to `Infinity` in `query-provider.tsx` — it is
     * state, not a GET cache, and must survive navigation within a
     * session (review cycle 1, finding 2).
     */
    jobStatuses: () => ["me", "jobStatuses"] as const,
  },
};

// Prefixes used to invalidate a whole family regardless of its filters
// (TanStack Query matches `invalidateQueries` by key prefix).
export const jobsListPrefix = ["jobs", "list"] as const;
export const applicationsListPrefix = ["applications", "list"] as const;

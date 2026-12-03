import type { EmploymentType, Language, RoleFamily, Seniority, WorkMode } from "@/lib/job-taxonomy";

/**
 * The Today tab (FR-032). Distinct from `ApplicationStatus` — see
 * `keys.ts`'s `JobListFilters.status` comment, which this type mirrors.
 */
export type TodayTab = "new" | "saved" | "all";

/** F9's sort options (FR-033), in `keys.ts`'s `JobListFilters.sort` shape. */
export type TodaySort = "match" | "newest" | "salary";

/**
 * The six filter dimensions F9 names, held as one object so desktop and
 * phone render the same state (T072's "one state object drives both
 * layouts"). Facet arrays hold taxonomy values from
 * `api-mock/fixtures/jobs.ts` — the mission's only present-day source for
 * "the available options are data, not a hardcoded list" (Review
 * Guidance #9); see this WP's handover note on why that module, not a
 * literal array, is the source.
 */
export interface TodayFacetFilters {
  readonly workMode: readonly WorkMode[];
  readonly roleFamily: readonly RoleFamily[];
  readonly seniority: readonly Seniority[];
  readonly employmentType: readonly EmploymentType[];
  readonly language: readonly Language[];
  readonly onlySalaried: boolean;
  readonly minSalary: number | undefined;
}

export const EMPTY_FACET_FILTERS: TodayFacetFilters = {
  workMode: [],
  roleFamily: [],
  seniority: [],
  employmentType: [],
  language: [],
  onlySalaried: false,
  minSalary: undefined,
};

/** The whole of Today's query-relevant state: tab + sort + the six filters. */
export interface TodayState {
  readonly tab: TodayTab;
  readonly sort: TodaySort;
  readonly filters: TodayFacetFilters;
}

export const DEFAULT_TODAY_STATE: TodayState = {
  tab: "new",
  sort: "match",
  filters: EMPTY_FACET_FILTERS,
};

/** True when at least one of the six filter dimensions is active. */
export function hasActiveFilters(filters: TodayFacetFilters): boolean {
  return (
    filters.workMode.length > 0 ||
    filters.roleFamily.length > 0 ||
    filters.seniority.length > 0 ||
    filters.employmentType.length > 0 ||
    filters.language.length > 0 ||
    filters.onlySalaried ||
    filters.minSalary !== undefined
  );
}

/** Count of active filter dimensions, shown on the phone Filters button (T072). */
export function activeFilterCount(filters: TodayFacetFilters): number {
  return (
    (filters.workMode.length > 0 ? 1 : 0) +
    (filters.roleFamily.length > 0 ? 1 : 0) +
    (filters.seniority.length > 0 ? 1 : 0) +
    (filters.employmentType.length > 0 ? 1 : 0) +
    (filters.language.length > 0 ? 1 : 0) +
    (filters.onlySalaried || filters.minSalary !== undefined ? 1 : 0)
  );
}

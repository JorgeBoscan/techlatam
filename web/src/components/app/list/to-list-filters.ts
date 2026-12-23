import type { JobListFilters } from "@/lib/queries/keys";

import type { TodayState } from "./types";

const MONTHS_PER_YEAR = 12;

/** The user types USD a month; the contract's `min_salary` is USD a year (2.0.0). */
function yearlyMinSalary(filters: TodayState["filters"]): number | undefined {
  return filters.minSalary === undefined ? undefined : filters.minSalary * MONTHS_PER_YEAR;
}

/**
 * Builds the `JobListFilters` WP06's `useJobList`/`keys.jobs.list`
 * already know how to turn into a normalised query key (Review
 * Guidance #1) — this function never constructs a key itself, only the
 * filters object `keys.ts` expects.
 */
export function toListFilters(state: TodayState): JobListFilters {
  const minSalary = yearlyMinSalary(state.filters);
  return {
    status: state.tab,
    sort: state.sort,
    work_mode: state.filters.workMode as string[],
    role_family: state.filters.roleFamily as string[],
    seniority: state.filters.seniority as string[],
    employment_type: state.filters.employmentType as string[],
    language: state.filters.language as string[],
    ...(minSalary !== undefined && { min_salary: minSalary }),
    ...(state.filters.onlySalaried && { has_salary: true }),
  };
}

/**
 * The baseline, unfiltered view of one tab — same tab and sort, no facet
 * filters. Used only to tell "no jobs at all" apart from "no matches for
 * these filters" (T075 edge case): both looks identical from the primary
 * query alone, so this is the signal that distinguishes them. Still goes
 * through `useJobList`/`keys.jobs.list` like every other call — not a
 * new key, just a different (already-supported) filter shape.
 */
export function toBaselineListFilters(state: TodayState): JobListFilters {
  return { status: state.tab, sort: state.sort };
}

import type { components } from "@/types/api";

import { hasActiveFilters, type TodayFacetFilters, type TodayTab } from "./types";

type Job = components["schemas"]["Job"];

export type ListErrorKind = "paused" | "notImplemented" | "generic";

export type ListUiState =
  | { readonly kind: "loading" }
  | { readonly kind: "error"; readonly errorKind: ListErrorKind }
  | { readonly kind: "profile-incomplete" }
  | { readonly kind: "no-jobs-at-all" }
  | { readonly kind: "no-matches" }
  | { readonly kind: "no-saved" }
  | { readonly kind: "populated" };

export interface DeriveListStateInput {
  readonly tab: TodayTab;
  readonly filters: TodayFacetFilters;
  readonly onboardingDone: boolean;
  readonly isLoading: boolean;
  readonly errorKind: ListErrorKind | undefined;
  readonly jobs: readonly Job[];
  /** The same tab/sort with no facet filters — `undefined` while it hasn't been asked for yet. */
  readonly baseline: { readonly isLoading: boolean; readonly jobs: readonly Job[] } | undefined;
}

/**
 * The one place every one of Today's "what does the list look like right
 * now" branches is decided (T075: "derive the states in one place").
 * Review Guidance #2/#3 are both about this function: an error must
 * never fall into an empty-looking branch, and the four empty states
 * must be reachable only through the exact conditions documented below.
 *
 * Precedence, in order (also the edge cases T075 names):
 *   1. `error` always wins — a failed request is never "no jobs" (a
 *      list that says that on a failed request would be a lie).
 *   2. `loading` — the first page hasn't resolved yet.
 *   3. `populated` — the primary query has at least one job.
 *   4. Saved tab, empty: always `no-saved`, regardless of active
 *      filters (T075 edge case: unsaving the last job during this
 *      session still shows "nothing saved", never "no matches").
 *   5. New/All tabs, empty, onboarding unfinished (no profile or no
 *      preferences): `profile-incomplete` (FR-031) —
 *      the root cause of an empty list for a brand new user outranks
 *      both "no jobs at all" and "no matches".
 *   6. New/All tabs, empty, no active filters: `no-jobs-at-all` — the
 *      source set itself is empty, nothing to do with filters.
 *   7. New/All tabs, empty, filters active: wait for the baseline
 *      (unfiltered) query, then tell "no jobs at all" (baseline also
 *      empty — T075 edge case: "filters active and no jobs at all, the
 *      honest message is about the empty source set") apart from
 *      `no-matches` (baseline has jobs, so the filters are what's
 *      excluding them).
 */
export function deriveListState(input: DeriveListStateInput): ListUiState {
  if (input.errorKind) {
    return { kind: "error", errorKind: input.errorKind };
  }
  if (input.isLoading) {
    return { kind: "loading" };
  }
  if (input.jobs.length > 0) {
    return { kind: "populated" };
  }
  if (input.tab === "saved") {
    return { kind: "no-saved" };
  }
  if (!input.onboardingDone) {
    return { kind: "profile-incomplete" };
  }
  if (!hasActiveFilters(input.filters)) {
    return { kind: "no-jobs-at-all" };
  }
  if (!input.baseline || input.baseline.isLoading) {
    return { kind: "loading" };
  }
  return input.baseline.jobs.length === 0 ? { kind: "no-jobs-at-all" } : { kind: "no-matches" };
}

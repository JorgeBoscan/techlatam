import { ROLE_FAMILY_ORDER } from "./filters/filter-options";
import type { TodayFacetFilters, TodaySort, TodayState, TodayTab } from "./types";
import { DEFAULT_TODAY_STATE, EMPTY_FACET_FILTERS } from "./types";

const TABS: readonly TodayTab[] = ["new", "saved", "all"];
const SORTS: readonly TodaySort[] = ["match", "newest", "salary"];

/** Links written before FR-021 say `on_site`; the value is `onsite` now. */
function legacyWorkModes(raw: string | null): string | null {
  return raw?.replaceAll("on_site", "onsite") ?? null;
}

function pickKnown<T extends string>(raw: string | null, allowed: readonly T[]): T[] {
  if (!raw) return [];
  const set = new Set<string>(allowed);
  return raw
    .split(",")
    .map((value) => value.trim())
    .filter((value): value is T => set.has(value));
}

function pickOne<T extends string>(raw: string | null, allowed: readonly T[], fallback: T): T {
  return allowed.find((candidate) => candidate === raw) ?? fallback;
}

/**
 * Parses Today's URL query parameters into state (T071: "reflect the
 * active tab in the URL ... and survives a reload"). Unknown values
 * (a hand-edited URL, or a taxonomy that shrank) are dropped rather than
 * crashing the page — a URL is untrusted input like any other.
 */
export function parseTodayUrlState(params: URLSearchParams): TodayState {
  const filters: TodayFacetFilters = {
    ...EMPTY_FACET_FILTERS,
    workMode: pickKnown(legacyWorkModes(params.get("work_mode")), ["remote", "hybrid", "onsite"]),
    roleFamily: pickKnown(params.get("role_family"), ROLE_FAMILY_ORDER),
    seniority: pickKnown(params.get("seniority"), ["junior", "mid", "senior", "staff"]),
    employmentType: pickKnown(params.get("employment_type"), ["employee", "contractor"]),
    language: pickKnown(params.get("language"), ["en", "es", "pt"]),
    onlySalaried: params.get("only_salaried") === "1",
    minSalary: params.get("min_salary") ? Number(params.get("min_salary")) : undefined,
  };
  return {
    tab: pickOne(params.get("tab"), TABS, DEFAULT_TODAY_STATE.tab),
    sort: pickOne(params.get("sort"), SORTS, DEFAULT_TODAY_STATE.sort),
    filters,
  };
}

const ARRAY_FILTER_PARAMS: readonly (readonly [string, keyof TodayFacetFilters])[] = [
  ["work_mode", "workMode"],
  ["role_family", "roleFamily"],
  ["seniority", "seniority"],
  ["employment_type", "employmentType"],
  ["language", "language"],
];

function setArrayFilterParams(params: URLSearchParams, filters: TodayFacetFilters): void {
  for (const [param, key] of ARRAY_FILTER_PARAMS) {
    // eslint-disable-next-line security/detect-object-injection -- `key` comes from the fixed ARRAY_FILTER_PARAMS list above, never external input.
    const value = filters[key];
    if (Array.isArray(value) && value.length > 0) {
      params.set(param, value.join(","));
    }
  }
}

/** The inverse of `parseTodayUrlState` — only non-default values are written, so a plain `/today` stays plain. */
export function todayStateToSearch(state: TodayState): string {
  const params = new URLSearchParams();
  if (state.tab !== DEFAULT_TODAY_STATE.tab) params.set("tab", state.tab);
  if (state.sort !== DEFAULT_TODAY_STATE.sort) params.set("sort", state.sort);
  setArrayFilterParams(params, state.filters);
  if (state.filters.onlySalaried) params.set("only_salaried", "1");
  if (state.filters.minSalary !== undefined) params.set("min_salary", String(state.filters.minSalary));
  const search = params.toString();
  return search ? `?${search}` : "";
}

/**
 * A stable matching token for scroll restoration (`use-scroll-
 * restoration.ts`) — explicitly not a TanStack Query key (Review
 * Guidance #1 is about `keys.ts`). Facet arrays are sorted first so the
 * same filter set in a different order still matches, the same
 * order-insensitivity `keys.ts`'s own normalisation already gives the
 * real cache key.
 */
export function todayStateKey(state: TodayState): string {
  const f = state.filters;
  return JSON.stringify({
    tab: state.tab,
    sort: state.sort,
    workMode: [...f.workMode].sort((a, b) => a.localeCompare(b)),
    roleFamily: [...f.roleFamily].sort((a, b) => a.localeCompare(b)),
    seniority: [...f.seniority].sort((a, b) => a.localeCompare(b)),
    employmentType: [...f.employmentType].sort((a, b) => a.localeCompare(b)),
    language: [...f.language].sort((a, b) => a.localeCompare(b)),
    onlySalaried: f.onlySalaried,
    minSalary: f.minSalary,
  });
}

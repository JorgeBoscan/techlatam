import { describe, expect, it } from "vitest";

import { toListFilters } from "./to-list-filters";
import { DEFAULT_TODAY_STATE, EMPTY_FACET_FILTERS, type TodayState } from "./types";

const withFilters = (filters: Partial<TodayState["filters"]>): TodayState => ({
  ...DEFAULT_TODAY_STATE,
  filters: { ...EMPTY_FACET_FILTERS, ...filters },
});

describe("toListFilters: the Today minimum (USD / month) reaches the API as yearly USD (2.0.0)", () => {
  it("sends min_salary as the monthly minimum times 12", () => {
    expect(toListFilters(withFilters({ minSalary: 3000 })).min_salary).toBe(36000);
  });

  it("sends no min_salary without a minimum", () => {
    expect(toListFilters(withFilters({})).min_salary).toBeUndefined();
  });

  it("leaves 'only jobs that publish a salary' at 1 (known mismatch, out of scope)", () => {
    expect(toListFilters(withFilters({ onlySalaried: true })).min_salary).toBe(1);
  });

  it("with both, the typed minimum times 12 wins over the toggle's 1", () => {
    expect(toListFilters(withFilters({ onlySalaried: true, minSalary: 500 })).min_salary).toBe(6000);
  });
});

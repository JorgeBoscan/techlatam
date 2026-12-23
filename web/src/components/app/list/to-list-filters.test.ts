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

  it("sends has_salary for 'only jobs that publish a salary', and no min_salary of its own", () => {
    const filters = toListFilters(withFilters({ onlySalaried: true }));
    expect(filters.has_salary).toBe(true);
    expect(filters.min_salary).toBeUndefined();
  });

  it("sends no has_salary with the toggle off", () => {
    expect(toListFilters(withFilters({})).has_salary).toBeUndefined();
  });

  it("with both, sends has_salary and the typed minimum times 12", () => {
    const filters = toListFilters(withFilters({ onlySalaried: true, minSalary: 500 }));
    expect(filters).toMatchObject({ has_salary: true, min_salary: 6000 });
  });
});

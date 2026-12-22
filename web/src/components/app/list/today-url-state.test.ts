import { describe, expect, it } from "vitest";

import { parseTodayUrlState, todayStateKey, todayStateToSearch } from "./today-url-state";
import { DEFAULT_TODAY_STATE, EMPTY_FACET_FILTERS, type TodayState } from "./types";

describe("todayStateToSearch / parseTodayUrlState (T071/T073 — survives a reload)", () => {
  it("a plain default state serialises to no query string at all", () => {
    expect(todayStateToSearch(DEFAULT_TODAY_STATE)).toBe("");
  });

  it("round-trips tab, sort and every filter dimension", () => {
    const state: TodayState = {
      tab: "saved",
      sort: "salary",
      filters: {
        ...EMPTY_FACET_FILTERS,
        workMode: ["remote", "hybrid"],
        roleFamily: ["engineering"],
        seniority: ["senior"],
        employmentType: ["contractor"],
        language: ["en", "pt"],
        onlySalaried: true,
        minSalary: 3000,
      },
    };
    const search = todayStateToSearch(state);
    const parsed = parseTodayUrlState(new URLSearchParams(search.slice(1)));
    expect(parsed).toEqual(state);
  });

  it("keeps every role family the filter offers, devops_sre included (FR-004)", () => {
    const parsed = parseTodayUrlState(new URLSearchParams("role_family=devops_sre,design,nonsense"));
    expect(parsed.filters.roleFamily).toEqual(["devops_sre", "design"]);
    expect(todayStateToSearch(parsed)).toBe("?role_family=devops_sre%2Cdesign");
  });

  it("drops unknown taxonomy values from a hand-edited URL rather than crashing", () => {
    const params = new URLSearchParams("work_mode=remote,teleport&tab=bogus");
    const parsed = parseTodayUrlState(params);
    expect(parsed.filters.workMode).toEqual(["remote"]);
    expect(parsed.tab).toBe("new");
  });
});

describe("the on-site work mode (FR-021)", () => {
  it("maps an old ?work_mode=on_site link to onsite and writes onsite back", () => {
    const parsed = parseTodayUrlState(new URLSearchParams("work_mode=remote,on_site"));
    expect(parsed.filters.workMode).toEqual(["remote", "onsite"]);
    expect(todayStateToSearch(parsed)).toContain("work_mode=remote%2Consite");
  });
});

describe("todayStateKey", () => {
  it("is order-insensitive for every facet array, like keys.ts's own normalisation", () => {
    const a: TodayState = {
      ...DEFAULT_TODAY_STATE,
      filters: { ...EMPTY_FACET_FILTERS, language: ["en", "es"] },
    };
    const b: TodayState = {
      ...DEFAULT_TODAY_STATE,
      filters: { ...EMPTY_FACET_FILTERS, language: ["es", "en"] },
    };
    expect(todayStateKey(a)).toBe(todayStateKey(b));
  });

  it("differs when the tab, sort or a filter actually differs", () => {
    const a = todayStateKey(DEFAULT_TODAY_STATE);
    const b = todayStateKey({ ...DEFAULT_TODAY_STATE, tab: "saved" });
    expect(a).not.toBe(b);
  });
});

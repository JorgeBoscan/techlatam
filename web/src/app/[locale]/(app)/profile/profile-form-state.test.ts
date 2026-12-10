import { describe, expect, it } from "vitest";

import { EMPTY_PREFERENCES, EMPTY_PROFILE, USER_PREFERENCES, USER_PROFILE } from "@/lib/api-mock/fixtures/users";

import {
  emptyFormState,
  fromServerData,
  toPreferencesBody,
  toProfileBody,
  withPreferenceFields,
  withPreferenceHalf,
} from "./profile-form-state";

describe("profile-form-state (T093)", () => {
  it("shows the server's existing values rather than opening empty ('a form that opens empty when data exists looks like data loss')", () => {
    const state = fromServerData(USER_PROFILE, USER_PREFERENCES);
    expect(state.targetTitles).toEqual(USER_PROFILE.target_titles);
    expect(state.seniority).toBe(USER_PROFILE.seniority);
    expect(state.skills.map((skill) => skill.name)).toEqual(USER_PROFILE.skills?.map((skill) => skill.name));
    expect(state.country).toBe(USER_PROFILE.location?.country);
    expect(state.workModes).toEqual(USER_PROFILE.work_modes);
  });

  it("works from a completely empty state (a user who skipped onboarding's profile step)", () => {
    const state = fromServerData(EMPTY_PROFILE, EMPTY_PREFERENCES);
    expect(state).toStrictEqual(emptyFormState());
  });

  it("round-trips a filled form back into a profile.v1 body with no CV-cooldown field anywhere", () => {
    const state = fromServerData(USER_PROFILE, USER_PREFERENCES);
    const body = toProfileBody(state);
    expect(body.schema).toBe("profile.v1");
    expect(body.target_titles).toEqual(USER_PROFILE.target_titles);
    expect(body.skills).toEqual(USER_PROFILE.skills);
    expect(body.location).toEqual(USER_PROFILE.location);
    expect(body.min_salary).toEqual(USER_PROFILE.min_salary);
    // No `cooldown`/`cv`-shaped field exists on the form state or the
    // body it produces — this mission builds no CV upload (T093).
    expect(Object.keys(state)).not.toContain("cooldown");
  });

  it("derives a Preferences body from the same state, never a second independently-edited copy", () => {
    const state = fromServerData(USER_PROFILE, USER_PREFERENCES);
    const preferences = toPreferencesBody(state);
    expect(preferences.target_titles).toEqual(state.targetTitles);
    expect(preferences.country).toBe(state.country);
    expect(preferences.work_modes).toEqual(state.workModes);
    expect(preferences.languages).toEqual(state.languages.map((language) => language.code));
  });

  it("omits min_salary from both bodies when no amount was entered, rather than sending a zero", () => {
    const state = emptyFormState();
    expect(toProfileBody(state).min_salary).toBeUndefined();
    expect(toPreferencesBody(state).min_salary).toBeNull();
  });

  it("always sends include_no_salary in every builder, so a merging server never keeps a stale false", () => {
    for (const includeNoSalary of [false, true]) {
      const state = { ...emptyFormState(), includeNoSalary };
      expect(toPreferencesBody(state).include_no_salary).toBe(includeNoSalary);
      expect(toProfileBody(state).include_no_salary).toBe(includeNoSalary);
      expect(withPreferenceFields({}, state).include_no_salary).toBe(includeNoSalary);
      expect(withPreferenceHalf(EMPTY_PROFILE, state).include_no_salary).toBe(includeNoSalary);
    }
    expect(fromServerData({ ...EMPTY_PROFILE, include_no_salary: false }, EMPTY_PREFERENCES).includeNoSalary).toBe(
      false,
    );
  });

  // v0-37: the same mapping as the server (profile.CanonicalSeniority, CanonicalPeriod and salary_periods.json).
  it.each([
    ["Lead / Staff", "staff"],
    ["staff/lead", "staff"],
    [" Staff  /  Lead ", "staff"],
    ["Lead", "lead"],
    [" Mid  Level ", "mid level"],
  ])("loads the stored seniority %j as %j", (stored, shown) => {
    expect(fromServerData({ ...EMPTY_PROFILE, seniority: stored }, EMPTY_PREFERENCES).seniority).toBe(shown);
  });

  it.each([
    ["Monthly", "month"],
    ["Mensal", "month"],
    ["por  mês", "month"],
    ["Anual", "year"],
    ["Per Hour", "hour"],
    ["Month", "month"],
    ["fortnight", "fortnight"],
  ])("loads the stored salary period %j as %j", (stored, shown) => {
    const min_salary = { amount: 1, currency: "USD", period: stored, basis: "gross" as const };
    expect(fromServerData({ ...EMPTY_PROFILE, min_salary }, EMPTY_PREFERENCES).salaryPeriod).toBe(shown);
  });
});

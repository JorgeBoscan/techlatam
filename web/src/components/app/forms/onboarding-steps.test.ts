import { describe, expect, it } from "vitest";

import {
  firstUnfinishedStep,
  onboardingRedirect,
  type OnboardingState,
  signInLanding,
  stepFromPathname,
  stepNumber,
  stepPath,
} from "./onboarding-steps";

function state(hasProfile: boolean, hasPreferences: boolean): OnboardingState {
  return { has_profile: hasProfile, has_preferences: hasPreferences };
}

describe("onboardingRedirect — derived from the account's own state, never a local flag", () => {
  it("sends a fully onboarded account away from step 1 or 2, to Today", () => {
    expect(onboardingRedirect(state(true, true), "profile")).toBe("today");
    expect(onboardingRedirect(state(true, true), "preferences")).toBe("today");
  });

  it("does NOT redirect a fully onboarded account away from step 3 — that is where 'Go to Today' lives", () => {
    expect(onboardingRedirect(state(true, true), "list")).toBeUndefined();
  });

  it("sends an account with nothing at all, asking for step 3, back to step 1", () => {
    expect(onboardingRedirect(state(false, false), "list")).toBe("profile");
  });

  it("sends an account that skipped the profile, asking for step 3, to step 3 — preferences alone are enough", () => {
    expect(onboardingRedirect(state(false, true), "list")).toBeUndefined();
  });

  it("sends an account with a profile but no preferences, asking for step 3, to preferences", () => {
    expect(onboardingRedirect(state(true, false), "list")).toBe("preferences");
  });

  it("never redirects away from step 1 for a missing profile alone — skipping it is legitimate", () => {
    expect(onboardingRedirect(state(false, true), "profile")).toBeUndefined();
    expect(onboardingRedirect(state(false, false), "profile")).toBeUndefined();
  });
});

describe("resuming an unfinished onboarding", () => {
  // [has_profile, has_preferences] -> where /onboarding (step 1) sends the user when entered, not edited.
  it.each([
    [false, false, undefined],
    [true, false, "preferences"],
    [false, true, undefined],
    [true, true, "today"],
  ] as const)("entering step 1 with profile=%s, preferences=%s resumes at %s", (profile, prefs, want) => {
    expect(onboardingRedirect(state(profile, prefs), "profile")).toBe(want);
  });

  it("a back or progress link (editing) keeps an unfinished user on a finished step", () => {
    expect(onboardingRedirect(state(true, false), "profile", true)).toBeUndefined();
  });

  it("step 2 is never skipped over: it stays reachable with or without a profile", () => {
    expect(onboardingRedirect(state(false, false), "preferences")).toBeUndefined();
    expect(onboardingRedirect(state(true, false), "preferences")).toBeUndefined();
    expect(onboardingRedirect(state(false, true), "preferences")).toBeUndefined();
  });

  it.each([
    [false, false, "profile"],
    [true, false, "preferences"],
    [false, true, "profile"],
    [true, true, undefined],
  ] as const)("the first unfinished step with profile=%s, preferences=%s is %s", (profile, prefs, want) => {
    expect(firstUnfinishedStep(state(profile, prefs))).toBe(want);
  });

  // PRD F9: a skipped profile is legitimate, so only missing preferences send a user back after sign-in.
  it.each([
    [false, false, "profile"],
    [true, false, "preferences"],
    [false, true, undefined],
    [true, true, undefined],
  ] as const)("after sign-in, profile=%s, preferences=%s lands on %s (undefined: Today)", (profile, prefs, want) => {
    expect(signInLanding(state(profile, prefs))).toBe(want);
  });

  it("an editing link carries the edit marker", () => {
    expect(stepPath("en", "profile", true)).toBe("/en/onboarding?edit=1");
    expect(stepPath("es", "preferences", true)).toBe("/es/onboarding/preferences?edit=1");
  });
});

describe("stepFromPathname / stepNumber / stepPath", () => {
  it("reads the step from the pathname, defaulting the bare /onboarding root to profile", () => {
    expect(stepFromPathname("/en/onboarding")).toBe("profile");
    expect(stepFromPathname("/en/onboarding/preferences")).toBe("preferences");
    expect(stepFromPathname("/en/onboarding/list")).toBe("list");
  });

  it("returns undefined for a pathname outside onboarding", () => {
    expect(stepFromPathname("/en/today")).toBeUndefined();
  });

  it("numbers the three steps in their fixed order, 1-based", () => {
    expect(stepNumber("profile")).toBe(1);
    expect(stepNumber("preferences")).toBe(2);
    expect(stepNumber("list")).toBe(3);
  });

  it("step 1 has no path segment of its own; steps 2 and 3 do", () => {
    expect(stepPath("en", "profile")).toBe("/en/onboarding");
    expect(stepPath("en", "preferences")).toBe("/en/onboarding/preferences");
    expect(stepPath("en", "list")).toBe("/en/onboarding/list");
  });
});

import { describe, expect, it } from "vitest";

import {
  firstIncompleteStep,
  isTwoStep,
  methodOfSource,
  onboardingRedirect,
  type OnboardingState,
  type OnboardingStep,
  pathSteps,
  type RedirectTarget,
  signInLanding,
  stepFromPathname,
  stepNumber,
  stepPath,
  type StoredProfile,
  totalSteps,
  twoStepMethod,
} from "./onboarding-steps";

type Source = OnboardingState["profile_source"];

function state(hasProfile: boolean, source: Source, complete: boolean): OnboardingState {
  return { has_profile: hasProfile, has_preferences: complete, profile_source: source, profile_complete: complete };
}

const NONE = state(false, null, false);
const FORM_INCOMPLETE = state(true, "form", false);
const FORM_COMPLETE = state(true, "form", true);
const PASTE_COMPLETE = state(true, "paste", true);
const MCP_COMPLETE = state(true, "mcp", true);

/** A stored profile holding step 1's fields; `without` drops one. */
function stored(without?: "target_titles" | "skills" | "languages"): StoredProfile {
  const doc = {
    schema: "profile.v1",
    target_titles: without === "target_titles" ? [] : ["Backend Engineer"],
    skills: without === "skills" ? [] : [{ name: "Go" }],
    languages: without === "languages" ? undefined : [{ code: "es", level: "native" }],
  };
  return doc as unknown as StoredProfile;
}

describe("the path: two steps for paste and connect, three for the short form", () => {
  it("step 1 reads the method the picker wrote", () => {
    expect(isTwoStep("profile", "paste", NONE)).toBe(true);
    expect(isTwoStep("profile", "connect", NONE)).toBe(true);
    expect(isTwoStep("profile", undefined, NONE)).toBe(false);
    expect(isTwoStep("profile", undefined, PASTE_COMPLETE)).toBe(false);
  });

  it("the list reads the account's profile source, never a local flag", () => {
    expect(isTwoStep("list", undefined, PASTE_COMPLETE)).toBe(true);
    expect(isTwoStep("list", undefined, MCP_COMPLETE)).toBe(true);
    expect(isTwoStep("list", undefined, FORM_COMPLETE)).toBe(false);
    expect(isTwoStep("list", "paste", state(true, null, true))).toBe(false);
  });

  it("preferences is only on the three-step path, even for a two-step account", () => {
    expect(isTwoStep("preferences", "paste", PASTE_COMPLETE)).toBe(false);
  });

  it("numbers the steps on each path", () => {
    expect([totalSteps(false), totalSteps(true)]).toEqual([3, 2]);
    expect(pathSteps(true)).toEqual(["profile", "list"]);
    expect(["profile", "preferences", "list"].map((s) => stepNumber(s as OnboardingStep))).toEqual([1, 2, 3]);
    expect(stepNumber("profile", true)).toBe(1);
    expect(stepNumber("list", true)).toBe(2);
  });

  it("only paste and connect count as a two-step method", () => {
    expect(twoStepMethod("paste")).toBe("paste");
    expect(twoStepMethod("connect")).toBe("connect");
    expect(twoStepMethod("form")).toBeUndefined();
    expect(twoStepMethod(null)).toBeUndefined();
    expect(methodOfSource("mcp")).toBe("connect");
    expect(methodOfSource("paste")).toBe("paste");
    expect(methodOfSource("form")).toBeUndefined();
    expect(methodOfSource(null)).toBeUndefined();
  });
});

describe("firstIncompleteStep: the first step with a required field missing", () => {
  it.each([
    ["no profile", NONE, undefined, "profile"],
    ["stored profile missing titles", FORM_INCOMPLETE, stored("target_titles"), "profile"],
    ["stored profile missing skills", FORM_INCOMPLETE, stored("skills"), "profile"],
    ["stored profile missing languages (an old profile)", FORM_INCOMPLETE, stored("languages"), "profile"],
    ["step 1 fields held, step 2 missing", FORM_INCOMPLETE, stored(), "preferences"],
    ["complete", FORM_COMPLETE, stored(), undefined],
    ["complete, even before the profile has loaded", PASTE_COMPLETE, undefined, undefined],
  ] as const)("%s", (_name, onboarding, profile, want) => {
    expect(firstIncompleteStep(onboarding, profile)).toBe(want);
  });

  it("an incomplete two-step profile is judged the same way", () => {
    expect(firstIncompleteStep(state(true, "paste", false), stored("languages"))).toBe("profile");
    expect(firstIncompleteStep(state(true, "mcp", false), stored())).toBe("preferences");
  });
});

describe("onboardingRedirect: the guard table", () => {
  type Row = [string, OnboardingStep, OnboardingState, StoredProfile | undefined, boolean, RedirectTarget | undefined];
  const rows: Row[] = [
    // list needs profile_complete
    ["list, complete form", "list", FORM_COMPLETE, stored(), false, undefined],
    ["list, complete paste", "list", PASTE_COMPLETE, stored(), false, undefined],
    ["list, complete mcp", "list", MCP_COMPLETE, stored(), false, undefined],
    ["list, no profile", "list", NONE, undefined, false, "profile"],
    ["list, form path, step 1 held", "list", FORM_INCOMPLETE, stored(), false, "preferences"],
    ["list, old profile without languages", "list", FORM_INCOMPLETE, stored("languages"), false, "profile"],
    ["list, two-step but incomplete", "list", state(true, "paste", false), stored("skills"), false, "profile"],
    ["list ignores editing", "list", NONE, undefined, true, "profile"],
    // step 1 resume
    ["step 1, no profile", "profile", NONE, undefined, false, undefined],
    ["step 1, form path, step 1 held", "profile", FORM_INCOMPLETE, stored(), false, "preferences"],
    ["step 1, old profile without languages", "profile", FORM_INCOMPLETE, stored("languages"), false, undefined],
    ["step 1, complete two-step (paste)", "profile", PASTE_COMPLETE, stored(), false, "list"],
    ["step 1, complete two-step (mcp)", "profile", MCP_COMPLETE, stored(), false, "list"],
    ["step 1, complete form path: finished", "profile", FORM_COMPLETE, stored(), false, "today"],
    ["step 1, editing, form path", "profile", FORM_INCOMPLETE, stored(), true, undefined],
    ["step 1, editing, complete two-step", "profile", PASTE_COMPLETE, stored(), true, undefined],
    // preferences
    ["preferences, no profile", "preferences", NONE, undefined, false, undefined],
    ["preferences, incomplete", "preferences", FORM_INCOMPLETE, stored(), false, undefined],
    ["preferences, complete: finished", "preferences", FORM_COMPLETE, stored(), false, "today"],
    ["preferences, complete two-step: finished", "preferences", PASTE_COMPLETE, stored(), false, "today"],
    ["preferences, complete, editing", "preferences", FORM_COMPLETE, stored(), true, undefined],
    ["preferences, complete two-step, editing", "preferences", PASTE_COMPLETE, stored(), true, undefined],
  ];
  it.each(rows)("%s", (...row) => {
    const [, requested, onboarding, profile, editing, want] = row;
    expect(onboardingRedirect(requested, { state: onboarding, profile, editing })).toBe(want);
  });
});

describe("no redirect loop, whatever the state", () => {
  const STEPS: OnboardingStep[] = ["profile", "preferences", "list"];
  const sources: Source[] = [null, "form", "paste", "mcp"];
  const profiles = [undefined, stored(), stored("target_titles"), stored("skills"), stored("languages")];

  /** One redirect: Today (useProfileRedirect) sends an incomplete profile to step 1; a step asks the guard. */
  function nextFrom(
    at: OnboardingStep | "today",
    onboarding: OnboardingState,
    profile: StoredProfile | undefined,
    editing: boolean,
  ): RedirectTarget | undefined {
    if (at !== "today") return onboardingRedirect(at, { state: onboarding, profile, editing });
    return onboarding.profile_complete ? undefined : "profile";
  }

  /** Follows the guard (and, from Today, the profile-complete redirect) from `start`; returns the hops taken. */
  function settle(
    start: OnboardingStep | "today",
    editing: boolean,
    onboarding: OnboardingState,
    profile?: StoredProfile,
  ) {
    let at: OnboardingStep | "today" = start;
    const visited: string[] = [];
    for (let hop = 0; hop < 6; hop += 1) {
      visited.push(at);
      const next = nextFrom(at, onboarding, profile, hop === 0 && editing);
      if (next === undefined) return visited;
      at = next;
    }
    return undefined;
  }

  const cases: [string, OnboardingState, StoredProfile | undefined][] = [];
  for (const hasProfile of [false, true]) {
    for (const source of sources) {
      for (const complete of [false, true]) {
        for (const profile of profiles) {
          cases.push([
            `has_profile=${String(hasProfile)} source=${String(source)} complete=${String(complete)}`,
            state(hasProfile, source, complete),
            profile,
          ]);
        }
      }
    }
  }

  it.each(cases)("%s settles in at most two redirects from every entry point", (_name, onboarding, profile) => {
    for (const start of [...STEPS, "today" as const]) {
      for (const editing of [false, true]) {
        const visited = settle(start, editing, onboarding, profile);
        expect(visited, `${start} editing=${String(editing)}`).toBeDefined();
        expect(visited?.length ?? 99).toBeLessThanOrEqual(3);
      }
    }
  });

  it("an account that is not complete never ends on Today, and a complete one never ends on the first step", () => {
    for (const [, onboarding, profile] of cases.filter(([, o]) => o.has_profile || !o.profile_complete)) {
      for (const start of [...STEPS, "today" as const]) {
        const end = settle(start, false, onboarding, profile)?.at(-1);
        if (onboarding.profile_complete) expect(end).not.toBe("profile");
        else expect(end).not.toBe("today");
      }
    }
  });
});

describe("signInLanding: the first incomplete step", () => {
  it.each([
    [NONE, undefined, "profile"],
    [FORM_INCOMPLETE, stored("languages"), "profile"],
    [FORM_INCOMPLETE, stored(), "preferences"],
    [FORM_COMPLETE, stored(), undefined],
    [PASTE_COMPLETE, stored(), undefined],
  ] as const)("%j lands on %s", (onboarding, profile, want) => {
    expect(signInLanding(onboarding, profile)).toBe(want);
  });
});

describe("stepFromPathname / stepPath", () => {
  it("reads the step from the pathname, defaulting the bare /onboarding root to profile", () => {
    expect(stepFromPathname("/en/onboarding")).toBe("profile");
    expect(stepFromPathname("/en/onboarding/preferences")).toBe("preferences");
    expect(stepFromPathname("/en/onboarding/list")).toBe("list");
  });

  it("returns undefined for a pathname outside onboarding", () => {
    expect(stepFromPathname("/en/today")).toBeUndefined();
  });

  it("step 1 has no path segment of its own; steps 2 and 3 do", () => {
    expect(stepPath("en", "profile")).toBe("/en/onboarding");
    expect(stepPath("en", "preferences")).toBe("/en/onboarding/preferences");
    expect(stepPath("en", "list")).toBe("/en/onboarding/list");
  });

  it("an editing link carries the edit marker, and step 1 the method it shows as chosen", () => {
    expect(stepPath("en", "profile", true)).toBe("/en/onboarding?edit=1");
    expect(stepPath("es", "preferences", true)).toBe("/es/onboarding/preferences?edit=1");
    expect(stepPath("en", "profile", true, "paste")).toBe("/en/onboarding?edit=1&method=paste");
  });
});

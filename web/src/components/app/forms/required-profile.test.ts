import { describe, expect, it } from "vitest";

import setProfileSchema from "../../../../../schemas/mcp/set_profile.input.json";
import { requireCompleteProfile } from "./profile-document";
import {
  FORM_STEP1_REQUIRED,
  FORM_STEP2_REQUIRED,
  missingPointers,
  overlayPaste,
  pointerField,
  REQUIRED_PROFILE,
  storedProfile,
} from "./required-profile";

const REQUIRED_BY_CONTRACT: readonly string[] = setProfileSchema["x-required-profile"];

type Doc = Record<string, unknown>;
const COMPLETE: Doc = {
  schema: "profile.v1",
  target_titles: ["Backend Engineer"],
  skills: [{ name: "Go" }],
  languages: [{ code: "es", level: "native" }],
  location: { country: "CL" },
  work_modes: ["remote"],
};

/** `doc` with the field `pointer` names removed (a nested pointer empties its parent object). */
function without(doc: Doc, pointer: string): Doc {
  const [head = "", tail] = pointer.slice(1).split("/");
  if (tail !== undefined) return { ...doc, [head]: {} };
  return Object.fromEntries(Object.entries(doc).filter(([key]) => key !== head));
}

function validated(doc: Doc, stored?: Doc) {
  return requireCompleteProfile(
    { ok: true, profile: { ...doc, $defs: {} } as never },
    stored === undefined ? undefined : (stored as never),
  );
}

describe("the required profile set does not drift from the contract (v0-36)", () => {
  it("the two form steps together are the contract's x-required-profile, nothing more or less", () => {
    const union = [...FORM_STEP1_REQUIRED, ...FORM_STEP2_REQUIRED];
    expect(new Set(union)).toEqual(new Set(REQUIRED_BY_CONTRACT));
    expect(union).toHaveLength(REQUIRED_BY_CONTRACT.length);
    expect(new Set(REQUIRED_PROFILE)).toEqual(new Set(REQUIRED_BY_CONTRACT));
  });

  it.each(REQUIRED_BY_CONTRACT)("a pasted document missing %s is refused naming exactly that field", (pointer) => {
    const result = validated(without(COMPLETE, pointer));
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.issues).toEqual([{ code: "missing", field: pointerField(pointer) }]);
  });

  it("a complete document is accepted", () => {
    expect(validated(COMPLETE).ok).toBe(true);
  });
});

describe("the paste overlay follows the server's set_profile rule", () => {
  const cvOnly: Doc = {
    schema: "profile.v1",
    target_titles: ["Data Engineer"],
    skills: [{ name: "SQL" }],
    languages: [{ code: "en", level: "C1" }],
  };

  it("an empty account with a CV-only paste is refused, naming the country and the work modes", () => {
    const result = validated(cvOnly);
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.issues.map((issue) => issue.field)).toEqual(["location.country", "work_modes"]);
  });

  it("a complete stored profile with a CV-only paste is accepted: the preferences stay, the CV is replaced", () => {
    expect(validated(cvOnly, COMPLETE).ok).toBe(true);
    const merged = overlayPaste(COMPLETE as never, cvOnly as never);
    expect(merged.target_titles).toEqual(["Data Engineer"]);
    expect(merged.location).toEqual({ country: "CL" });
    expect(merged.work_modes).toEqual(["remote"]);
  });

  it("the paste's own preferences win, and the stored CV half is not kept", () => {
    const merged = overlayPaste(COMPLETE as never, { schema: "profile.v1", work_modes: ["hybrid"] } as never);
    expect(merged.work_modes).toEqual(["hybrid"]);
    expect(merged.skills).toBeUndefined();
  });

  it("the stored profile takes its country and work modes from Preferences when the profile has none", () => {
    const stored = storedProfile({ schema: "profile.v1" } as never, { country: "AR", work_modes: ["remote"] });
    expect(missingPointers(stored, ["/location/country", "/work_modes"])).toEqual([]);
    expect(storedProfile(undefined, { country: "AR" })).toBeUndefined();
  });

  it("an empty list or text counts as missing", () => {
    const doc = { skills: [], location: { country: "" }, work_modes: ["remote"] };
    expect(missingPointers(doc, ["/skills", "/location/country", "/work_modes"])).toEqual([
      "/skills",
      "/location/country",
    ]);
  });
});

import { describe, expect, it } from "vitest";

import { humanizeRoleFamily, roleFamilyLabel } from "./humanize-role-family";

describe("humanizeRoleFamily", () => {
  it("title-cases a kebab-case key", () => {
    expect(humanizeRoleFamily("sales-and-other")).toBe("Sales And Other");
  });
});

describe("roleFamilyLabel", () => {
  it("translates a known key in es and pt", () => {
    expect(roleFamilyLabel("es", "engineering")).toBe("Ingeniería");
    expect(roleFamilyLabel("pt", "engineering")).toBe("Engenharia");
  });

  it("falls back to the humanized key for en (and any untranslated future key)", () => {
    expect(roleFamilyLabel("en", "engineering")).toBe("Engineering");
    expect(roleFamilyLabel("es", "a-brand-new-taxonomy-key")).toBe("A Brand New Taxonomy Key");
  });
});

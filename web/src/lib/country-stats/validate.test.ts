import { describe, expect, it } from "vitest";

import { validateConfig, validateCountriesFile } from "./validate";

function validCountry(): Record<string, unknown> {
  return {
    iso2: "MX",
    names: { en: "Mexico", es: "México", pt: "México" },
    slugs: { en: "mexico", es: "mexico", pt: "mexico" },
    updated: "2026-11-30",
    eligible_jobs: 40,
    by_work_mode: { remote: 30, hybrid: 10 },
    by_role_family: { engineering: 20 },
    top_companies: [{ name: "Engineering Partners", count: 5 }],
    salaried_jobs: 10,
    english_required_share: 0.5,
    employment_split: { employee: 10, contractor: 30 },
  };
}

function validFile(countries: readonly unknown[]): Record<string, unknown> {
  return { version: 1, generated: "2026-11-30", config: { min_jobs: 20, min_salaried_jobs: 10 }, countries };
}

describe("validateCountriesFile", () => {
  it("passes a well-formed fixture (positive control)", () => {
    expect(validateCountriesFile(validFile([validCountry()]))).toEqual([]);
  });

  it("passes a file with no countries (an environment with no settings or no country list) but not a missing list", () => {
    expect(validateCountriesFile(validFile([]))).toEqual([]);
    const noList = validFile([]);
    delete noList["countries"];
    expect(validateCountriesFile(noList).some((v) => v.field === "countries")).toBe(true);
  });

  it("fails when a smuggled field is added to a company entry (additionalProperties: false)", () => {
    const country = validCountry();
    country["top_companies"] = [{ name: "Acme", count: 3, job_title: "Senior Software Engineer" }];
    const violations = validateCountriesFile(validFile([country]));
    expect(violations.some((v) => v.field.includes("job_title"))).toBe(true);
  });

  it("fails when slugs.pt is missing", () => {
    const country = validCountry();
    country["slugs"] = { en: "mexico", es: "mexico" };
    const violations = validateCountriesFile(validFile([country]));
    expect(violations.some((v) => v.field === "slugs.pt")).toBe(true);
  });

  it("fails when a number field holds a string", () => {
    const country = validCountry();
    country["eligible_jobs"] = "40";
    const violations = validateCountriesFile(validFile([country]));
    expect(violations.some((v) => v.field === "eligible_jobs")).toBe(true);
  });

  it("fails when a breakdown value exceeds eligible_jobs", () => {
    const country = validCountry();
    country["by_work_mode"] = { remote: 1000 };
    const violations = validateCountriesFile(validFile([country]));
    expect(violations.some((v) => v.field === "by_work_mode.remote")).toBe(true);
  });

  it("fails on a per-locale slug collision", () => {
    const a = validCountry();
    const b = { ...validCountry(), iso2: "CO", slugs: { en: "mexico", es: "colombia", pt: "colombia" } };
    const violations = validateCountriesFile(validFile([a, b]));
    expect(violations.some((v) => v.field === "slugs.en")).toBe(true);
  });
});

describe("validateConfig", () => {
  it("requires config to be present", () => {
    expect(validateConfig({})).not.toEqual([]);
  });

  it("passes a valid config", () => {
    expect(validateConfig({ config: { min_jobs: 20, min_salaried_jobs: 10 } })).toEqual([]);
  });
});

import { describe, expect, it } from "vitest";

import { validateConfig, validateCountriesFile } from "./validate";

function role(eligible: number): Record<string, unknown> {
  return {
    eligible_jobs: eligible,
    by_work_mode: { remote: eligible },
    top_companies: eligible > 0 ? [{ name: "Engineering Partners", count: 1 }] : [],
    salaried_jobs: eligible,
    english_required_share: 0.5,
    employment_split: { employee: eligible, contractor: 0 },
    usd_salaried_jobs: eligible,
  };
}

const LABELS = { en: "Engineering", es: "Ingeniería", pt: "Engenharia" };

function family(key: string, slug: string): Record<string, unknown> {
  return { key, labels: LABELS, slugs: { en: slug, es: slug, pt: slug } };
}

function validCountry(): Record<string, unknown> {
  return {
    iso2: "MX",
    names: { en: "Mexico", es: "México", pt: "México" },
    slugs: { en: "mexico", es: "mexico", pt: "mexico" },
    updated: "2026-11-30",
    eligible_jobs: 40,
    by_work_mode: { remote: 30, hybrid: 10 },
    by_role_family: { engineering: 20, devops_sre: 4 },
    roles: { engineering: role(20), devops_sre: role(4), design: role(0) },
    top_companies: [{ name: "Engineering Partners", count: 5 }],
    salaried_jobs: 10,
    english_required_share: 0.5,
    employment_split: { employee: 10, contractor: 30 },
  };
}

function validFile(countries: readonly unknown[]): Record<string, unknown> {
  return {
    version: 1,
    generated: "2026-11-30",
    config: { min_jobs: 20, min_salaried_jobs: 10 },
    role_families: [
      family("engineering", "engineering"),
      family("devops_sre", "devops-sre"),
      family("design", "design"),
    ],
    seniority_bands: [{ key: "senior", labels: LABELS }],
    countries,
  };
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

function fieldsOf(country: Record<string, unknown>, mutate?: (file: Record<string, unknown>) => void): string[] {
  const file = validFile([country]);
  mutate?.(file);
  return validateCountriesFile(file).map((v) => v.field);
}

describe("validateCountriesFile: job types (roles)", () => {
  it("fails on a role key with a dash, in by_role_family and in roles", () => {
    const country = validCountry();
    country["by_role_family"] = { "devops-sre": 4 };
    country["roles"] = { "devops-sre": role(4) };
    const fields = fieldsOf(country);
    expect(fields).toContain("by_role_family.devops-sre");
    expect(fields).toContain("roles.devops-sre");
  });

  it("fails when a country has no roles", () => {
    const country = validCountry();
    delete country["roles"];
    expect(fieldsOf(country)).toContain("roles");
  });

  it("fails when the file has no role_families or seniority_bands", () => {
    const fields = fieldsOf(validCountry(), (file) => {
      delete file["role_families"];
      delete file["seniority_bands"];
    });
    expect(fields).toContain("role_families");
    expect(fields).toContain("seniority_bands");
  });

  it("fails when a band has no numbers, or more jobs than the type has US$ salaries", () => {
    const country = validCountry();
    country["roles"] = {
      ...(country["roles"] as object),
      engineering: {
        ...role(20),
        usd_salary_range: { p25: 1, p50: 2, p75: 3 },
        usd_salary_bands: { senior: { jobs: 10, p25: 1, p50: 2 }, mid: { jobs: 99, p25: 1, p50: 2, p75: 3 } },
      },
    };
    const fields = fieldsOf(country);
    expect(fields).toContain("roles.engineering.usd_salary_bands.senior.p75");
    expect(fields).toContain("roles.engineering.usd_salary_bands.mid.jobs");
  });

  it("fails when a job type has no entry, a count disagrees with by_role_family, or a band is unknown", () => {
    const missing = validCountry();
    missing["roles"] = { engineering: role(20), devops_sre: role(4) };
    expect(fieldsOf(missing)).toContain("roles.design");

    const disagree = validCountry();
    disagree["roles"] = { engineering: role(19), devops_sre: role(4), design: role(0) };
    expect(fieldsOf(disagree)).toContain("roles.engineering.eligible_jobs");

    const unknownBand = validCountry();
    unknownBand["roles"] = {
      ...(unknownBand["roles"] as object),
      engineering: { ...role(20), usd_salary_bands: { staff: { jobs: 10, p25: 1, p50: 2, p75: 3 } } },
    };
    expect(fieldsOf(unknownBand)).toContain("roles.engineering.usd_salary_bands.staff");
  });

  it("fails on more than five top companies in a role and on a USD count above salaried_jobs", () => {
    const country = validCountry();
    country["roles"] = {
      ...(country["roles"] as object),
      engineering: {
        ...role(20),
        top_companies: Array.from({ length: 6 }, (_, i) => ({ name: `Co ${String(i)}`, count: 1 })),
        usd_salaried_jobs: 21,
        salaried_jobs: 20,
      },
    };
    const fields = fieldsOf(country);
    expect(fields).toContain("roles.engineering.top_companies");
    expect(fields).toContain("roles.engineering.usd_salaried_jobs");
  });

  it("fails when the job types add up to more than the country's jobs", () => {
    const country = validCountry();
    country["by_role_family"] = { engineering: 20, devops_sre: 4, design: 30 };
    country["roles"] = { engineering: role(20), devops_sre: role(4), design: role(30) };
    expect(fieldsOf(country)).toContain("roles");
  });

  it("fails on two job types with the same slug in one language", () => {
    const fields = fieldsOf(validCountry(), (file) => {
      file["role_families"] = [family("engineering", "same"), family("design", "same")];
    });
    expect(fields).toContain("role_families.slugs.en");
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

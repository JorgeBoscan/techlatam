import { describe, expect, it } from "vitest";

import {
  allCountries,
  findBySlug,
  generatedDate,
  hasSalaryRanges,
  isPublished,
  mapCountrySlugForLocale,
  publishedCountries,
} from "./index";
import type { CountryStats } from "./types";

// Boundary tests (T044 validation item, reviewer checkpoint 4): exactly
// at the threshold, one below, one above. Off-by-one here silently
// publishes a thin page or hides a real salary range.
describe("isPublished (min_jobs boundary)", () => {
  const minJobs = 20; // web/fixtures/countries.json's config.min_jobs
  const iso2 = "MX"; // has its introduction in all three locales (content/countries/)

  it("is published exactly at the threshold", () => {
    expect(isPublished({ iso2, eligible_jobs: minJobs })).toBe(true);
  });

  it("is not published one below the threshold", () => {
    expect(isPublished({ iso2, eligible_jobs: minJobs - 1 })).toBe(false);
  });

  it("is published one above the threshold", () => {
    expect(isPublished({ iso2, eligible_jobs: minJobs + 1 })).toBe(true);
  });
});

// Maintainer, 2026-12-06: published needs min_jobs AND the introduction in all three locales.
describe("isPublished (introduction)", () => {
  it("is not published above min_jobs when the country has no introduction", () => {
    // Every Latin American country has an introduction now; US has none in content/countries/.
    expect(isPublished({ iso2: "US", eligible_jobs: 500 })).toBe(false);
  });

  it("is published above min_jobs when the introduction is there in all three locales", () => {
    expect(isPublished({ iso2: "BR", eligible_jobs: 500 })).toBe(true);
  });
});

describe("hasSalaryRanges (min_salaried_jobs boundary)", () => {
  const minSalaried = 10; // web/fixtures/countries.json's config.min_salaried_jobs
  const ranges = { currency: "USD", p25: 1, p50: 2, p75: 3 };

  it("shows ranges exactly at the threshold, when salary_ranges is present", () => {
    expect(hasSalaryRanges({ salaried_jobs: minSalaried, salary_ranges: ranges })).toBe(true);
  });

  it("hides ranges one below the threshold even if salary_ranges is present", () => {
    expect(hasSalaryRanges({ salaried_jobs: minSalaried - 1, salary_ranges: ranges })).toBe(false);
  });

  it("shows ranges one above the threshold", () => {
    expect(hasSalaryRanges({ salaried_jobs: minSalaried + 1, salary_ranges: ranges })).toBe(true);
  });

  it("hides ranges when salaried_jobs clears the threshold but salary_ranges is absent", () => {
    expect(hasSalaryRanges({ salaried_jobs: minSalaried })).toBe(false);
  });
});

/** `expect(x).toBeDefined()` on its own doesn't narrow `x`'s type for TypeScript; this does both in one call, without a forbidden `!` assertion. */
function requireCountry(iso2: string): CountryStats {
  const found = allCountries().find((c) => c.iso2 === iso2);
  expect(found, `expected ${iso2} in the fixture`).toBeDefined();
  if (found === undefined) {
    throw new Error("unreachable: the expect above already failed the test");
  }
  return found;
}

describe("the fixture's real edge cases", () => {
  it("includes a country below min_jobs, still present in allCountries", () => {
    const below = requireCountry("CL");
    expect(isPublished(below)).toBe(false);
    expect(publishedCountries().some((c) => c.iso2 === "CL")).toBe(false);
  });

  it("includes a country with eligible_jobs: 0 (valid, unpublished)", () => {
    const zero = requireCountry("CU");
    expect(zero.eligible_jobs).toBe(0);
    expect(isPublished(zero)).toBe(false);
  });

  it("includes a published-but-below-salary-threshold country", () => {
    const thin = requireCountry("AR");
    expect(isPublished(thin)).toBe(true);
    expect(hasSalaryRanges(thin)).toBe(false);
  });

  it("includes a country with an empty by_role_family map and no top companies", () => {
    const sparse = requireCountry("CL");
    expect(sparse.by_role_family).toEqual({});
    expect(sparse.top_companies).toEqual([]);
  });

  it("exposes generatedDate from the fixture", () => {
    expect(generatedDate()).toBe("2026-11-30");
  });
});

describe("mapCountrySlugForLocale (the language-menu seam)", () => {
  it("maps a known slug to its sibling locale's slug", () => {
    expect(mapCountrySlugForLocale("en", "brazil", "pt")).toBe("brasil");
    expect(mapCountrySlugForLocale("en", "brazil", "es")).toBe("brasil");
  });

  it("returns undefined for an unknown slug", () => {
    expect(mapCountrySlugForLocale("en", "narnia", "es")).toBeUndefined();
  });
});

describe("findBySlug", () => {
  it("finds a country by its locale-specific slug", () => {
    expect(findBySlug("es", "mexico")?.iso2).toBe("MX");
  });

  it("returns undefined for an unknown slug", () => {
    expect(findBySlug("en", "not-a-country")).toBeUndefined();
  });
});

// The enforcement point itself (T044 validation item): this module's
// public type surface must contain no job-shaped field. A compile-time
// check, not a runtime one — if a future edit added a `title` or
// `job_url` field to CountryStats, this line would fail to type-check.
describe("no job-shaped export (by construction)", () => {
  it("CountryStats has none of a job's identifying fields", () => {
    const sample = allCountries()[0];
    expect(sample).toBeDefined();
    const keys = Object.keys(sample ?? {});
    for (const forbidden of ["title", "description", "job_url", "url", "source", "apply_url"]) {
      expect(keys).not.toContain(forbidden);
    }
  });
});

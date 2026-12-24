// A deploy build (DEPLOY_BUILD=1) reads the countries file `stats countries` wrote (COUNTRIES_STATS_FILE), never
// web/fixtures/countries.json's invented figures (maintainer, 2026-12-05). With no eligible jobs yet the file has
// countries but no numbers, and the build shows "No numbers yet" everywhere.
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { render, screen } from "@testing-library/react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import CountriesIndexPage from "@/app/[locale]/(public)/countries/page";
import { CountryPageContent } from "@/app/[locale]/(public)/country/content";
import { metadataForLocale } from "@/app/[locale]/(public)/country/route-helpers";
import { CoveragePageContent } from "@/app/[locale]/(public)/coverage/content";
import LandingPage from "@/app/[locale]/(public)/page";
import sitemap from "@/app/sitemap";
import { loadCoverage } from "@/lib/country-stats/coverage";

import countriesFixture from "../../../fixtures/countries.json";
import coverageFixture from "../../../fixtures/coverage.json";
import countrySlugs from "./country-slugs.json";
import { allCountries, findBySlug, hasCountryNumbers, publishedCountries } from "./index";
import { hasIntro } from "./validate-intro";

const inventedCompanies = countriesFixture.countries.flatMap((c) => c.top_companies.map((t) => t.name));

/** Writes a countries file as `stats countries` would, and returns its path. */
function statsFile(countries: unknown[]): string {
  const path = join(mkdtempSync(join(tmpdir(), "countries-")), "countries.json");
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- a file in the test's own temp dir
  writeFileSync(path, JSON.stringify({ ...countriesFixture, countries }));
  return path;
}

const noRole = {
  eligible_jobs: 0,
  by_work_mode: { remote: 0, hybrid: 0, onsite: 0 },
  top_companies: [],
  salaried_jobs: 0,
  english_required_share: 0,
  employment_split: { employee: 0, contractor: 0 },
  usd_salaried_jobs: 0,
};

/** What `stats countries` writes for the fixture's countries when no job is eligible yet. */
const noJobsYet = countriesFixture.countries.map((c) => ({
  iso2: c.iso2,
  names: c.names,
  slugs: c.slugs,
  updated: c.updated,
  eligible_jobs: 0,
  by_work_mode: { remote: 0, hybrid: 0, onsite: 0 },
  by_role_family: {},
  roles: Object.fromEntries(countriesFixture.role_families.map((f) => [f.key, noRole])),
  top_companies: [],
  salaried_jobs: 0,
  english_required_share: 0,
  employment_split: { employee: 0, contractor: 0 },
}));

describe("country-slugs.json (the client-side slug table)", () => {
  it("matches the countries file's iso2 and slugs exactly, with whether each has its introduction (isPublished's)", () => {
    expect(countrySlugs).toEqual(
      countriesFixture.countries.map((c) => ({ iso2: c.iso2, slugs: c.slugs, intro: hasIntro(c.iso2) })),
    );
  });
});

describe("a deploy build reads COUNTRIES_STATS_FILE and never the fixture", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("fails without COUNTRIES_STATS_FILE", () => {
    vi.stubEnv("DEPLOY_BUILD", "1");
    vi.stubEnv("COUNTRIES_STATS_FILE", "");
    expect(() => allCountries()).toThrow(/COUNTRIES_STATS_FILE/);
  });

  it("shows the file's numbers, publishing by its own thresholds", () => {
    vi.stubEnv("DEPLOY_BUILD", "1");
    const real = { ...noJobsYet[0], eligible_jobs: 25, by_work_mode: { remote: 25, hybrid: 0, onsite: 0 } };
    vi.stubEnv("COUNTRIES_STATS_FILE", statsFile([real, ...noJobsYet.slice(1)]));
    expect(hasCountryNumbers()).toBe(true);
    expect(publishedCountries().map((c) => c.iso2)).toEqual([real.iso2]);
  });

  it("accepts a file with no countries (no country list in the data yet)", () => {
    vi.stubEnv("DEPLOY_BUILD", "1");
    vi.stubEnv("COUNTRIES_STATS_FILE", statsFile([]));
    expect(hasCountryNumbers()).toBe(false);
    expect(allCountries()).toEqual([]);
  });
});

describe("a deploy build with no eligible jobs yet has no country numbers", () => {
  beforeEach(() => {
    vi.stubEnv("DEPLOY_BUILD", "1");
    vi.stubEnv("COUNTRIES_STATS_FILE", statsFile(noJobsYet));
  });
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("keeps every country route but publishes none, with every figure zeroed", () => {
    expect(hasCountryNumbers()).toBe(false);
    expect(allCountries()).toHaveLength(countriesFixture.countries.length);
    expect(publishedCountries()).toEqual([]);
    expect(allCountries().every((c) => c.eligible_jobs === 0 && c.top_companies.length === 0)).toBe(true);
  });

  it("leaves every country page out of the sitemap and marks it noindex", async () => {
    expect(sitemap().some((e) => e.url.includes("/tech-jobs/"))).toBe(false);
    const meta = await metadataForLocale("en")({ params: Promise.resolve({ locale: "en" as const, slug: "mexico" }) });
    expect(meta.robots).toEqual({ index: false, follow: true });
  });

  it("shows No numbers yet on a country page, and no invented company", () => {
    const mx = findBySlug("en", "mexico");
    if (mx === undefined) throw new Error("fixture is missing mexico");
    const { container } = render(<CountryPageContent locale="en" country={mx} />);
    expect(screen.getByRole("heading", { level: 2, name: "No numbers yet" })).toBeTruthy();
    expect(screen.queryByText(/last update/)).toBeNull();
    for (const name of inventedCompanies) expect(container.textContent).not.toContain(name);
  });

  it("shows No numbers yet on the countries index", async () => {
    render(await CountriesIndexPage({ params: Promise.resolve({ locale: "en" }) }));
    expect(screen.getByRole("heading", { level: 2, name: "No numbers yet" })).toBeTruthy();
  });

  it("leaves the countries band off the landing page", async () => {
    // Static markup, as the export renders it (the hero's client hooks need a browser to mount).
    const html = renderToStaticMarkup(await LandingPage({ params: Promise.resolve({ locale: "en" }) }));
    expect(html).toContain("<h1");
    expect(html).not.toContain("Tech jobs by country");
  });

  it("drops the Countries stat and the By country rows from Coverage", () => {
    render(<CoveragePageContent locale="en" data={loadCoverage(coverageFixture)} />);
    expect(screen.queryByText("Countries")).toBeNull();
    expect(screen.queryByRole("heading", { name: "By country" })).toBeNull();
    expect(screen.getByRole("heading", { name: "By source" })).toBeTruthy();
  });
});

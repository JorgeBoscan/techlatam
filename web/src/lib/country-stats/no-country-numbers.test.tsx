// A deploy build (DEPLOY_BUILD=1) has no real country numbers until `stats` writes countries, so it must
// publish none of web/fixtures/countries.json's invented figures (maintainer, 2026-12-05).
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

const inventedCompanies = countriesFixture.countries.flatMap((c) => c.top_companies.map((t) => t.name));

describe("country-slugs.json (the client-side slug table)", () => {
  it("matches the countries file's iso2 and slugs exactly", () => {
    expect(countrySlugs).toEqual(countriesFixture.countries.map((c) => ({ iso2: c.iso2, slugs: c.slugs })));
  });
});

describe("a deploy build has no country numbers", () => {
  beforeEach(() => {
    vi.stubEnv("DEPLOY_BUILD", "1");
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
    expect(screen.getByRole("heading", { name: "By job board" })).toBeTruthy();
  });
});

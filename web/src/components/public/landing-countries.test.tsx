import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { allCountries, publishedCountries } from "@/lib/country-stats";

import { LANDING_COUNTRY_COUNT, LandingCountriesTeaser } from "./landing-countries";

const shown = Math.min(publishedCountries().length, LANDING_COUNTRY_COUNT);

describe("LandingCountriesTeaser", () => {
  it("ends the grid with a '+N more' card whose N is every other configured country", () => {
    const html = renderToStaticMarkup(
      <LandingCountriesTeaser locale="en" countries={publishedCountries()} total={allCountries().length + 5} />,
    );
    const n = allCountries().length + 5 - shown;
    expect(html).toContain(`+ ${String(n)} more countries`);
    expect(html).toContain(`aria-label="See all ${String(n)} more countries"`);
    expect(html.lastIndexOf('href="/en/countries"')).toBeGreaterThan(html.lastIndexOf("jobs →"));
    expect(html).not.toContain("All countries");
  });

  it("says 'See all countries' when no country is left out", () => {
    const html = renderToStaticMarkup(
      <LandingCountriesTeaser locale="en" countries={publishedCountries()} total={shown} />,
    );
    expect(html).toContain("See all countries");
    expect(html).not.toContain("more countries");
  });

  it("shows the coverage subtitle and a decorative map", () => {
    const html = renderToStaticMarkup(
      <LandingCountriesTeaser locale="es" countries={publishedCountries()} total={20} />,
    );
    expect(html).toContain("Cubrimos todos los países de América Latina");
    expect(html).toMatch(/<svg[^>]*aria-hidden="true"[^>]*pointer-events-none/);
  });
});

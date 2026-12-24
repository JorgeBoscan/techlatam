import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { countriesFile } from "@/lib/country-stats/countries-source";
import { landingStripView } from "@/lib/country-stats/live-views";

import { LandingCountriesBand, LiveLandingCountries } from "./landing-countries";

const built = landingStripView(countriesFile(), "en");
const shown = built.cards.length;

describe("LandingCountriesBand", () => {
  it("ends the grid with a '+N more' card whose N is every other configured country", () => {
    const html = renderToStaticMarkup(<LandingCountriesBand locale="en" view={{ ...built, more: 7 }} built={built} />);
    expect(html).toContain("+ 7 more countries");
    expect(html).toContain('aria-label="See all 7 more countries"');
    expect(html.lastIndexOf('href="/en/countries"')).toBeGreaterThan(html.lastIndexOf("jobs →"));
    expect(html).not.toContain("All countries");
  });

  it("says '1 more country' in the singular", () => {
    const html = renderToStaticMarkup(<LandingCountriesBand locale="en" view={{ ...built, more: 1 }} built={built} />);
    expect(html).toContain("+ 1 more country<");
    expect(html).toContain('aria-label="See 1 more country"');
    const es = landingStripView(countriesFile(), "es");
    expect(renderToStaticMarkup(<LandingCountriesBand locale="es" view={{ ...es, more: 1 }} built={es} />)).toContain(
      "+ 1 país más<",
    );
    expect(renderToStaticMarkup(<LandingCountriesBand locale="pt" view={{ ...es, more: 1 }} built={es} />)).toContain(
      "+ 1 país a mais<",
    );
  });

  it("says 'See all countries' when no country is left out", () => {
    const html = renderToStaticMarkup(<LandingCountriesBand locale="en" view={{ ...built, more: 0 }} built={built} />);
    expect(html).toContain("See all countries");
    expect(html).not.toContain("more countries");
  });

  it("shows the coverage subtitle and a decorative map", () => {
    const view = landingStripView(countriesFile(), "es");
    const html = renderToStaticMarkup(<LandingCountriesBand locale="es" view={view} built={view} />);
    expect(html).toContain("Cubrimos todos los países de América Latina");
    expect(html).toMatch(/<svg[^>]*aria-hidden="true"[^>]*pointer-events-none/);
  });

  it("draws a country with no page of this build as the same card, as text", () => {
    const first = built.cards[0];
    if (first === undefined) throw new Error("fixture has no country");
    const view = { ...built, cards: [{ ...first, path: null }, ...built.cards.slice(1)] };
    const doc = new DOMParser().parseFromString(
      renderToStaticMarkup(<LandingCountriesBand locale="en" view={view} built={built} />),
      "text/html",
    );
    const cards = [...doc.querySelectorAll("section .grid > *")];
    const [text, linked] = [cards[0], cards[1]];
    expect(text?.tagName).toBe("DIV");
    expect(linked?.tagName).toBe("A");
    expect(text?.className).toBe(linked?.className);
    expect(text?.getAttribute("href")).toBeNull();
    expect(doc.querySelectorAll("section .grid > a")).toHaveLength(shown); // the other cards and the "more" link
    expect(text?.textContent).not.toContain("→"); // the arrow implies a link
    expect(text?.textContent).toMatch(/\d jobs$/);
    expect(linked?.textContent).toContain("jobs →");
  });

  it("marks for the scroll reveal only what the build had", () => {
    const first = built.cards[0];
    if (first === undefined) throw new Error("fixture has no country");
    const stranger = { ...first, iso2: "ZZ", name: "Atlantis", path: null };
    const html = renderToStaticMarkup(
      <LandingCountriesBand locale="en" view={{ ...built, cards: [stranger, ...built.cards] }} built={built} />,
    );
    const doc = new DOMParser().parseFromString(html, "text/html");
    const marks = [...doc.querySelectorAll("section .grid > *")].map((el) => el.hasAttribute("data-reveal"));
    expect(marks).toEqual([false, ...Array.from({ length: shown + 1 }, () => true)]);
  });
});

describe("LiveLandingCountries", () => {
  it("draws the built band before any answer", () => {
    const html = renderToStaticMarkup(<LiveLandingCountries locale="en" build={built} generated="2026-11-30" />);
    expect(html).toContain('id="countries"');
    expect(html).toContain("Brazil");
  });

  it("draws no band when the build has no published country", () => {
    const html = renderToStaticMarkup(
      <LiveLandingCountries locale="en" build={{ cards: [], more: 0 }} generated="2026-11-30" />,
    );
    expect(html).toBe("");
  });
});

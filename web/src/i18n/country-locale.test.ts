import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

import { describe, expect, it } from "vitest";

import { COUNTRY_LOCALE, countryIn, PT_COUNTRY_PREPOSITION } from "./country-locale";

describe("country-locale.ts stays pinned to schemas/profile.v1.json", () => {
  // The API and the MCP tools refuse a profile whose country is not in profile.v1's `location.country` enum; the website's
  // selects offer COUNTRY_LOCALE's keys. A country added to one and not the other fails here.
  const schema = JSON.parse(readFileSync(resolve(__dirname, "../../../schemas/profile.v1.json"), "utf8")) as {
    properties: { location: { properties: { country: { enum: string[] } } } };
  };

  it("lists exactly the countries the server accepts", () => {
    const served = schema.properties.location.properties.country.enum;
    expect(new Set(Object.keys(COUNTRY_LOCALE))).toEqual(new Set(served));
    expect(Object.keys(COUNTRY_LOCALE)).toHaveLength(served.length);
  });
});

describe("Portuguese country phrases (v0-33, FR-012)", () => {
  it("has a preposition for every served country, and for none that is not served", () => {
    expect(new Set(Object.keys(PT_COUNTRY_PREPOSITION))).toEqual(new Set(Object.keys(COUNTRY_LOCALE)));
  });

  it("builds the phrase with the right article, and leaves en and es names bare", () => {
    expect(countryIn("pt", "BR", "Brasil")).toBe("no Brasil");
    expect(countryIn("pt", "CO", "Colômbia")).toBe("na Colômbia");
    expect(countryIn("pt", "CU", "Cuba")).toBe("em Cuba");
    expect(countryIn("en", "BR", "Brazil")).toBe("Brazil");
    expect(countryIn("es", "BR", "Brasil")).toBe("Brasil");
  });

  it('leaves no "no/na" placeholder in any pt or es string', () => {
    const dir = resolve(__dirname, "../locales");
    for (const locale of ["pt", "es"]) {
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- fixed locale folders of the repo, never input.
      for (const file of readdirSync(resolve(dir, locale))) {
        // eslint-disable-next-line security/detect-non-literal-fs-filename -- same fixed folders.
        expect(readFileSync(resolve(dir, locale, file), "utf8"), `${locale}/${file}`).not.toMatch(/\bno\/na\b/);
      }
    }
  });
});

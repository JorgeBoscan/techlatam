import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { describe, expect, it } from "vitest";

import { COUNTRY_LOCALE } from "./country-locale";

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

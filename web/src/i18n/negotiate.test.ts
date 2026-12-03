import { describe, expect, it } from "vitest";

import { negotiateLocale } from "./negotiate";

describe("negotiateLocale", () => {
  // The five steps.
  it("returns the account locale when present", () => {
    expect(negotiateLocale({ accountLocale: "es" })).toBe("es");
  });

  it("returns the stored locale when present and there is no account locale", () => {
    expect(negotiateLocale({ storedLocale: "pt" })).toBe("pt");
  });

  it("matches the first supported browser language", () => {
    expect(negotiateLocale({ browserLanguages: ["fr-FR", "es-CL", "en-US"] })).toBe("es");
  });

  it("matches a supported country via the country-locale map", () => {
    expect(negotiateLocale({ viewerCountry: "BR" })).toBe("pt");
  });

  it("falls back to en when nothing else resolves", () => {
    expect(negotiateLocale({})).toBe("en");
  });

  // The four precedence relations.
  it("account locale beats a stored choice", () => {
    expect(negotiateLocale({ accountLocale: "en", storedLocale: "es" })).toBe("en");
  });

  it("stored choice beats the browser", () => {
    expect(negotiateLocale({ storedLocale: "en", browserLanguages: ["es-CL"] })).toBe("en");
  });

  it("the browser beats the country", () => {
    expect(negotiateLocale({ browserLanguages: ["en-US"], viewerCountry: "BR" })).toBe("en");
  });

  it("the country beats en", () => {
    expect(negotiateLocale({ viewerCountry: "AR" })).toBe("es");
  });

  // Edge cases.
  it("matches on the primary subtag, ignoring region", () => {
    expect(negotiateLocale({ browserLanguages: ["pt-PT"] })).toBe("pt");
  });

  it("an empty browser-languages array falls through to the next step", () => {
    expect(negotiateLocale({ browserLanguages: [], viewerCountry: "MX" })).toBe("es");
  });

  it("a browser reporting only unsupported languages falls through to the country, then to en", () => {
    expect(negotiateLocale({ browserLanguages: ["fr-FR", "de-DE"], viewerCountry: "BR" })).toBe("pt");
    expect(negotiateLocale({ browserLanguages: ["fr-FR", "de-DE"] })).toBe("en");
  });

  it("an unknown country code falls to en rather than throwing", () => {
    expect(() => negotiateLocale({ viewerCountry: "ZZ" })).not.toThrow();
    expect(negotiateLocale({ viewerCountry: "ZZ" })).toBe("en");
  });

  it("matches a country code case-insensitively", () => {
    expect(negotiateLocale({ viewerCountry: "br" })).toBe("pt");
  });
});

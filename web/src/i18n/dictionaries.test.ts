import { describe, expect, it } from "vitest";

import { t, tPlural } from "./dictionaries";

describe("t", () => {
  it("looks up a flat key", () => {
    expect(t("en", "common", "siteName")).toBe("techlatam");
  });

  it("looks up a nested key by dotted path", () => {
    expect(t("en", "common", "themeMenu.light")).toBe("Light");
    expect(t("es", "common", "themeMenu.light")).toBe("Claro");
    expect(t("pt", "common", "themeMenu.light")).toBe("Claro");
  });

  it("interpolates a {name}-style placeholder", () => {
    expect(t("en", "common", "localeMenu.optionLabel", { language: "Español" })).toBe("Switch to Español");
  });

  it("leaves an unmatched placeholder untouched", () => {
    expect(t("en", "common", "localeMenu.optionLabel")).toBe("Switch to {language}");
  });
});

describe("tPlural", () => {
  it.each([
    ["en", 1, "1 eligible job"],
    ["en", 2, "2 eligible jobs"],
    ["en", 1234, "1,234 eligible jobs"],
    ["es", 1, "1 empleo disponible"],
    ["es", 0, "0 empleos disponibles"],
    ["pt", 1, "1 vaga elegível"],
    ["pt", 5, "5 vagas elegíveis"],
  ] as const)("%s, %i", (locale, count, want) => {
    expect(tPlural(locale, "countries", "index.jobsCount", count)).toBe(want);
  });
});

describe("tPlural on the Coverage page", () => {
  it.each([
    ["en", "boards.jobsCount", 1, "1 job"],
    ["en", "companies.jobsCount", 3, "3 jobs"],
    ["es", "countries.jobsCount", 1, "1 empleo"],
    ["pt", "countries.jobsCount", 1, "1 vaga"],
    ["pt", "boards.jobsCount", 2, "2 vagas"],
  ] as const)("%s %s %i", (locale, key, count, want) => {
    expect(tPlural(locale, "coverage", key, count)).toBe(want);
  });
});

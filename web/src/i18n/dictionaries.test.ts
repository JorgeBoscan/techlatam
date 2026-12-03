import { describe, expect, it } from "vitest";

import { t } from "./dictionaries";

describe("t", () => {
  it("looks up a flat key", () => {
    expect(t("en", "common", "siteName")).toBe("TechLatam");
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

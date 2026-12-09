import { describe, expect, it } from "vitest";

import { formatLanguageTag, parseLanguageTag, suggestLanguages } from "./language-tags";

describe("language tags", () => {
  it("draws a language the way the design does: the name, then the level in brackets", () => {
    expect(formatLanguageTag("en", { code: "es", level: "native" })).toBe("Spanish (native)");
    expect(formatLanguageTag("en", { code: "en", level: "C1" })).toBe("English (C1)");
  });

  it("names the language in the page's locale", () => {
    expect(formatLanguageTag("es", { code: "en", level: "B2" })).toBe("Inglés (B2)");
    expect(formatLanguageTag("pt", { code: "es", level: "native" })).toBe("Espanhol (nativo)");
  });

  it("reads the design's form, in any locale's spelling, and the schema's code:level form", () => {
    expect(parseLanguageTag("Spanish (native)")).toEqual({ code: "es", level: "native" });
    expect(parseLanguageTag("english (c1)")).toEqual({ code: "en", level: "C1" });
    expect(parseLanguageTag("Portugués (nativo)")).toEqual({ code: "pt", level: "native" });
    expect(parseLanguageTag("es:native")).toEqual({ code: "es", level: "native" });
    expect(parseLanguageTag("EN:b2")).toEqual({ code: "en", level: "B2" });
  });

  it("refuses what it does not understand instead of inventing a code", () => {
    expect(parseLanguageTag("Klingonese (native)")).toBeUndefined();
    expect(parseLanguageTag("Spanish")).toBeUndefined();
    expect(parseLanguageTag("Spanish (fluent)")).toBeUndefined();
    expect(parseLanguageTag("es:fluent")).toBeUndefined();
  });

  it("round-trips every language the form can hold", () => {
    for (const code of ["es", "en", "pt", "fr", "de"]) {
      const entry = { code, level: "C1" as const };
      expect(parseLanguageTag(formatLanguageTag("en", entry))).toEqual(entry);
      expect(parseLanguageTag(formatLanguageTag("es", entry))).toEqual(entry);
    }
  });
});

describe("language suggestions", () => {
  const shown = (text: string, locale: "en" | "es" | "pt" = "en"): string[] =>
    suggestLanguages(locale, text).map((entry) => formatLanguageTag(locale, entry));

  it.each([
    ["english c1", ["English (C1)"]],
    ["English C1", ["English (C1)"]],
    ["English - C1", ["English (C1)"]],
    ["English – C1", ["English (C1)"]],
    ["English: C1", ["English (C1)"]],
    ["English, C1", ["English (C1)"]],
    ["English / C1", ["English (C1)"]],
    ["English (C1)", ["English (C1)"]],
    ["ingles c1", ["English (C1)"]],
    ["Inglés C1", ["English (C1)"]],
    ["Spanish native", ["Spanish (native)"]],
    ["español nativo", ["Spanish (native)"]],
    ["Português nativo", ["Portuguese (native)"]],
    ["english c", ["English (C2)", "English (C1)"]],
  ])("%s narrows to %j", (text, expected) => {
    expect(shown(text)).toEqual(expected);
  });

  it("lists every level of a language from the start of its name, native first", () => {
    expect(shown("eng")).toEqual([
      "English (native)",
      "English (C2)",
      "English (C1)",
      "English (B2)",
      "English (B1)",
      "English (A2)",
      "English (A1)",
    ]);
  });

  it("shows names in the page's locale whatever language was typed", () => {
    expect(shown("english c1", "es")).toEqual(["Inglés (C1)"]);
    expect(shown("ingles b2", "pt")).toEqual(["Inglês (B2)"]);
  });

  it.each(["", "   ", "xyzzy", "english fluent", "english advanced", "english z9"])(
    "offers nothing for %j: it never guesses",
    (text) => {
      expect(shown(text)).toEqual([]);
    },
  );

  it("puts Spanish, English and Portuguese first", () => {
    // "e" matches Spanish through "español", English, and others such as Estonian.
    const codes = [...new Set(suggestLanguages("en", "e", 100).map((entry) => entry.code))];
    expect(codes.slice(0, 2)).toEqual(["es", "en"]);
    expect(codes.length).toBeGreaterThan(2);
  });

  it("caps the list", () => {
    expect(suggestLanguages("en", "a").length).toBeLessThanOrEqual(8);
  });
});

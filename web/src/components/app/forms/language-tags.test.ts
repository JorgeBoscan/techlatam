import { describe, expect, it } from "vitest";

import { formatLanguageTag, parseLanguageTag } from "./language-tags";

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

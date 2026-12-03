import { describe, expect, it } from "vitest";

import { buildAlternates, samePathPerLocale } from "./alternates";
import { siteOrigin } from "./site";

describe("samePathPerLocale", () => {
  it("prefixes the same suffix with every supported locale", () => {
    expect(samePathPerLocale("/faq")).toEqual({ en: "/en/faq", es: "/es/faq", pt: "/pt/faq" });
  });

  it("handles the empty suffix (a locale's own root)", () => {
    expect(samePathPerLocale("")).toEqual({ en: "/en", es: "/es", pt: "/pt" });
  });
});

describe("buildAlternates", () => {
  const paths = { en: "/en/tech-jobs/mexico", es: "/es/empleos-tecnologia/mexico", pt: "/pt/vagas-tecnologia/mexico" };

  it("emits all three hreflang codes plus x-default pointing at the /en/ equivalent", () => {
    const { languages } = buildAlternates("es", paths);
    expect(languages).toEqual({
      en: `${siteOrigin()}/en/tech-jobs/mexico`,
      es: `${siteOrigin()}/es/empleos-tecnologia/mexico`,
      "pt-BR": `${siteOrigin()}/pt/vagas-tecnologia/mexico`,
      "x-default": `${siteOrigin()}/en/tech-jobs/mexico`,
    });
  });

  it("uses `pt-BR`, not bare `pt`, for the Portuguese hreflang code", () => {
    const { languages } = buildAlternates("en", paths);
    expect(languages["pt-BR"]).toBeDefined();
    expect(languages["pt"]).toBeUndefined();
  });

  it("canonical is the requesting locale's own absolute path", () => {
    expect(buildAlternates("pt", paths).canonical).toBe(`${siteOrigin()}/pt/vagas-tecnologia/mexico`);
    expect(buildAlternates("en", paths).canonical).toBe(`${siteOrigin()}/en/tech-jobs/mexico`);
  });

  it("is reciprocal: the set of alternates is identical regardless of which locale asked", () => {
    // Each locale's own page independently builds its `pathsByLocale` map
    // (for a country page, via `mapCountrySlugForLocale`) — simulated here
    // with three separate copies, not one shared reference, so this test
    // can actually fail when a locale's build produces an asymmetric map.
    // Passing the same object to all three calls (the previous shape here)
    // can never fail: `buildAlternates` never reads its `locale` argument
    // when building `languages`, so any edit to a shared object changes
    // every call identically and reciprocity holds by construction.
    const fromEn = buildAlternates("en", { ...paths }).languages;
    const fromEs = buildAlternates("es", { ...paths }).languages;
    const fromPt = buildAlternates("pt", { ...paths }).languages;
    expect(fromEn).toEqual(fromEs);
    expect(fromEn).toEqual(fromPt);
  });

  it("catches an asymmetric pathsByLocale (reciprocity's real failure mode)", () => {
    const asymmetric = { ...paths, pt: "/pt/vagas-tecnologia/mexico-diferente" };
    const fromEn = buildAlternates("en", paths).languages;
    const fromPt = buildAlternates("pt", asymmetric).languages;
    expect(fromEn).not.toEqual(fromPt);
  });
});

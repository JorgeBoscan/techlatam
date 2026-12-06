// WP10 (T049–T052) — the mechanically checkable part of the country
// introductions in `web/content/countries/**`. The editorial quality of
// the prose is not checkable here; it is what C-013's maintainer
// sign-off is for, and the files carry a draft marker saying so.
//
// This file lives under `scripts/__tests__/` rather than next to the
// content it checks because `vitest.config.ts` only collects
// `src/**` and `scripts/**`; `content/**` is not on that list and a
// test placed there would silently never run. Nothing in WP09's or
// WP02's files is modified to make it run.
//
// Every absence assertion below ("no digits", "names match") is paired
// with a positive control over the same predicate, so a predicate that
// can never fire would red the suite rather than pass silently.

import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { countryIntroParagraphs } from "@/app/[locale]/(public)/country/intro";
import { SUPPORTED_LOCALES } from "@/i18n/locales";
import { publishedCountries } from "@/lib/country-stats";
import { hasIntro, validateIntroSets } from "@/lib/country-stats/validate-intro";

/** The draft marker every file opens with (T052). Identical in all twelve files; WP09's renderer strips it before rendering. */
const DRAFT_MARKER =
  "<!-- DRAFT: awaiting the maintainer sign-off required by C-013. Not reviewed, not approved for publication. -->";

const CONTENT_DIR = join(process.cwd(), "content/countries");

/** T049 validation: "never state a figure in the prose" — any digit in the rendered prose is a violation. */
function hasDigit(prose: string): boolean {
  return /\d/u.test(prose);
}

function readRaw(iso2: string, locale: string): string {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- iso2/locale come only from publishedCountries()/SUPPORTED_LOCALES, closed fixture/route data, never external input.
  return readFileSync(join(CONTENT_DIR, `${iso2}.${locale}.md`), "utf8");
}

describe("country introductions", () => {
  const published = publishedCountries();

  it("the fixture publishes at least one country (otherwise every check below is vacuous)", () => {
    expect(published.length).toBeGreaterThan(0);
  });

  for (const country of published) {
    for (const locale of SUPPORTED_LOCALES) {
      describe(`${country.iso2}.${locale}`, () => {
        it("opens with the draft marker", () => {
          expect(readRaw(country.iso2, locale).startsWith(DRAFT_MARKER)).toBe(true);
        });

        it("has prose after the marker", () => {
          expect(countryIntroParagraphs(country.iso2, locale).join(" ").length).toBeGreaterThan(0);
        });

        it("names the country exactly as the fixture does", () => {
          const prose = countryIntroParagraphs(country.iso2, locale).join(" ");
          // eslint-disable-next-line security/detect-object-injection -- locale: Locale is SUPPORTED_LOCALES, a closed three-member union, never external input.
          expect(prose).toContain(country.names[locale]);
        });

        it("states no figure", () => {
          expect(hasDigit(countryIntroParagraphs(country.iso2, locale).join(" "))).toBe(false);
        });

        it("the rendered prose does not contain the draft marker", () => {
          const prose = countryIntroParagraphs(country.iso2, locale).join(" ");
          expect(prose).not.toContain("DRAFT");
          expect(prose).not.toContain("C-013");
        });
      });
    }
  }
});

describe("positive controls (the checks above can fire)", () => {
  it("hasDigit flags a figure", () => {
    expect(hasDigit("Around 20 openings are usually listed here.")).toBe(true);
  });

  it("the draft-marker check fails on a file that lacks it", () => {
    expect("Some introduction without a marker.".startsWith(DRAFT_MARKER)).toBe(false);
  });

  it("the country-name check fails on the wrong name", () => {
    expect("Esta pagina trata de Mexico.").not.toContain("México");
  });

  it("hasIntro needs all three locales, each non-empty", () => {
    const dir = mkdtempSync(join(tmpdir(), "wp10-intros-"));
    try {
      const write = (lang: string, text: string): void => {
        // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is this test's own mkdtempSync result; never external input.
        writeFileSync(join(dir, `HT.${lang}.md`), text, "utf8");
      };
      expect(hasIntro("HT", dir)).toBe(false);
      write("en", "Present.");
      write("es", "   \n");
      expect(hasIntro("HT", dir)).toBe(false);
      write("es", "Presente.");
      expect(hasIntro("HT", dir)).toBe(false);
      write("pt", "Presente.");
      expect(hasIntro("HT", dir)).toBe(true);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it("validateIntroSets flags a half-present introduction, and nothing when it is complete or absent", () => {
    const dir = mkdtempSync(join(tmpdir(), "wp10-intros-"));
    try {
      const country = { iso2: "HT" };
      expect(validateIntroSets([country], dir)).toEqual([]);
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is this test's own mkdtempSync result; never external input.
      writeFileSync(join(dir, "HT.en.md"), "Present and non-empty.", "utf8");
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- same as above.
      writeFileSync(join(dir, "HT.es.md"), "   \n", "utf8");
      // HT.pt.md deliberately absent.
      const violations = validateIntroSets([country], dir);
      expect(violations.map((v) => v.field)).toEqual(["content/countries/HT.es.md", "content/countries/HT.pt.md"]);
      expect(violations[0]?.message).toContain("empty");
      expect(violations[1]?.message).toContain("missing");

      // eslint-disable-next-line security/detect-non-literal-fs-filename -- same as above.
      writeFileSync(join(dir, "HT.es.md"), "Now non-empty.", "utf8");
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- same as above.
      writeFileSync(join(dir, "HT.pt.md"), "Now present.", "utf8");
      expect(validateIntroSets([country], dir)).toEqual([]);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  });
});

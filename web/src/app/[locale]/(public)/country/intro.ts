// Reads the hand-written per-country introduction (data-model.md's CountryIntro) from
// web/content/countries/{iso2}.{lang}.md, one file per published country and language. The build's
// published-country-needs-an-introduction check fails if one is missing; the page never inlines the prose.
import { readFileSync } from "node:fs";
import { join } from "node:path";

import type { Locale } from "@/i18n/locales";

/** Strips a leading HTML comment block (an editor's note at the top of a file is never shown), then trims. */
function stripLeadingComment(markdown: string): string {
  return markdown.replace(/^\s*<!--[\s\S]*?-->\s*/u, "").trim();
}

/** Splits markdown into paragraphs on blank lines. No markdown-to-HTML rendering (no such dependency is installed) — plain paragraphs are what F19 needs. */
export function introParagraphs(markdown: string): readonly string[] {
  return stripLeadingComment(markdown)
    .split(/\n\s*\n/u)
    .map((p) => p.trim())
    .filter((p) => p.length > 0);
}

export function countryIntroParagraphs(iso2: string, locale: Locale): readonly string[] {
  const path = join(process.cwd(), "content/countries", `${iso2}.${locale}.md`);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- iso2/locale are both validated, closed-shape fixture/route data, never external input.
  return introParagraphs(readFileSync(path, "utf8"));
}

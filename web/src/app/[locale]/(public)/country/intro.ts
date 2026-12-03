// Reads the hand-written per-country introduction (data-model.md's
// CountryIntro). WP10 hasn't landed yet (not a WP09 dependency), so
// web/content/countries/{iso2}.{lang}.md today holds a clearly-marked
// placeholder this WP wrote only so the build (and T043's
// published-country-needs-an-introduction check) can pass — see this
// WP's handover note. The page must not inline real prose here, which
// WP10 would then have to duplicate or fight (T045 step 4).
import { readFileSync } from "node:fs";
import { join } from "node:path";

import type { Locale } from "@/i18n/locales";

/** Strips a leading HTML comment block (used by the placeholder files to mark themselves), then trims. */
function stripLeadingComment(markdown: string): string {
  return markdown.replace(/^\s*<!--[\s\S]*?-->\s*/u, "").trim();
}

/** Splits markdown into paragraphs on blank lines. No markdown-to-HTML rendering (no such dependency is installed) — plain paragraphs are what F19 needs. */
export function countryIntroParagraphs(iso2: string, locale: Locale): readonly string[] {
  const path = join(process.cwd(), "content/countries", `${iso2}.${locale}.md`);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- iso2/locale are both validated, closed-shape fixture/route data, never external input.
  const raw = readFileSync(path, "utf8");
  const body = stripLeadingComment(raw);
  return body
    .split(/\n\s*\n/u)
    .map((p) => p.trim())
    .filter((p) => p.length > 0);
}

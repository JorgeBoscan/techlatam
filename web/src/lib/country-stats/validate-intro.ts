// The country introductions on disk (`web/content/countries/{iso2}.{lang}.md`). Server-only, like
// countries-source.ts: it reads the filesystem, so client components never import it (they import
// country-routes.ts).
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

import type { CountryStats } from "./types";
import type { Violation } from "./validate";

const INTRO_LOCALES = ["en", "es", "pt"] as const;
const CONTENT_DIR = join(process.cwd(), "content/countries");

function introProblem(contentDir: string, iso2: string, lang: string): Violation | undefined {
  const field = `content/countries/${iso2}.${lang}.md`;
  const path = join(contentDir, `${iso2}.${lang}.md`);
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- iso2 comes from the validated countries file, lang from INTRO_LOCALES; never request input.
  if (!existsSync(path)) {
    return { country: iso2, field, message: "is missing" };
  }
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- same as above.
  if (readFileSync(path, "utf8").trim().length === 0) {
    return { country: iso2, field, message: "exists but is empty" };
  }
  return undefined;
}

function introProblems(contentDir: string, iso2: string): Violation[] {
  return INTRO_LOCALES.flatMap((lang) => introProblem(contentDir, iso2, lang) ?? []);
}

/** Whether the country has a non-empty introduction in all three locales (part of isPublished: maintainer, 2026-12-06). */
export function hasIntro(iso2: string, contentDir: string = CONTENT_DIR): boolean {
  return introProblems(contentDir, iso2).length === 0;
}

/**
 * A half-present introduction (some locales written, others missing or empty) is a mistake in the content, not
 * an unpublished country, so the build reports it. No introduction at all is fine: the country is unpublished.
 */
export function validateIntroSets(
  countries: readonly Pick<CountryStats, "iso2">[],
  contentDir: string = CONTENT_DIR,
): Violation[] {
  return countries.flatMap((c) => {
    const problems = introProblems(contentDir, c.iso2);
    return problems.length < INTRO_LOCALES.length ? problems : [];
  });
}

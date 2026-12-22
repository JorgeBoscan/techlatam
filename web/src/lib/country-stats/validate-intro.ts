// The country introductions on disk (`web/content/countries/{iso2}.{lang}.md`). Server-only, like
// countries-source.ts: it reads the filesystem, so client components never import it (they import
// country-routes.ts).
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

import type { CountryStats } from "./types";
import type { Violation } from "./validate";

const INTRO_LOCALES = ["en", "es", "pt"] as const;
const CONTENT_DIR = join(process.cwd(), "content/countries");
const CONTENT_ROOT = join(process.cwd(), "content");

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

// Introductions for a country by job type page (v1-52): one text per job type and language
// (`content/roles/{key}.{lang}.md`), and an optional override for one country
// (`content/country-roles/{ISO2}.{key}.{lang}.md`). A set is the three languages of one of them.

/** The only placeholders an introduction may use; any other `{word}` fails the build. */
export const ROLE_INTRO_PLACEHOLDERS: readonly string[] = ["country", "in_country"];

type RoleIntroLocale = (typeof INTRO_LOCALES)[number];

function roleSet(root: string, iso2: string | undefined, key: string): Record<RoleIntroLocale, string> {
  const name = (lang: string): string => (iso2 === undefined ? `${key}.${lang}.md` : `${iso2}.${key}.${lang}.md`);
  const dir = join(root, iso2 === undefined ? "roles" : "country-roles");
  return { en: join(dir, name("en")), es: join(dir, name("es")), pt: join(dir, name("pt")) };
}

function presenceProblem(path: string, subject: string): Violation | undefined {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- the path is built from validated keys and a fixed language list, never request input.
  if (!existsSync(path)) {
    return { country: subject, field: path, message: "is missing" };
  }
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- same as above.
  return readFileSync(path, "utf8").trim().length === 0
    ? { country: subject, field: path, message: "exists but is empty" }
    : undefined;
}

function placeholderProblem(path: string, subject: string): Violation | undefined {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- same as above; only called for files that exist.
  const text = readFileSync(path, "utf8");
  const unknown = [...text.matchAll(/\{([^{}\s]*)\}/gu)]
    .map((m) => m[1] ?? "")
    .find((n) => !ROLE_INTRO_PLACEHOLDERS.includes(n));
  return unknown === undefined
    ? undefined
    : { country: subject, field: path, message: `uses unknown placeholder {${unknown}}` };
}

function presenceProblems(set: Record<RoleIntroLocale, string>, subject: string): Violation[] {
  // eslint-disable-next-line security/detect-object-injection -- lang comes from the fixed INTRO_LOCALES tuple.
  return INTRO_LOCALES.flatMap((lang) => presenceProblem(set[lang], subject) ?? []);
}

/**
 * The files of the introduction a country by job type page shows: the country's override when its set is complete,
 * otherwise the job type's own; `undefined` when neither set is complete (the page is then not published).
 */
export function roleIntroFiles(
  iso2: string,
  key: string,
  root: string = CONTENT_ROOT,
): Record<RoleIntroLocale, string> | undefined {
  const sets = [roleSet(root, iso2, key), roleSet(root, undefined, key)];
  return sets.find((set) => presenceProblems(set, key).length === 0);
}

const roleIntroMemo = new Map<string, boolean>();

/** Whether the page has an introduction in all three languages (part of `isRolePublished`). Memoised per build. */
export function hasRoleIntro(iso2: string, key: string, root: string = CONTENT_ROOT): boolean {
  const id = `${root}|${iso2}|${key}`;
  const known = roleIntroMemo.get(id);
  if (known !== undefined) {
    return known;
  }
  const found = roleIntroFiles(iso2, key, root) !== undefined;
  roleIntroMemo.set(id, found);
  return found;
}

/**
 * A half-present set (some languages written, others missing or empty), or a file with an unknown placeholder, is a
 * mistake in the content and fails the build; no set at all is fine (the page is unpublished). Applies to the job
 * type sets and to every country's override sets.
 */
export function validateRoleIntroSets(
  countries: readonly Pick<CountryStats, "iso2">[],
  keys: readonly string[],
  root: string = CONTENT_ROOT,
): Violation[] {
  const sets = keys.flatMap((key) => [
    { set: roleSet(root, undefined, key), subject: key },
    ...countries.map((c) => ({ set: roleSet(root, c.iso2, key), subject: `${c.iso2}/${key}` })),
  ]);
  return sets.flatMap(({ set, subject }) => {
    const missing = presenceProblems(set, subject);
    if (missing.length === INTRO_LOCALES.length) {
      return [];
    }
    return [
      ...missing,
      ...Object.values(set).flatMap((path) =>
        missing.some((m) => m.field === path) ? [] : (placeholderProblem(path, subject) ?? []),
      ),
    ];
  });
}

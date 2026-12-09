import { t } from "@/i18n/dictionaries";
import { type Locale, localeToBcp47, SUPPORTED_LOCALES } from "@/i18n/locales";

import { CEFR_LEVELS } from "./profile-document";

/** One language of a profile: an ISO 639-1 code and a CEFR level or "native" (`profile.v1`'s `language`). */
export interface LanguageEntry {
  code: string;
  level: (typeof CEFR_LEVELS)[number];
}

const LETTERS = "abcdefghijklmnopqrstuvwxyz";
/** The words for "native" in each locale, besides the schema's own. Levels are matched case-insensitively. */
const NATIVE_WORDS: ReadonlySet<string> = new Set(["native", "nativo", "nativa"]);

let namesToCodes: ReadonlyMap<string, string> | undefined;

/** Every language name the platform knows, in each supported locale, lower-cased, mapped to its two-letter code. */
function languageNameIndex(): ReadonlyMap<string, string> {
  if (namesToCodes) return namesToCodes;
  const index = new Map<string, string>();
  for (const locale of SUPPORTED_LOCALES) {
    const names = new Intl.DisplayNames([localeToBcp47(locale)], { type: "language", fallback: "none" });
    for (const first of LETTERS) {
      for (const second of LETTERS) {
        const code = `${first}${second}`;
        const name = names.of(code);
        if (name !== undefined && name !== code) index.set(name.toLowerCase(), code);
      }
    }
  }
  namesToCodes = index;
  return index;
}

function levelFrom(raw: string): LanguageEntry["level"] | undefined {
  const text = raw.trim();
  if (NATIVE_WORDS.has(text.toLowerCase())) return "native";
  return CEFR_LEVELS.find((level) => level === text.toUpperCase());
}

/**
 * Reads one language tag: the design's "Spanish (native)" (a name in any supported locale, with its level in
 * brackets) or the schema's own "es:native". Anything else is `undefined`, so the caller can say it was not
 * understood rather than store a code it made up.
 */
export function parseLanguageTag(tag: string): LanguageEntry | undefined {
  const parts = splitTag(tag.trim());
  const level = parts && levelFrom(parts.rawLevel);
  return parts?.code !== undefined && level !== undefined ? { code: parts.code, level } : undefined;
}

/** The code and the level's words from either spelling; `code` is `undefined` for a name no locale knows. */
function splitTag(text: string): { code: string | undefined; rawLevel: string } | undefined {
  if (/^[a-z]{2}:/i.test(text)) return { code: text.slice(0, 2).toLowerCase(), rawLevel: text.slice(3) };
  const open = text.lastIndexOf("(");
  if (open < 1 || !text.endsWith(")")) return undefined;
  return {
    code: languageNameIndex().get(text.slice(0, open).trim().toLowerCase()),
    rawLevel: text.slice(open + 1, -1),
  };
}

/** "Spanish (native)": the language's name in the page's locale, then its level, as `Onboarding.dc.html` draws it. */
export function formatLanguageTag(locale: Locale, entry: LanguageEntry): string {
  const names = new Intl.DisplayNames([localeToBcp47(locale)], { type: "language", fallback: "code" });
  const name = names.of(entry.code) ?? entry.code;
  const level = entry.level === "native" ? t(locale, "onboarding", "languageTag.native") : entry.level;
  return `${name.charAt(0).toLocaleUpperCase(localeToBcp47(locale))}${name.slice(1)} (${level})`;
}

/** Lower case without accents, so "Inglés" and "ingles" match. */
function fold(text: string): string {
  return text
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .toLowerCase();
}

// Every language's names in every supported locale, folded: what typed text is matched against.
let foldedNames: ReadonlyMap<string, readonly string[]> | undefined;

function namesByCode(): ReadonlyMap<string, readonly string[]> {
  if (foldedNames) return foldedNames;
  const byCode = new Map<string, string[]>();
  for (const [name, code] of languageNameIndex()) byCode.set(code, [...(byCode.get(code) ?? []), fold(name)]);
  foldedNames = byCode;
  return byCode;
}

/** The order levels are offered in: native first, then CEFR from the top. */
const LEVEL_ORDER: readonly LanguageEntry["level"][] = ["native", "C2", "C1", "B2", "B1", "A2", "A1"];
/** Offered first, in this order, among the languages that match. */
const COMMON = ["es", "en", "pt"];
const SUGGESTION_CAP = 8;

/** The levels a typed word can stand for: a CEFR level or a word for "native", or the start of one. */
function levelsStartingWith(word: string): LanguageEntry["level"][] {
  return LEVEL_ORDER.filter((level) =>
    level === "native" ? [...NATIVE_WORDS].some((w) => w.startsWith(word)) : fold(level).startsWith(word),
  );
}

function languagesStartingWith(name: string): string[] {
  if (name === "") return [];
  return [...namesByCode()].filter(([, names]) => names.some((n) => n.startsWith(name))).map(([code]) => code);
}

/** Readings of the typed text: all of it a name (any level), or a name then a level after any separator. */
function readings(text: string): { codes: string[]; levels: LanguageEntry["level"][] }[] {
  const words = fold(text)
    .split(/[\s\-\u2013\u2014:,/()]+/)
    .filter(Boolean);
  const out = [{ codes: languagesStartingWith(words.join(" ")), levels: [...LEVEL_ORDER] }];
  if (words.length > 1) {
    out.push({
      codes: languagesStartingWith(words.slice(0, -1).join(" ")),
      levels: levelsStartingWith(words.at(-1) ?? ""),
    });
  }
  return out;
}

/**
 * The language and level pairs that match what was typed, for the Languages autocomplete. Case and accents are
 * ignored, a name in any supported locale matches, and a level may follow after a space, "-", "–", ":", "," or "/".
 * Spanish, English and Portuguese come first, then the rest by their name in the page's locale. A word that is not a
 * level (fluent, advanced) matches nothing: no level is guessed.
 */
export function suggestLanguages(locale: Locale, text: string, cap = SUGGESTION_CAP): LanguageEntry[] {
  const names = new Intl.DisplayNames([localeToBcp47(locale)], { type: "language", fallback: "code" });
  const rank = (code: string): string =>
    COMMON.includes(code) ? String(COMMON.indexOf(code)) : `9${fold(names.of(code) ?? code)}`;
  const found: LanguageEntry[] = [];
  for (const { codes, levels } of readings(text)) {
    for (const code of codes) for (const level of levels) found.push({ code, level });
  }
  const unique = found.filter((e, i) => found.findIndex((o) => o.code === e.code && o.level === e.level) === i);
  unique.sort(
    (a, b) => rank(a.code).localeCompare(rank(b.code)) || LEVEL_ORDER.indexOf(a.level) - LEVEL_ORDER.indexOf(b.level),
  );
  return unique.slice(0, cap);
}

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

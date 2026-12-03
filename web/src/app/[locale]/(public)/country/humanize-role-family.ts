import { tOptional } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * `by_role_family` keys come from the taxonomy and are "data, not a
 * fixed set" (web/schemas/countries.v1.json's own description) — so,
 * unlike the three closed `by_work_mode` keys, they cannot be
 * hardcoded into a translation map without breaking the moment the
 * taxonomy grows a key. Humanizing the key itself (kebab-case to Title
 * Case) is the fallback for a key that has no translation yet — used
 * directly in English, and by `roleFamilyLabel` below for es/pt.
 */
export function humanizeRoleFamily(key: string): string {
  return key
    .split("-")
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join(" ");
}

/**
 * The es/pt label for a role-family key (review cycle 1, carried item
 * 10): `countries.json`'s `roleFamily.labels` translates the handful of
 * keys the current taxonomy actually uses; a future key with no entry
 * there falls back to the untranslated, humanized key rather than
 * failing the build — the taxonomy stays open-ended, only today's keys
 * are translated.
 */
export function roleFamilyLabel(locale: Locale, key: string): string {
  return tOptional(locale, "countries", `roleFamily.labels.${key}`) ?? humanizeRoleFamily(key);
}

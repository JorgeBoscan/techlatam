import { COUNTRY_LOCALE } from "@/i18n/country-locale";
import { type Locale, localeToBcp47 } from "@/i18n/locales";
import type { components } from "@/types/api";

/** A country `profile.v1` accepts (its `location.country` enum, which `COUNTRY_LOCALE` is pinned to by a test). */
export type ServedCountry = NonNullable<NonNullable<components["schemas"]["profile.v1"]["location"]>["country"]>;

/**
 * The values the onboarding selects offer.
 *
 * These are taxonomy values, and taxonomy belongs in data rather than in
 * code (AGENTS.md, ARCHITECTURE §19). There is no data file the website
 * can read in this mission — `/data-sample` is not reachable from a
 * static export and no contract endpoint publishes the taxonomy — so the
 * offered sets live here, in one module, instead of being spread across
 * the two forms. Named in this work package's handover note as a real
 * gap, not a preference.
 *
 * The values match WP06's job fixtures (`api-mock/fixtures/jobs.ts`
 * `SENIORITIES`/`WORK_MODES`) so a preference actually filters the list
 * the stand-in returns; the server normalizes them on save either way
 * (`schemas/profile.v1.json`). The seniority levels are the taxonomy's seven, in its order (v0-37), and the
 * profile prompt (`internal/mcpserver/profile_prompt_body.*.txt`) lists the same seven.
 */
export const SENIORITY_OPTIONS = ["intern", "junior", "mid", "senior", "staff", "principal", "lead"] as const;

export const WORK_MODE_OPTIONS = ["remote", "hybrid", "onsite"] as const;

export type WorkModeOption = (typeof WORK_MODE_OPTIONS)[number];

/** The `onboarding.workMode*` key for a work mode value. */
export const WORK_MODE_LABEL_KEYS = {
  remote: "preferences.workModeRemote",
  hybrid: "preferences.workModeHybrid",
  onsite: "preferences.workModeOnSite",
} as const;

/**
 * Currencies, from `OnboardingPrefs.dc.html`. v0 has no exchange rates
 * (PRD §12.1), so this list only labels what the user picks — nothing
 * converts between them.
 */
export const CURRENCY_OPTIONS = ["USD", "CLP", "BRL", "MXN", "COP", "ARS", "PEN", "UYU"] as const;

/** The salary period and basis the design offers (`profile.v1`'s `min_salary.period` and `.basis`). */
export const PERIOD_OPTIONS = ["month", "year", "hour"] as const;
export const BASIS_OPTIONS = ["gross", "net"] as const;

/**
 * The countries the Select offers: the keys of the locale map, which is
 * already the project's "countries we serve" list (`country-locale.ts`),
 * so adding a country stays a one-file data change.
 */
export const COUNTRY_OPTIONS: readonly string[] = Object.keys(COUNTRY_LOCALE).sort((a, b) => a.localeCompare(b));

/** Whether a code is one the selects offer, and so one the server accepts. */
export function isServedCountry(code: string): code is ServedCountry {
  return COUNTRY_OPTIONS.includes(code);
}

/**
 * Country names in the user's language, from the platform's own CLDR
 * data (`Intl.DisplayNames`) rather than 60 hand-written strings in the
 * three locale files — the names are identical for every product that
 * asks, so translating them ourselves would only add drift. Falls back
 * to the code itself on a runtime without the region data.
 */
export function countryOptions(locale: Locale): { code: string; label: string }[] {
  const names = new Intl.DisplayNames([localeToBcp47(locale)], { type: "region" });
  return COUNTRY_OPTIONS.map((code) => ({ code, label: names.of(code) ?? code })).sort((a, b) =>
    a.label.localeCompare(b.label, localeToBcp47(locale)),
  );
}

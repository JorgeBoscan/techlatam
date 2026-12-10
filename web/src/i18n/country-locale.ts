import type { Locale } from "./locales";

// Config, not code (AGENTS.md: no hardcoded lists/rules/thresholds
// belong in code). ISO 3166-1 alpha-2 country code -> locale. A country
// not listed here falls through to the next negotiation step rather
// than throwing — adding a country is a data-only change.
export const COUNTRY_LOCALE: Readonly<Record<string, Locale>> = {
  // Spanish-speaking Latin America.
  AR: "es",
  BO: "es",
  CL: "es",
  CO: "es",
  CR: "es",
  CU: "es",
  DO: "es",
  EC: "es",
  SV: "es",
  GT: "es",
  HN: "es",
  MX: "es",
  NI: "es",
  PA: "es",
  PY: "es",
  PE: "es",
  PR: "es",
  UY: "es",
  VE: "es",
  // Brazil.
  BR: "pt",
};

// Portuguese needs an article before a country's name (v0-33, FR-012): "no Brasil", "na Colômbia", "em Cuba".
// Keyed like COUNTRY_LOCALE; a test keeps the two in step. The name itself comes from the served `names.pt`.
export const PT_COUNTRY_PREPOSITION: Readonly<Record<string, "no" | "na" | "em">> = {
  AR: "na",
  BO: "na",
  BR: "no",
  CL: "no",
  CO: "na",
  CR: "na",
  CU: "em",
  DO: "na",
  EC: "no",
  SV: "em",
  GT: "na",
  HN: "em",
  MX: "no",
  NI: "na",
  PA: "no",
  PY: "no",
  PE: "no",
  PR: "em",
  UY: "no",
  VE: "na",
};

/** The country as a sentence needs it ("in Brazil"): pt gets its article, en and es need none. */
export function countryIn(locale: Locale, iso2: string, name: string): string {
  // ponytail: a country missing from the map reads "em <name>", which is always grammatical; the test prevents it.
  // eslint-disable-next-line security/detect-object-injection -- iso2 comes from the published country data, never a request.
  return locale === "pt" ? `${PT_COUNTRY_PREPOSITION[iso2] ?? "em"} ${name}` : name;
}

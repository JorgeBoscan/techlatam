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

// The hand-written introduction of a country by job type page: the country's override
// (`content/country-roles/{ISO2}.{key}.{lang}.md`) when it has one, else the job type's own
// (`content/roles/{key}.{lang}.md`). `{country}` becomes the country's name and `{in_country}` the name with its
// preposition ("in Mexico", "en México", "no Brasil"); any other placeholder fails the build (validate-intro.ts).
import { readFileSync } from "node:fs";

import { countryIn } from "@/i18n/country-locale";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { CountryStats } from "@/lib/country-stats";
import { roleIntroFiles } from "@/lib/country-stats/validate-intro";

import { introParagraphs } from "../country/intro";

export function roleIntroParagraphs(locale: Locale, country: CountryStats, key: string): readonly string[] {
  const files = roleIntroFiles(country.iso2, key);
  if (files === undefined) {
    return [];
  }
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  const name = country.names[locale];
  const inCountry = t(locale, "countries", "role.inCountry", { country: countryIn(locale, country.iso2, name) });
  // eslint-disable-next-line security/detect-object-injection, security/detect-non-literal-fs-filename -- locale is a closed union; the path comes from validate-intro's own file list, never request input.
  const markdown = readFileSync(files[locale], "utf8");
  return introParagraphs(markdown).map((p) => p.replaceAll("{in_country}", inCountry).replaceAll("{country}", name));
}

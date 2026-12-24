import { type Locale } from "@/i18n/locales";
import { type CountryStats } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import { countryView, type Intro } from "@/lib/country-stats/page-data";
import { hasIntro } from "@/lib/country-stats/validate-intro";

import { countryIntroParagraphs } from "./intro";
import { LiveCountryPage } from "./live-page";

/**
 * The full country page (F19/T045, Country.dc.html), server-rendered from the build's countries file: every aggregate
 * is in the HTML, readable with JavaScript disabled. The same component, `CountryPageBody`, runs in the browser too and
 * may draw again from a newer answer of `/v1/public/countries` (live-page.tsx). Only published countries are required
 * to carry an intro file (route-helpers.tsx's build-time check); one without it stays reachable by direct URL (F19)
 * but has no text to read. The intro has no numbers and no thresholds in it, so it travels as text with whether the
 * build showed it (`min_jobs`), and page-data.ts decides whether a live answer may change that.
 */
export function CountryPageContent({
  locale,
  country,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
}): React.ReactElement {
  const file = countriesFile();
  const intro: Intro = {
    text: hasIntro(country.iso2) ? countryIntroParagraphs(country.iso2, locale) : [],
    built: country.eligible_jobs >= file.config.min_jobs,
  };
  const build = countryView(file, { iso2: country.iso2, locale, intro });
  if (build === undefined) {
    throw new Error(`country ${country.iso2} is not in the countries file`);
  }
  return <LiveCountryPage locale={locale} iso2={country.iso2} generated={file.generated} intro={intro} build={build} />;
}

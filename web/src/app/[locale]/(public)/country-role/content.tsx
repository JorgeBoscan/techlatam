import { type Locale } from "@/i18n/locales";
import { type CountryStats } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import { type Intro, roleView } from "@/lib/country-stats/page-data";
import type { RoleFamily } from "@/lib/country-stats/types";

import { roleIntroParagraphs } from "./intro";
import { LiveRolePage } from "./live-page";

/**
 * One country by job type page (F19, CountryRole.dc.html), server-rendered from the build's countries file: static
 * HTML, readable with JavaScript off. The same component, `CountryRolePageBody`, runs in the browser too and may draw
 * again from a newer answer of `/v1/public/countries` (live-page.tsx). The page's introduction (`roleIntroParagraphs`,
 * empty when the build has none) has only the country's name in it, no numbers and no thresholds, so it travels as text
 * with whether the build showed it (`min_jobs`), and page-data.ts decides whether a live answer may change that.
 */
export function CountryRolePageContent({
  locale,
  country,
  family,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
  readonly family: RoleFamily;
}): React.ReactElement {
  const file = countriesFile();
  const jobs = country.roles[family.key]?.eligible_jobs ?? 0;
  const intro: Intro = {
    text: roleIntroParagraphs(locale, country, family.key),
    built: jobs >= file.config.min_jobs,
  };
  const build = roleView(file, family.key, { iso2: country.iso2, locale, intro });
  if (build === undefined) {
    throw new Error(`${country.iso2} x ${family.key} is not in the countries file`);
  }
  return (
    <LiveRolePage
      locale={locale}
      iso2={country.iso2}
      role={family.key}
      generated={file.generated}
      intro={intro}
      build={build}
    />
  );
}

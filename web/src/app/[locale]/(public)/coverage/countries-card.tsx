import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, type CountryStats, isPublished } from "@/lib/country-stats";

import { CoverageCard, CoverageRow, ROW_CLASS } from "./coverage-card";

/** Highest count first; equal counts by name in the page's language. */
function byCount(locale: Locale): (a: CountryStats, b: CountryStats) => number {
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  return (a, b) => b.eligible_jobs - a.eligible_jobs || a.names[locale].localeCompare(b.names[locale], locale);
}

/**
 * Countries with at least one eligible job, from `countries.json` (the same number as the country page, FR-003). A
 * published country links to its page in the same language; any other shows its count and no link.
 */
export function CountriesCard({
  locale,
  countries,
}: {
  readonly locale: Locale;
  readonly countries: readonly CountryStats[];
}): React.ReactElement {
  return (
    <CoverageCard heading={t(locale, "coverage", "countries.heading")}>
      <ul className="m-0 list-none p-0">
        {[...countries].sort(byCount(locale)).map((country) => {
          // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
          const name = country.names[locale];
          const count = t(locale, "coverage", "countries.jobsCount", {
            count: formatNumber(locale, country.eligible_jobs),
          });
          if (!isPublished(country)) {
            return <CoverageRow key={country.iso2} name={name} count={count} />;
          }
          return (
            <li key={country.iso2} className="border-b border-border text-[14px]">
              <a
                // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
                href={`${localePath(locale)}/${COUNTRY_PATH_SEGMENT[locale]}/${country.slugs[locale]}`}
                className={`${ROW_CLASS} text-text no-underline`}
              >
                <span className="text-accent-text underline">{name}</span>
                <span className="text-muted">{count}</span>
              </a>
            </li>
          );
        })}
      </ul>
    </CoverageCard>
  );
}

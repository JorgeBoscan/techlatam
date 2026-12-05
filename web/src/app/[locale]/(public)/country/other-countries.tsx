import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, type CountryStats, publishedCountries } from "@/lib/country-stats";

import { CARD_HEADING_CLASS } from "../content-page";
import { sortCountriesForIndex } from "../countries/sort-countries";

// Country.dc.html shows seven chips.
const CHIP_COUNT = 7;

/** "Other countries": pill links to the biggest other published countries (aggregates only: a name and a link). */
export function OtherCountries({
  locale,
  country,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
}): React.ReactElement {
  const others = sortCountriesForIndex(
    locale,
    publishedCountries().filter((other) => other.iso2 !== country.iso2),
  ).slice(0, CHIP_COUNT);
  return (
    <nav aria-label={t(locale, "countries", "page.others")} className="flex flex-col gap-2.5">
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "countries", "page.others")}</h2>
      <div className="flex flex-wrap gap-2">
        {others.map((other) => (
          <a
            key={other.iso2}
            // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
            href={`${localePath(locale)}/${COUNTRY_PATH_SEGMENT[locale]}/${other.slugs[locale]}`}
            // Drawn 36 px tall (the pill is the inner span); the link's own box is 44 px with -4 px vertical margins, so
            // the wrapped rows keep the design's 8 px gap and the tap area is 44 px (maintainer standing rule).
            className="-my-1 flex min-h-11 items-center text-[14px] text-text"
          >
            <span className="box-border inline-flex min-h-9 items-center rounded-full border border-border px-3.5 py-2">
              {/* eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input. */}
              {other.names[locale]}
            </span>
          </a>
        ))}
      </div>
    </nav>
  );
}

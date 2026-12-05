import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, type CountryStats } from "@/lib/country-stats";

import { H2_CLASS } from "./section-heading";

/** How many country cards the landing shows (Main.dc.html: `hint-placeholder-count="8"`). */
export const LANDING_COUNTRY_COUNT = 8;

/**
 * "Tech jobs by country" (Main.dc.html `#countries`). Every card is a published country with its
 * aggregate eligible-jobs figure, from the same build-time source as the countries index (F19: figures
 * only, never a job). The caller passes the already sorted list.
 */
export function LandingCountriesTeaser({
  locale,
  countries,
}: {
  readonly locale: Locale;
  readonly countries: readonly CountryStats[];
}): React.ReactElement {
  return (
    <section id="countries" className="scroll-mt-[84px] border-t border-border bg-panel">
      <div className="mx-auto box-content flex max-w-[1200px] flex-col gap-7 px-6 py-14 min-[821px]:py-[88px]">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <h2 className={H2_CLASS}>{t(locale, "landing", "countries.heading")}</h2>
          {/* The link's box is 44 px tall (NFR-003) and its negative vertical margins give the extra back, so
              the row keeps the design's height and the text stays on the bottom edge (Landing.md, A3). */}
          <a
            href={`${localePath(locale)}/countries`}
            className="-my-3.5 inline-flex min-h-11 items-center text-[15px] leading-[normal] font-semibold text-accent-text"
          >
            {t(locale, "landing", "countries.allLink")}
          </a>
        </div>
        <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
          {countries.slice(0, LANDING_COUNTRY_COUNT).map((country) => (
            <a
              key={country.iso2}
              // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
              href={`${localePath(locale)}/${COUNTRY_PATH_SEGMENT[locale]}/${country.slugs[locale]}`}
              className="box-border flex min-h-[60px] items-center justify-between rounded-[12px] border border-border bg-surface p-[18px] text-text"
            >
              {/* eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input. */}
              <span className="text-base leading-[normal] font-semibold">{country.names[locale]}</span>
              <span className="text-[13px] leading-[normal] text-muted">
                {t(locale, "landing", "countries.jobs", { count: formatNumber(locale, country.eligible_jobs) })}
              </span>
            </a>
          ))}
        </div>
      </div>
    </section>
  );
}

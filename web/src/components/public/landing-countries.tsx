import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, localePath } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, type CountryStats } from "@/lib/country-stats";

import { latamDots } from "./latam-map";
import { reveal, staggerDelay } from "./reveal";
import { H2_CLASS } from "./section-heading";

/** How many country cards the landing shows (Main.dc.html: `hint-placeholder-count="8"`). */
export const LANDING_COUNTRY_COUNT = 8;

const MAP = latamDots();
// Each dot is a zero-length line with round caps: one short path instead of ~900 circles.
const MAP_PATH = MAP.dots.map(([x, y]) => `M${String(x)} ${String(y)}h0`).join("");
// MainBg.dc.html frames the dots in a 380 × 440 box with about 27 units of air at the top and left.
const MAP_VIEWBOX = "-23 -23 380 440";

/**
 * "Tech jobs by country" (MainBg.dc.html `#countries`). Every card is a published country with its
 * aggregate eligible-jobs figure, from the same build-time source as the countries index (F19: figures
 * only, never a job). The caller passes the list sorted by open jobs and `total`, every configured
 * country: the last card links to the index with how many the grid leaves out.
 */
export function LandingCountriesTeaser({
  locale,
  countries,
  total,
}: {
  readonly locale: Locale;
  readonly countries: readonly CountryStats[];
  readonly total: number;
}): React.ReactElement {
  const shown = countries.slice(0, LANDING_COUNTRY_COUNT);
  const more = Math.max(0, total - shown.length);
  const count = formatNumber(locale, more);
  return (
    <section id="countries" className="relative scroll-mt-[84px] overflow-hidden bg-bg">
      <svg
        aria-hidden="true"
        viewBox={MAP_VIEWBOX}
        className="pointer-events-none absolute top-[6%] right-[2%] h-[88%] w-auto max-[640px]:hidden"
      >
        <path d={MAP_PATH} fill="none" className="stroke-map-dot" strokeWidth="5.2" strokeLinecap="round" />
      </svg>
      <div className="relative z-[1] mx-auto box-content flex max-w-[1200px] flex-col gap-7 px-6 py-14 min-[821px]:py-[88px]">
        <div {...reveal("right", 0)} className="flex max-w-[640px] flex-col gap-3">
          <h2 className={H2_CLASS}>{t(locale, "landing", "countries.heading")}</h2>
          <p className="text-lg leading-[1.55] text-muted">{t(locale, "landing", "countries.subtitle")}</p>
        </div>
        <div className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(220px,1fr))]">
          {shown.map((country, i) => (
            <a
              key={country.iso2}
              {...reveal("up", staggerDelay(i, 120, 100, 520))}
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
          <a
            {...reveal("up", staggerDelay(shown.length, 120, 100, 520))}
            href={`${localePath(locale)}/countries`}
            aria-label={
              more > 0
                ? t(locale, "landing", "countries.moreAria", { count })
                : t(locale, "landing", "countries.allCountries")
            }
            className="box-border flex min-h-[60px] items-center justify-between rounded-[12px] border border-dashed border-border p-[18px] text-base leading-[normal] font-semibold text-accent-text"
          >
            <span>
              {more > 0
                ? t(locale, "landing", "countries.more", { count })
                : t(locale, "landing", "countries.allCountries")}
            </span>
            <span aria-hidden="true">→</span>
          </a>
        </div>
      </div>
    </section>
  );
}

import { countryIn } from "@/i18n/country-locale";
import { t } from "@/i18n/dictionaries";
import { formatNumber, formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { type CountryStats, hasSalaryRanges } from "@/lib/country-stats";

import { StatCard } from "./stat-card";

/** The four top-of-page stat cards: eligible jobs, salary (or its below-threshold complete-looking fallback), English requirement, employee/contractor split. */
export function StatCardsRow({
  locale,
  country,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
}): React.ReactElement {
  const showSalary = hasSalaryRanges(country);
  const ranges = country.salary_ranges;

  return (
    <div className="flex flex-wrap gap-4">
      <StatCard
        value={formatNumber(locale, country.eligible_jobs)}
        label={t(locale, "countries", "stats.eligibleJobs.label", {
          // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
          country: countryIn(locale, country.iso2, country.names[locale]),
        })}
        note={t(locale, "countries", "stats.eligibleJobs.note")}
      />
      {showSalary && ranges !== undefined ? (
        <StatCard
          value={formatPercent(locale, country.salaried_jobs / country.eligible_jobs)}
          label={t(locale, "countries", "stats.publishSalary.label")}
          note={t(locale, "countries", "stats.publishSalary.note", {
            currency: ranges.currency,
            min: formatNumber(locale, ranges.p25),
            max: formatNumber(locale, ranges.p75),
          })}
        />
      ) : (
        <StatCard
          label={t(locale, "countries", "stats.noSalaryData.label")}
          note={t(locale, "countries", "stats.noSalaryData.note")}
        />
      )}
      <StatCard
        value={formatPercent(locale, country.english_required_share)}
        label={t(locale, "countries", "stats.requireEnglish.label")}
        note={t(locale, "countries", "stats.requireEnglish.note")}
      />
      {hasEmploymentSplit(country) ? (
        <StatCard
          value={`${formatPercent(locale, employeeShare(country))} / ${formatPercent(locale, 1 - employeeShare(country))}`}
          label={t(locale, "countries", "stats.employment.label")}
          note={t(locale, "countries", "stats.employment.note")}
        />
      ) : (
        <StatCard
          label={t(locale, "countries", "stats.noEmploymentData.label")}
          note={t(locale, "countries", "stats.noEmploymentData.note")}
        />
      )}
    </div>
  );
}

// Review cycle 1, carried item 12: with employee + contractor both 0 (Cuba,
// below the publication threshold but still reachable by direct URL per
// F19), `1 - 0` used to render a wrong-but-complete-looking "0% / 100%".
// A zero total has no split to report, so it gets the same "not enough
// data" fallback shape as the below-threshold salary card.
export function hasEmploymentSplit(country: Pick<CountryStats, "employment_split">): boolean {
  return country.employment_split.employee + country.employment_split.contractor > 0;
}

export function employeeShare(country: Pick<CountryStats, "employment_split">): number {
  const total = country.employment_split.employee + country.employment_split.contractor;
  return total === 0 ? 0 : country.employment_split.employee / total;
}

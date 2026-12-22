import { t } from "@/i18n/dictionaries";
import { formatNumber, formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { RoleStats } from "@/lib/country-stats/types";

import { StatCard } from "../country/stat-card";
import { employeeShare, hasEmploymentSplit } from "../country/stat-cards-row";

/**
 * The four tiles of a country by job type page (CountryRole.dc.html): open jobs of the type eligible from the country
 * (with the type's description), the share that publish a salary (with the typical US$ range, or "too few to show"),
 * the share that require English, and the employee / contractor split. Every number is the file's, none computed
 * from a job.
 */
export function RoleStatCards({
  locale,
  role,
  typeName,
  description,
  countryName,
}: {
  readonly locale: Locale;
  readonly role: RoleStats;
  readonly typeName: string;
  /** The job type's short description; a type the locale files do not describe yet falls back to the country page's note. */
  readonly description: string | undefined;
  readonly countryName: string;
}): React.ReactElement {
  const range = role.usd_salary_range;
  const showRange = range !== undefined && Object.keys(role.usd_salary_bands ?? {}).length > 0;
  return (
    <div className="flex flex-wrap gap-4">
      <StatCard
        value={formatNumber(locale, role.eligible_jobs)}
        label={t(locale, "countries", "role.stats.eligibleJobs.label", { type: typeName, country: countryName })}
        note={
          description === undefined
            ? t(locale, "countries", "stats.eligibleJobs.note")
            : t(locale, "countries", "role.stats.eligibleJobs.note", { description })
        }
      />
      <StatCard
        value={formatPercent(locale, role.eligible_jobs === 0 ? 0 : role.salaried_jobs / role.eligible_jobs)}
        label={t(locale, "countries", "stats.publishSalary.label")}
        note={
          showRange
            ? t(locale, "countries", "role.stats.publishSalaryNote", {
                min: formatNumber(locale, range.p25),
                max: formatNumber(locale, range.p75),
              })
            : t(locale, "countries", "role.stats.noSalaryNote")
        }
      />
      <StatCard
        value={formatPercent(locale, role.english_required_share)}
        label={t(locale, "countries", "stats.requireEnglish.label")}
        note={t(locale, "countries", "stats.requireEnglish.note")}
      />
      {hasEmploymentSplit(role) ? (
        <StatCard
          value={`${formatPercent(locale, employeeShare(role))} / ${formatPercent(locale, 1 - employeeShare(role))}`}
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

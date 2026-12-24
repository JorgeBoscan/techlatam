import { t } from "@/i18n/dictionaries";
import { formatNumber, formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { RoleView } from "@/lib/country-stats/page-data";

import { StatCard } from "../country/stat-card";
import { EmploymentCard } from "../country/stat-cards-row";

/**
 * The four tiles of a country by job type page (CountryRole.dc.html): open jobs of the type eligible from the country
 * (with the type's description), the share that publish a salary (with the typical US$ range, or "too few to show"),
 * the share that require English, and the employee / contractor split. Every number is the file's, none computed
 * from a job.
 */
export function RoleStatCards({
  locale,
  view,
  typeName,
  description,
  countryName,
}: {
  readonly locale: Locale;
  readonly view: RoleView;
  readonly typeName: string;
  /** The job type's short description; a type the locale files do not describe yet falls back to the country page's note. */
  readonly description: string | undefined;
  readonly countryName: string;
}): React.ReactElement {
  const { range, jobs } = view;
  return (
    <div className="flex flex-wrap gap-4">
      <StatCard
        value={formatNumber(locale, jobs)}
        label={t(locale, "countries", "role.stats.eligibleJobs.label", { type: typeName, country: countryName })}
        note={
          description === undefined
            ? t(locale, "countries", "stats.eligibleJobs.note")
            : t(locale, "countries", "role.stats.eligibleJobs.note", { description })
        }
      />
      <StatCard
        value={formatPercent(locale, jobs === 0 ? 0 : view.salariedJobs / jobs)}
        label={t(locale, "countries", "stats.publishSalary.label")}
        note={
          range === null
            ? t(locale, "countries", "role.stats.noSalaryNote")
            : t(locale, "countries", "role.stats.publishSalaryNote", {
                min: formatNumber(locale, range.p25),
                max: formatNumber(locale, range.p75),
              })
        }
      />
      <StatCard
        value={formatPercent(locale, view.english)}
        label={t(locale, "countries", "stats.requireEnglish.label")}
        note={t(locale, "countries", "stats.requireEnglish.note")}
      />
      <EmploymentCard locale={locale} split={view.split} />
    </div>
  );
}

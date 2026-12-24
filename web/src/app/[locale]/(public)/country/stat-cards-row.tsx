import { countryIn } from "@/i18n/country-locale";
import { t } from "@/i18n/dictionaries";
import { formatNumber, formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { CountryView } from "@/lib/country-stats/page-data";
import type { RoleStats } from "@/lib/country-stats/types";

import { StatCard } from "./stat-card";

/** The four top-of-page stat cards: eligible jobs, salary (or its below-threshold complete-looking fallback), English requirement, employee/contractor split. */
export function StatCardsRow({
  locale,
  view,
}: {
  readonly locale: Locale;
  readonly view: CountryView;
}): React.ReactElement {
  const { jobs, salary } = view;

  return (
    <div className="flex flex-wrap gap-4">
      <StatCard
        value={formatNumber(locale, jobs)}
        label={t(locale, "countries", "stats.eligibleJobs.label", { country: countryIn(locale, view.iso2, view.name) })}
        note={t(locale, "countries", "stats.eligibleJobs.note")}
      />
      {salary === null ? (
        <StatCard
          label={t(locale, "countries", "stats.noSalaryData.label")}
          note={t(locale, "countries", "stats.noSalaryData.note")}
        />
      ) : (
        <StatCard
          value={formatPercent(locale, jobs === 0 ? 0 : view.salariedJobs / jobs)}
          label={t(locale, "countries", "stats.publishSalary.label")}
          note={t(locale, "countries", "stats.publishSalary.note", {
            currency: salary.currency,
            min: formatNumber(locale, salary.p25),
            max: formatNumber(locale, salary.p75),
          })}
        />
      )}
      <StatCard
        value={formatPercent(locale, view.english)}
        label={t(locale, "countries", "stats.requireEnglish.label")}
        note={t(locale, "countries", "stats.requireEnglish.note")}
      />
      <EmploymentCard locale={locale} split={view.split} />
    </div>
  );
}

/** "38% / 62%": the employee share, then the contractor share (the rest). Call it only when `hasEmploymentSplit`. */
function employmentSplitText(locale: Locale, split: RoleStats["employment_split"]): string {
  const employee = split.employee / (split.employee + split.contractor);
  return `${formatPercent(locale, employee)} / ${formatPercent(locale, 1 - employee)}`;
}

// Review cycle 1, carried item 12: with employee + contractor both 0 (Cuba,
// below the publication threshold but still reachable by direct URL per
// F19), `1 - 0` used to render a wrong-but-complete-looking "0% / 100%".
// A zero total has no split to report, so it gets the same "not enough
// data" fallback shape as the below-threshold salary card.
/** The employee / contractor card, or its "not enough jobs" fallback when there is no split to report. */
export function EmploymentCard({
  locale,
  split,
}: {
  readonly locale: Locale;
  readonly split: RoleStats["employment_split"];
}): React.ReactElement {
  return split.employee + split.contractor > 0 ? (
    <StatCard
      value={employmentSplitText(locale, split)}
      label={t(locale, "countries", "stats.employment.label")}
      note={t(locale, "countries", "stats.employment.note")}
    />
  ) : (
    <StatCard
      label={t(locale, "countries", "stats.noEmploymentData.label")}
      note={t(locale, "countries", "stats.noEmploymentData.note")}
    />
  );
}

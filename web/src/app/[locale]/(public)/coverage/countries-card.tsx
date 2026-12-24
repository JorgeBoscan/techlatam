import { t, tPlural } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { CoverageCountryRow } from "@/lib/country-stats/live-views";

import { CoverageCard, CoverageRow, ROW_CLASS } from "./coverage-card";

/**
 * Countries with at least one eligible job (the same number as the country page, FR-003). A published country this build
 * has a page for links to it in the same language; any other shows its count and no link.
 */
export function CountriesCard({
  locale,
  rows,
}: {
  readonly locale: Locale;
  readonly rows: readonly CoverageCountryRow[];
}): React.ReactElement {
  return (
    <CoverageCard heading={t(locale, "coverage", "countries.heading")}>
      <ul className="m-0 list-none p-0">
        {rows.map((row) => {
          const count = tPlural(locale, "coverage", "countries.jobsCount", row.jobs);
          if (row.path === null) {
            return <CoverageRow key={row.iso2} name={row.name} count={count} />;
          }
          return (
            <li key={row.iso2} className="border-b border-border text-[14px]">
              <a href={row.path} className={`${ROW_CLASS} text-text no-underline`}>
                <span className="text-accent-text underline">{row.name}</span>
                <span className="text-muted">{count}</span>
              </a>
            </li>
          );
        })}
      </ul>
    </CoverageCard>
  );
}

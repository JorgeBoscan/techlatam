import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { CoverageCompany } from "@/lib/country-stats/coverage";

import { CoverageCard, CoverageRow } from "./coverage-card";

/** Rows shown on a phone before "Show all". */
const PHONE_ROWS = 10;

function Rows({
  locale,
  companies,
}: {
  readonly locale: Locale;
  readonly companies: readonly CoverageCompany[];
}): React.ReactElement {
  return (
    <ul className="m-0 list-none p-0">
      {companies.map((company) => (
        <CoverageRow
          key={company.name}
          name={company.name}
          count={t(locale, "coverage", "companies.jobsCount", { count: formatNumber(locale, company.open_jobs) })}
        />
      ))}
    </ul>
  );
}

/**
 * Every company with an open job, highest count first (the file is sorted). Company names are third-party text,
 * rendered as plain text. From 641 px the whole list sits in a scroll box of its own; on a phone the first rows show
 * and a native `<details>` holds the rest, so it works without JavaScript.
 */
export function CompaniesCard({
  locale,
  companies,
}: {
  readonly locale: Locale;
  readonly companies: readonly CoverageCompany[];
}): React.ReactElement {
  const rest = companies.slice(PHONE_ROWS);
  return (
    <CoverageCard heading={t(locale, "coverage", "companies.heading")}>
      <div
        role="region"
        tabIndex={0}
        aria-label={t(locale, "coverage", "companies.scrollLabel")}
        className="-mx-2 hidden max-h-[440px] overflow-y-auto rounded-[8px] px-2 min-[641px]:block"
      >
        <Rows locale={locale} companies={companies} />
      </div>
      <div className="min-[641px]:hidden">
        <Rows locale={locale} companies={companies.slice(0, PHONE_ROWS)} />
        {rest.length > 0 && (
          <details className="group mt-3">
            <summary className="box-border flex min-h-11 cursor-pointer list-none items-center justify-center rounded-[8px] border border-border bg-surface px-3.5 py-[9px] text-[14px] font-semibold text-text [&::-webkit-details-marker]:hidden">
              <span className="group-open:hidden">
                {t(locale, "coverage", "companies.showAll", { count: formatNumber(locale, companies.length) })}
              </span>
              <span className="hidden group-open:inline">{t(locale, "coverage", "companies.showFewer")}</span>
            </summary>
            <Rows locale={locale} companies={rest} />
          </details>
        )}
      </div>
    </CoverageCard>
  );
}

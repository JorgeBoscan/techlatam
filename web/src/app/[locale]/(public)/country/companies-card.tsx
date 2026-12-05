import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { TopCompany } from "@/lib/country-stats";

import { CARD_HEADING_CLASS } from "../content-page";

/**
 * Company name is third-party free text (data-model.md): rendered as
 * plain text, length-limited by the schema (max 200 chars) — never
 * `dangerouslySetInnerHTML` (web/AGENTS.md). This is also the one field
 * a careless producer could use to hide a job title, which is why
 * web/scripts/check-no-job-text.ts scans it specifically (T048).
 *
 * Layout from Country.dc.html: a card (`flex: 1 1 420px`) with an 18 px heading and a list of 14 px rows, each a name
 * and a muted count, 10 px padding and a `line` divider.
 */
export function CompaniesCard({
  locale,
  companies,
}: {
  readonly locale: Locale;
  readonly companies: readonly TopCompany[];
}): React.ReactElement {
  return (
    <div className="box-border flex flex-[1_1_420px] flex-col gap-1.5 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6">
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "countries", "topCompanies.heading")}</h2>
      {companies.length === 0 ? (
        <p className="m-0 text-[14px] text-muted">{t(locale, "countries", "topCompanies.empty")}</p>
      ) : (
        <ul className="m-0 list-none p-0">
          {companies.map((company) => (
            <li key={company.name} className="flex justify-between gap-3 border-b border-border py-2.5 text-[14px]">
              <span>{company.name}</span>
              <span className="text-muted">
                {t(locale, "countries", "topCompanies.jobsCount", { count: formatNumber(locale, company.count) })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

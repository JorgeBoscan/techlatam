import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { TopCompany } from "@/lib/country-stats";

/**
 * Company name is third-party free text (data-model.md): rendered as
 * plain text, length-limited by the schema (max 200 chars) — never
 * `dangerouslySetInnerHTML` (web/AGENTS.md). This is also the one field
 * a careless producer could use to hide a job title, which is why
 * web/scripts/check-no-job-text.ts scans it specifically (T048).
 */
export function CompaniesCard({
  locale,
  companies,
}: {
  readonly locale: Locale;
  readonly companies: readonly TopCompany[];
}): React.ReactElement {
  return (
    <div className="flex flex-col gap-3 rounded-[12px] border border-border bg-surface p-4.5">
      <h2 className="text-base font-semibold text-text">{t(locale, "countries", "topCompanies.heading")}</h2>
      {companies.length === 0 ? (
        <p className="text-sm text-muted">{t(locale, "countries", "topCompanies.empty")}</p>
      ) : (
        <ul className="flex flex-col gap-2">
          {companies.map((company) => (
            <li key={company.name} className="flex items-center justify-between gap-3 text-sm text-text">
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

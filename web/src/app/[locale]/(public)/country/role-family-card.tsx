import { ChevronDownIcon } from "@/components/shell/icons";
import { t, tPlural } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { CountryStats } from "@/lib/country-stats";
import { type CountryRole, rolesByCount } from "@/lib/country-stats/roles";

import { CARD_HEADING_CLASS } from "../content-page";
import { ChipLink } from "../country-role/chip-link";
import { ChevronRightIcon } from "../country-role/icons";
import { rolePath } from "../country-role/role-path";

// Country.dc.html: the first four job types are link rows, the rest sit in a `<details>` as chips.
const ROW_COUNT = 4;

function RoleRow({
  locale,
  country,
  role,
  share,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
  readonly role: CountryRole;
  readonly share: number;
}): React.ReactElement {
  return (
    <a
      href={rolePath(locale, country, role.family)}
      className="flex min-h-11 items-center gap-3 text-[14px] text-text no-underline"
    >
      <span className="flex-[0_0_160px] font-medium text-accent-text underline underline-offset-[3px]">
        {/* eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input. */}
        {role.family.labels[locale]}
      </span>
      <div aria-hidden="true" className="h-3.5 flex-auto rounded-[4px] bg-panel">
        <div className="h-3.5 rounded-[4px] bg-accent" style={{ width: `${String(share)}%` }} />
      </div>
      <span className="flex-[0_0_60px] text-right text-muted">{formatNumber(locale, role.stats.eligible_jobs)}</span>
      <ChevronRightIcon className="flex-none text-muted" />
    </a>
  );
}

/**
 * "By role family" (Country.dc.html): the four biggest job types as link rows (the whole row links to that country by
 * job type page), then the others behind a native `<details>` titled with their count, as link chips. No script: the
 * disclosure works with JavaScript off.
 */
export function RoleFamilyCard({
  locale,
  country,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
}): React.ReactElement {
  const roles = rolesByCount(country);
  const total = roles.reduce((sum, r) => sum + r.stats.eligible_jobs, 0);
  const rows = roles.slice(0, ROW_COUNT);
  const more = roles.slice(ROW_COUNT);
  return (
    <div className="box-border flex flex-[1_1_460px] flex-col gap-3 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6">
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "countries", "roleFamily.heading")}</h2>
      {total === 0 ? (
        <p className="m-0 text-[14px] text-muted">{t(locale, "countries", "roleFamily.empty")}</p>
      ) : (
        rows.map((role) => (
          <RoleRow
            key={role.family.key}
            locale={locale}
            country={country}
            role={role}
            share={Math.round((role.stats.eligible_jobs / total) * 1000) / 10}
          />
        ))
      )}
      {total > 0 && more.length > 0 && (
        <details className="border-t border-border pt-2">
          <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2 text-[14px] font-semibold text-accent-text [&::-webkit-details-marker]:hidden">
            {tPlural(locale, "countries", "roleFamily.more", more.length)}
            <ChevronDownIcon />
          </summary>
          <div className="flex flex-wrap gap-2 pt-2">
            {more.map((role) => (
              <ChipLink key={role.family.key} href={rolePath(locale, country, role.family)}>
                {/* eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input. */}
                {role.family.labels[locale]}
              </ChipLink>
            ))}
          </div>
        </details>
      )}
    </div>
  );
}

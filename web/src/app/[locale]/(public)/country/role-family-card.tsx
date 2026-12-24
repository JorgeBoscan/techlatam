import { ChevronDownIcon } from "@/components/shell/icons";
import { t, tPlural } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import { builtRolePath } from "@/lib/country-stats/country-routes";
import { share } from "@/lib/country-stats/page-data";

import { CARD_HEADING_CLASS } from "../content-page";
import { ChipLink } from "../country-role/chip-link";
import { ChevronRightIcon } from "../country-role/icons";

// Country.dc.html: the first four job types are link rows, the rest sit in a `<details>` as chips.
const ROW_COUNT = 4;

const ROW_CLASS = "flex min-h-11 items-center gap-3 text-[14px] text-text no-underline";

/** One link row; a job type this build has no page for is the same row as text (nothing to follow, nothing to underline). */
/** A job type's row: its key (the row's identity), its label and its eligible jobs in the country. */
interface RoleRowData {
  readonly key: string;
  readonly label: string;
  readonly jobs: number;
}

function RoleRow({
  locale,
  href,
  role,
  total,
}: {
  readonly locale: Locale;
  readonly href: string | undefined;
  readonly role: RoleRowData;
  readonly total: number;
}): React.ReactElement {
  const jobs = role.jobs;
  const content = (
    <>
      <span
        className={`flex-[0_0_160px] ${href === undefined ? "font-medium" : "font-medium text-accent-text underline underline-offset-[3px]"}`}
      >
        {role.label}
      </span>
      <div aria-hidden="true" className="h-3.5 flex-auto rounded-[4px] bg-panel">
        <div className="h-3.5 rounded-[4px] bg-accent" style={{ width: `${String(share(jobs, total))}%` }} />
      </div>
      <span className="flex-[0_0_60px] text-right text-muted">{formatNumber(locale, jobs)}</span>
      <ChevronRightIcon className={`flex-none text-muted${href === undefined ? " invisible" : ""}`} />
    </>
  );
  return href === undefined ? (
    <div className={ROW_CLASS}>{content}</div>
  ) : (
    <a href={href} className={ROW_CLASS}>
      {content}
    </a>
  );
}

/**
 * "By role family" (Country.dc.html): the four biggest job types as link rows (the whole row links to that country by
 * job type page), then the others behind a native `<details>` titled with their count, as link chips. No script: the
 * disclosure works with JavaScript off. A job type this build has no page for is text, not a link.
 */
export function RoleFamilyCard({
  locale,
  iso2,
  roles,
}: {
  readonly locale: Locale;
  readonly iso2: string;
  /** The country's job types, most jobs first. */
  readonly roles: readonly RoleRowData[];
}): React.ReactElement {
  const total = roles.reduce((sum, r) => sum + r.jobs, 0);
  const rows = roles.slice(0, ROW_COUNT);
  const more = roles.slice(ROW_COUNT);
  const href = (role: RoleRowData): string | undefined => builtRolePath(locale, iso2, role.key);
  return (
    <div className="box-border flex flex-[1_1_460px] flex-col gap-3 rounded-[18px] border border-border bg-surface p-4 min-[641px]:p-6">
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "countries", "roleFamily.heading")}</h2>
      {total === 0 ? (
        <p className="m-0 text-[14px] text-muted">{t(locale, "countries", "roleFamily.empty")}</p>
      ) : (
        rows.map((role) => <RoleRow key={role.key} locale={locale} href={href(role)} role={role} total={total} />)
      )}
      {total > 0 && more.length > 0 && (
        <details className="border-t border-border pt-2">
          <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2 text-[14px] font-semibold text-accent-text [&::-webkit-details-marker]:hidden">
            {tPlural(locale, "countries", "roleFamily.more", more.length)}
            <ChevronDownIcon />
          </summary>
          <div className="flex flex-wrap gap-2 pt-2">
            {more.map((role) => (
              <ChipLink key={role.key} href={href(role)}>
                {role.label}
              </ChipLink>
            ))}
          </div>
        </details>
      )}
    </div>
  );
}

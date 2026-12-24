import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { builtCountryPath } from "@/lib/country-stats/country-routes";
import type { Named } from "@/lib/country-stats/page-data";

import { CARD_HEADING_CLASS } from "../content-page";

const PILL = "box-border inline-flex min-h-9 items-center rounded-full border border-border px-3.5 py-2";
// Drawn 36 px tall (the pill is the inner span); the link's own box is 44 px with -4 px vertical margins, so the wrapped
// rows keep the design's 8 px gap and the tap area is 44 px (maintainer standing rule).
const BOX = "-my-1 flex min-h-11 items-center text-[14px] text-text";

/**
 * "Other countries": pill links to the biggest other published countries (aggregates only: a name and a link). A country
 * this build has no page for is the same pill as text.
 */
export function OtherCountries({
  locale,
  chips,
}: {
  readonly locale: Locale;
  readonly chips: readonly Named[];
}): React.ReactElement {
  return (
    <nav aria-label={t(locale, "countries", "page.others")} className="flex flex-col gap-2.5">
      <h2 className={CARD_HEADING_CLASS}>{t(locale, "countries", "page.others")}</h2>
      <div className="flex flex-wrap gap-2">
        {chips.map((other) => {
          const pill = <span className={PILL}>{other.name}</span>;
          const href = builtCountryPath(locale, other.iso2);
          return href === undefined ? (
            <div key={other.iso2} className={BOX}>
              {pill}
            </div>
          ) : (
            <a key={other.iso2} href={href} className={BOX}>
              {pill}
            </a>
          );
        })}
      </div>
    </nav>
  );
}

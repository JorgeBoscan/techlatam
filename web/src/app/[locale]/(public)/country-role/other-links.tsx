import { t } from "@/i18n/dictionaries";
import { type Locale } from "@/i18n/locales";
import { builtRolePath } from "@/lib/country-stats/country-routes";
import type { RoleView } from "@/lib/country-stats/page-data";

import { CARD_HEADING_CLASS } from "../content-page";
import { ChipLink } from "./chip-link";
import { typeInSentence } from "./type-label";

function Chips({
  heading,
  children,
}: {
  readonly heading: string;
  readonly children: React.ReactNode;
}): React.ReactElement {
  return (
    <nav aria-label={heading} className="flex flex-col gap-2.5">
      <h2 className={CARD_HEADING_CLASS}>{heading}</h2>
      <div className="flex flex-wrap gap-2">{children}</div>
    </nav>
  );
}

/**
 * "{Type} jobs in other countries" and "Other job types in {country}" (CountryRole.dc.html): pill links to the same
 * job type in every other country that has at least one such job (most first), and to the country's other job types.
 * A name and a link each: no job data. A page this build does not have is the same pill as text.
 */
export function OtherLinks({
  locale,
  view,
  countryIn,
}: {
  readonly locale: Locale;
  readonly view: RoleView;
  readonly countryIn: string;
}): React.ReactElement {
  return (
    <>
      {view.otherCountries.length > 0 && (
        <Chips
          heading={t(locale, "countries", "role.otherCountries", {
            label: view.label,
            type: typeInSentence(locale, view.label),
          })}
        >
          {view.otherCountries.map((c) => (
            <ChipLink key={c.iso2} href={builtRolePath(locale, c.iso2, view.key)}>
              {c.name}
            </ChipLink>
          ))}
        </Chips>
      )}
      <Chips heading={t(locale, "countries", "role.otherTypes", { country: countryIn })}>
        {view.otherTypes.map((f) => (
          <ChipLink key={f.key} href={builtRolePath(locale, view.iso2, f.key)}>
            {f.label}
          </ChipLink>
        ))}
      </Chips>
    </>
  );
}

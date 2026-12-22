import { t } from "@/i18n/dictionaries";
import { type Locale } from "@/i18n/locales";
import { allCountries, COUNTRY_PATH_SEGMENT, type CountryStats } from "@/lib/country-stats";
import { roleFamilies, roleOf } from "@/lib/country-stats/roles";
import type { RoleFamily } from "@/lib/country-stats/types";

import { CARD_HEADING_CLASS } from "../content-page";
import { ChipLink } from "./chip-link";
import { rolePath } from "./role-path";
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
 * A name and a link each: no job data.
 */
export function OtherLinks({
  locale,
  country,
  family,
  countryIn,
}: {
  readonly locale: Locale;
  readonly country: CountryStats;
  readonly family: RoleFamily;
  readonly countryIn: string;
}): React.ReactElement {
  const others = allCountries()
    .filter((c) => c.iso2 !== country.iso2 && (roleOf(c, family.key)?.eligible_jobs ?? 0) > 0)
    .sort((a, b) => (roleOf(b, family.key)?.eligible_jobs ?? 0) - (roleOf(a, family.key)?.eligible_jobs ?? 0));
  // The taxonomy order, as the render draws it.
  const types = roleFamilies().filter((f) => f.key !== family.key);
  return (
    <>
      {others.length > 0 && (
        <Chips
          heading={t(locale, "countries", "role.otherCountries", {
            // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
            label: family.labels[locale],
            // eslint-disable-next-line security/detect-object-injection -- same as above.
            type: typeInSentence(locale, family.labels[locale]),
          })}
        >
          {others.map((c) => (
            <ChipLink
              key={c.iso2}
              // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
              href={`/${locale}/${COUNTRY_PATH_SEGMENT[locale]}/${c.slugs[locale]}/${family.slugs[locale]}`}
            >
              {/* eslint-disable-next-line security/detect-object-injection -- same as above. */}
              {c.names[locale]}
            </ChipLink>
          ))}
        </Chips>
      )}
      <Chips heading={t(locale, "countries", "role.otherTypes", { country: countryIn })}>
        {types.map((f) => (
          <ChipLink key={f.key} href={rolePath(locale, country, f)}>
            {/* eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input. */}
            {f.labels[locale]}
          </ChipLink>
        ))}
      </Chips>
    </>
  );
}

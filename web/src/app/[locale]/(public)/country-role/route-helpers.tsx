// Shared by the three literal per-locale route folders (tech-jobs/[slug]/[role], empleos-tecnologia/[slug]/[role],
// vagas-tecnologia/[slug]/[role]): the same pattern as country/route-helpers.tsx, one level deeper. Holds no route of
// its own (no page.tsx here).
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { countryIn } from "@/i18n/country-locale";
import { t } from "@/i18n/dictionaries";
import { type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";
import type { CountryStats } from "@/lib/country-stats";
import { allCountries, COUNTRY_PATH_SEGMENT, findBySlug, isRolePublished } from "@/lib/country-stats";
import { roleBySlug, roleFamilies } from "@/lib/country-stats/roles";
import type { RoleFamily } from "@/lib/country-stats/types";
import { formatViolations } from "@/lib/country-stats/validate";
import { validateRoleIntroSets } from "@/lib/country-stats/validate-intro";
import { pageMetadata } from "@/lib/seo/metadata";

import { CountryRolePageContent } from "./content";
import { typeInSentence } from "./type-label";

// A half-present introduction (some languages written, others not) or one with an unknown placeholder fails the
// build; a country by job type page with no introduction at all is simply unpublished (isRolePublished). Server-only
// module, so the fs read never reaches a client bundle.
const introViolations = validateRoleIntroSets(
  allCountries(),
  roleFamilies().map((r) => r.key),
);
if (introViolations.length > 0) {
  throw new Error(`job type introduction is invalid:\n${formatViolations(introViolations)}`);
}

type RouteParams = Readonly<{ locale: Locale; slug: string; role: string }>;

/** Every country by every job type, in this locale's slugs: a page exists for each, published or not (F19). */
export function staticParamsForLocale<L extends Locale>(locale: L): { locale: L; slug: string; role: string }[] {
  return allCountries().flatMap((country) =>
    roleFamilies().map((family) => ({
      locale,
      // eslint-disable-next-line security/detect-object-injection -- locale: L extends Locale is a closed three-member union, never external input.
      slug: country.slugs[locale],
      // eslint-disable-next-line security/detect-object-injection -- same as above.
      role: family.slugs[locale],
    })),
  );
}

/** Resolves the country and job type for this locale's slugs, or calls notFound() (an unknown slug 404s). */
function requireRoute(locale: Locale, slug: string, role: string): { country: CountryStats; family: RoleFamily } {
  const country = findBySlug(locale, slug);
  const family = roleBySlug(locale, role);
  if (country === undefined || family === undefined) {
    notFound();
  }
  return { country, family };
}

/** The equivalent page's path in each locale, from the two objects' own slugs: never a prefix substitution. */
function pathsByLocale(country: CountryStats, family: RoleFamily): Record<Locale, string> {
  const path = (loc: Locale): string =>
    // eslint-disable-next-line security/detect-object-injection -- loc: Locale is a closed three-member union, never external input.
    `/${loc}/${COUNTRY_PATH_SEGMENT[loc]}/${country.slugs[loc]}/${family.slugs[loc]}`;
  return Object.fromEntries(SUPPORTED_LOCALES.map((loc) => [loc, path(loc)])) as Record<Locale, string>;
}

/** `generateMetadata` for one locale's route: title and description, hreflang, and the robots directive from the single publication predicate. */
export function metadataForLocale(locale: Locale): (props: { params: Promise<RouteParams> }) => Promise<Metadata> {
  return async ({ params }) => {
    const { slug, role } = await params;
    const { country, family } = requireRoute(locale, slug, role);
    // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
    const countryName = country.names[locale];
    // eslint-disable-next-line security/detect-object-injection -- same as above.
    const type = typeInSentence(locale, family.labels[locale]);
    return pageMetadata({
      locale,
      title: t(locale, "countries", "role.page.heading", {
        type,
        country: countryIn(locale, country.iso2, countryName),
      }),
      description: t(locale, "countries", "role.page.description", {
        type,
        country: countryIn(locale, country.iso2, countryName),
      }),
      pathsByLocale: pathsByLocale(country, family),
      // Below threshold: `follow: true` (a real page other pages link to) but `index: false`.
      robots: { index: isRolePublished(country, family.key), follow: true },
    });
  };
}

/** The page body, shared by every locale's thin `page.tsx`. */
export async function renderCountryRolePage({ params }: { params: Promise<RouteParams> }): Promise<React.ReactElement> {
  const { locale, slug, role } = await params;
  const { country, family } = requireRoute(locale, slug, role);
  return <CountryRolePageContent locale={locale} country={country} family={family} />;
}

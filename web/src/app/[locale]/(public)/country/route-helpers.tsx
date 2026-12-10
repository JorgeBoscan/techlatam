// Shared by the three literal per-locale route folders (tech-jobs/,
// empleos-tecnologia/, vagas-tecnologia/ — ARCHITECTURE §12.2's three
// route shapes; a single [locale]/[segment]/[slug] route can't give
// each locale its own literal path segment under static export, so
// each locale gets its own folder, each a thin wrapper around this
// module). Kept under country/ — this WP's named directory — since it
// holds no route of its own (no page.tsx here).
import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { countryIn } from "@/i18n/country-locale";
import { t } from "@/i18n/dictionaries";
import { type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";
import type { CountryStats } from "@/lib/country-stats";
import {
  allCountries,
  COUNTRY_PATH_SEGMENT,
  findBySlug,
  isPublished,
  mapCountrySlugForLocale,
} from "@/lib/country-stats";
import { formatViolations } from "@/lib/country-stats/validate";
import { validateIntroSets } from "@/lib/country-stats/validate-intro";
import { pageMetadata } from "@/lib/seo/metadata";

import { CountryPageContent } from "./content";

/**
 * T054: the equivalent page's path per locale, through WP09's own
 * cross-locale slug mapping — never a prefix substitution, since each
 * locale's country route segment AND slug both differ
 * (`COUNTRY_PATH_SEGMENT`, `mapCountrySlugForLocale`). All three
 * locales have a page for every country (published or not, T047's
 * 404-only-on-an-unknown-slug contract), so this never returns a
 * partial map.
 */
function countryPathsByLocale(locale: Locale, slug: string): Record<Locale, string> {
  const result: Partial<Record<Locale, string>> = {};
  for (const loc of SUPPORTED_LOCALES) {
    const localizedSlug = loc === locale ? slug : mapCountrySlugForLocale(locale, slug, loc);
    if (localizedSlug === undefined) {
      throw new Error(
        `country slug "${slug}" (${locale}) has no ${loc} equivalent — every country ships in all three locales`,
      );
    }
    // eslint-disable-next-line security/detect-object-injection -- loc: Locale is a closed three-member union, never external input.
    result[loc] = `/${loc}/${COUNTRY_PATH_SEGMENT[loc]}/${localizedSlug}`;
  }
  return result as Record<Locale, string>;
}

// A half-present country introduction (some locales written, others not) fails the build; a country with no
// introduction at all is simply unpublished (isPublished). Server-only module, so the fs read never reaches a
// client bundle.
const introViolations = validateIntroSets(allCountries());
if (introViolations.length > 0) {
  throw new Error(`country introduction is incomplete:\n${formatViolations(introViolations)}`);
}

export function staticParamsForLocale<L extends Locale>(locale: L): { locale: L; slug: string }[] {
  // eslint-disable-next-line security/detect-object-injection -- locale: L extends Locale is a closed three-member union, never external input.
  return allCountries().map((country) => ({ locale, slug: country.slugs[locale] }));
}

/** Resolves the country for this locale's slug, or calls notFound() (an unknown slug 404s, per T047). */
export function requireCountry(locale: Locale, slug: string): CountryStats {
  const country = findBySlug(locale, slug);
  if (country === undefined) {
    notFound();
  }
  return country;
}

type RouteParams = Readonly<{ locale: Locale; slug: string }>;

/** `generateMetadata` for one locale's country route: title plus the robots directive derived from the single publication predicate (T044) — never re-derived per route. */
export function metadataForLocale(locale: Locale): (props: { params: Promise<RouteParams> }) => Promise<Metadata> {
  return async ({ params }) => {
    const { slug } = await params;
    const country = requireCountry(locale, slug);
    // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
    const countryName = country.names[locale];
    return pageMetadata({
      locale,
      title: t(locale, "countries", "page.heading", { country: countryIn(locale, country.iso2, countryName) }),
      description: t(locale, "countries", "page.description", { country: countryName }),
      pathsByLocale: countryPathsByLocale(locale, slug),
      // Below threshold: `follow: true` (a real, reachable page other
      // pages can still link to) but `index: false` (F19: "not to be
      // indexed") — never the blanket `noindex` shorthand, which would
      // also drop its (still-correct) hreflang alternates.
      robots: { index: isPublished(country), follow: true },
    });
  };
}

/** The page body, shared by every locale's thin `page.tsx`. */
export async function renderCountryPage({ params }: { params: Promise<RouteParams> }): Promise<React.ReactElement> {
  const { locale, slug } = await params;
  const country = requireCountry(locale, slug);
  return <CountryPageContent locale={locale} country={country} />;
}

// Shared by the three literal per-locale route folders (tech-jobs/,
// empleos-tecnologia/, vagas-tecnologia/ — ARCHITECTURE §12.2's three
// route shapes; a single [locale]/[segment]/[slug] route can't give
// each locale its own literal path segment under static export, so
// each locale gets its own folder, each a thin wrapper around this
// module). Kept under country/ — this WP's named directory — since it
// holds no route of its own (no page.tsx here).
import { join } from "node:path";

import type { Metadata } from "next";
import { notFound } from "next/navigation";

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
import { validatePublishedIntros } from "@/lib/country-stats/validate-intro";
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

// T043 step 6's published-country-needs-an-introduction check, run
// once per build. This is a server-only module (imported only by the
// three locale page.tsx files, never by a "use client" component), so
// its `node:fs` dependency (inside validate-intro.ts) never reaches
// Turbopack's client bundler — unlike `src/lib/country-stats/index.ts`,
// which locale-menu.tsx (client) also imports and which therefore must
// stay fs-free; see that file's header comment.
const introViolations = validatePublishedIntros(allCountries(), isPublished, join(process.cwd(), "content/countries"));
if (introViolations.length > 0) {
  throw new Error(`published country is missing its introduction:\n${formatViolations(introViolations)}`);
}

/** `generateStaticParams` for one locale's country route: every country, published and unpublished (F19: unpublished pages stay reachable by direct URL). */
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
      title: t(locale, "countries", "page.heading", { country: countryName }),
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

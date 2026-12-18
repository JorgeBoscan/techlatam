// T055: the sitemap is one enumeration, nothing re-derived. Static
// pages are listed by hand (the whole set of public, indexable routes
// — see the exclusion list below for what's deliberately absent);
// published country pages come from WP09's own `publishedCountries()`
// (never a `min_jobs` threshold re-check here — `country-stats/
// index.ts`'s header comment: "published" has exactly one definition).
//
// Deliberately excluded, and why:
//   - every `(app)` route (jobs, today, onboarding[/list|/preferences],
//     profile, settings, connect) and `/account-deleted`: signed-in or
//     signed-in-adjacent, never a search surface (same set `robots.ts`
//     disallows — see that file for the real route-segment list vs.
//     ARCHITECTURE §12.1's "/app/*" example).
//   - `/maintenance`: a system-state page, `noindex` at the route level.
//   - below-`min_jobs` country pages: `publishedCountries()` already
//     excludes them (F19: "excluded from the sitemap and marked not to
//     be indexed" — the second half is `route-helpers.tsx`'s
//     `robots: { index: isPublished(country), follow: true }`).
//   - `/404`, `/_not-found`: not a real path, nothing to list.
import type { MetadataRoute } from "next";

import { SUPPORTED_LOCALES } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, generatedDate, publishedCountries } from "@/lib/country-stats";
import { absoluteUrl } from "@/lib/seo/site";

// `output: "export"` needs this explicitly on every metadata route
// file — see robots.ts's comment.
export const dynamic = "force-static";

/** Every public, indexable static page's path suffix (identical across all three locale prefixes — see `lib/seo/alternates.ts`'s `samePathPerLocale`). "" is a locale's own root. */
const STATIC_PATH_SUFFIXES = [
  "",
  "/faq",
  "/how-it-works",
  "/privacy",
  "/terms",
  "/sources",
  "/coverage",
  "/quality",
  "/countries",
  "/sign-in",
];

export default function sitemap(): MetadataRoute.Sitemap {
  const entries: MetadataRoute.Sitemap = [];
  for (const suffix of STATIC_PATH_SUFFIXES) {
    for (const locale of SUPPORTED_LOCALES) {
      entries.push({ url: absoluteUrl(`/${locale}${suffix}`) });
    }
  }
  for (const country of publishedCountries()) {
    for (const locale of SUPPORTED_LOCALES) {
      // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
      const segment: string = COUNTRY_PATH_SEGMENT[locale];
      // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
      const slug: string = country.slugs[locale];
      entries.push({
        url: absoluteUrl(`/${locale}/${segment}/${slug}`),
        // The fixture's own "as of" date (T055 step 5) — never an
        // invented per-page date. Every country shares one `generated`
        // date because they come from the same aggregation run.
        lastModified: generatedDate(),
      });
    }
  }
  return entries;
}

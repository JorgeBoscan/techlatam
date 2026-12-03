// T053: one helper every public route's `generateMetadata` calls, so
// the shape (title, description, canonical, alternates, robots, Open
// Graph/Twitter) never gets hand-assembled twice and never drifts
// between routes. Titles and descriptions are translated content the
// caller already resolved from its own namespace (`t(locale, ...)`) —
// this module owns no copy, only the shape (see T053 step 2: "your
// helper takes already-translated values rather than owning the
// copy").
//
// Open Graph/Twitter fields are deliberately NOT set here, by every
// page, even though `title`/`description` are: Next's metadata merge
// is per-field-key, not a deep merge of nested objects — a page that
// sets its OWN `openGraph`/`twitter` object fully replaces whatever an
// ancestor layout resolved for that field, including the `og:image`
// Next's file convention (`(public)/opengraph-image.tsx`, T056) had
// already merged in at the `(public)` layout's own level (confirmed
// against `next/dist/lib/metadata/metadata-resolution-primitives.js`'s
// `mergeMetadata`/`mergeStaticMetadata`: `case 'openGraph'` replaces
// `resolvedMetadata.openGraph` outright from this segment's own
// `metadata.openGraph` alone, with no access to the parent's value).
// So the per-page `<title>`/`<meta name="description">` (this
// function's real job, and what F9/T053 actually ask for) stay
// distinct per page, while the Open Graph/Twitter card — title,
// description AND image — is one shared, generic one set once at
// `(public)/layout.tsx`, which every page then inherits untouched.
// Documented, not accidental: see that file's comment.
import type { Metadata } from "next";

import type { Locale } from "@/i18n/locales";

import { buildAlternates, samePathPerLocale } from "./alternates";

export interface PageMetadataInput {
  locale: Locale;
  title: string;
  description: string;
  /** Identical path suffix across all three locales (e.g. "/faq", or "" for a locale's root). Mutually exclusive with `pathsByLocale`. */
  pathSuffix?: string;
  /** The equivalent page's path per locale, when the suffix differs per locale (country routes). Mutually exclusive with `pathSuffix`. */
  pathsByLocale?: Record<Locale, string>;
  /**
   * Explicit `{ index, follow }` for a page whose two halves differ —
   * the country-route case (T044/T047): a below-threshold country
   * stays `follow: true` (it's a real, reachable page other pages can
   * link to) but `index: false` (F19: "not to be indexed"). Takes
   * priority over `noindex` below.
   */
  robots?: { index: boolean; follow: boolean };
  /**
   * Shorthand for `robots: { index: false, follow: false }` — signed-in
   * routes and system-state pages (maintenance): "they are not search
   * surfaces" (T053 step 5). Defaults to indexable, since every other
   * caller is itself a public search surface.
   */
  noindex?: boolean;
}

export function pageMetadata(input: PageMetadataInput): Metadata {
  const { locale, title, description } = input;
  const robots =
    input.robots ?? (input.noindex === true ? { index: false, follow: false } : { index: true, follow: true });
  const metadata: Metadata = {
    title,
    description,
    robots,
  };
  // Alternates are correct even for a `noindex`-but-`follow` page (the
  // unpublished-country case, T054's edge case): the page is still
  // reachable and still has correct siblings. They're omitted only when
  // `follow` is also false — a page this helper's caller marked as not
  // a search surface at all, where there is no "equivalent page" claim
  // to make.
  if (robots.follow) {
    const pathsByLocale = input.pathsByLocale ?? samePathPerLocale(input.pathSuffix ?? "");
    const alternates = buildAlternates(locale, pathsByLocale);
    metadata.alternates = { canonical: alternates.canonical, languages: alternates.languages };
  }
  return metadata;
}

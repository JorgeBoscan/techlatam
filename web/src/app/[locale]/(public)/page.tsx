import type { Metadata } from "next";

import { LandingConnectAi } from "@/components/public/landing-connect-ai";
import { LandingCountriesTeaser } from "@/components/public/landing-countries";
import { LandingFaq } from "@/components/public/landing-faq";
import { LandingFinalCta } from "@/components/public/landing-final-cta";
import { LandingHero } from "@/components/public/landing-hero";
import { LandingHowItWorks } from "@/components/public/landing-how-it-works";
import { LandingSourcesStrip } from "@/components/public/landing-sources";
import { LandingWhy } from "@/components/public/landing-why";
import { RevealObserver } from "@/components/public/reveal-observer";
import { JsonLd } from "@/components/seo/json-ld";
import { webApplicationJsonLd } from "@/components/seo/structured-data";
import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale } from "@/i18n/locales";
import { allCountries, publishedCountries } from "@/lib/country-stats";
import { sortCountriesForIndex } from "@/lib/country-stats/sort-countries";
import { pageMetadata } from "@/lib/seo/metadata";

export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "landing", "meta.title"),
    description: t(locale, "landing", "meta.description"),
    pathSuffix: "",
  });
}

/**
 * The landing page (F9, T035). Follows docs/design/pages/Main.dc.html for
 * structure, content, spacing and section order, split into one
 * component per section (each file under src/components/public/landing-*)
 * to stay inside web/AGENTS.md's 400-line file / 80-line component
 * limits. See landing-hero.tsx's and landing-why.tsx's file comments for
 * the two PRD-vs-design conflicts this page resolves in the PRD's favour
 * (C-004: no job titles, descriptions or links on a public page, even
 * illustrative ones) and this WP's handover note for the third
 * (self-hosted-or-system fonts instead of the design's Google Fonts
 * link, web/AGENTS.md: "No third-party scripts, fonts or analytics").
 *
 * The design's 820 px and 1000 px breakpoints are kept as their own
 * `min-[…]` breakpoints rather than collapsed into Tailwind's nearest
 * default (T035 edge case).
 */
export default async function LandingPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return (
    <div className="overflow-x-clip">
      {/* Organization and WebSite are emitted once per page by the shared public layout; WebApplication's natural home is here and on "Connect your AI" (T057 step 1). */}
      <JsonLd data={webApplicationJsonLd(`/${locale}`)} />
      <LandingHero locale={locale} />
      <LandingSourcesStrip locale={locale} />
      <LandingHowItWorks locale={locale} />
      <LandingConnectAi locale={locale} />
      <LandingWhy locale={locale} />
      {/* No published country (a deploy build has no country numbers yet): no empty band on the landing. */}
      {publishedCountries().length > 0 ? (
        <LandingCountriesTeaser
          locale={locale}
          countries={sortCountriesForIndex(locale, publishedCountries())}
          total={allCountries().length}
        />
      ) : null}
      <LandingFaq locale={locale} />
      <LandingFinalCta locale={locale} />
      <RevealObserver />
    </div>
  );
}

"use client";

import type { Locale } from "@/i18n/locales";
import { type CountryView, countryView, type Intro } from "@/lib/country-stats/page-data";

import { useLiveFile } from "../use-live-file";
import { CountryPageBody } from "./body";

/**
 * The country page and its live swap (see use-live-file.ts). It always draws `CountryPageBody`, from the view the
 * server built from the build's file, until a valid, newer answer with this country arrives, then from the view of the
 * answer: the same component in the same place, so React updates the nodes it has. A failed answer leaves the build's
 * view, hence the very DOM the no-script page has. `generated` is the build's file date.
 */
export function LiveCountryPage({
  locale,
  iso2,
  generated,
  intro,
  build,
}: {
  readonly locale: Locale;
  readonly iso2: string;
  readonly generated: string;
  readonly intro: Intro;
  readonly build: CountryView;
}): React.ReactElement {
  const live = useLiveFile(generated, iso2);
  const view = (live === null ? undefined : countryView(live, { iso2, locale, intro })) ?? build;
  return <CountryPageBody locale={locale} view={view} />;
}

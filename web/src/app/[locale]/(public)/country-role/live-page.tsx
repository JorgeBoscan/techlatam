"use client";

import type { Locale } from "@/i18n/locales";
import { type Intro, type RoleView, roleView } from "@/lib/country-stats/page-data";

import { useLiveFile } from "../use-live-file";
import { CountryRolePageBody } from "./body";

/** The country by job type page and its live swap: see `LiveCountryPage` (../country/live-page.tsx); `role` is the job type's key. */
export function LiveRolePage({
  locale,
  iso2,
  role,
  generated,
  intro,
  build,
}: {
  readonly locale: Locale;
  readonly iso2: string;
  readonly role: string;
  readonly generated: string;
  readonly intro: Intro;
  readonly build: RoleView;
}): React.ReactElement {
  const live = useLiveFile(generated, iso2, role);
  const view = (live === null ? undefined : roleView(live, role, { iso2, locale, intro })) ?? build;
  return <CountryRolePageBody locale={locale} view={view} />;
}

import type { ReactElement } from "react";

import { ApplicationsView } from "@/components/app/applications/applications-view";
import { assertSupportedLocale } from "@/i18n/locales";

/**
 * My applications (F9, FR-038/FR-039, WP23/WP16). Lives in the `(app)`
 * group, inside the shell `(app)/layout.tsx` already provides — that
 * layout's own `metadata.robots = { index: false, follow: false }`
 * covers this route too, and `robots.ts`'s `SIGNED_IN_PATH_SEGMENTS`
 * adds this route's own segment (`applications`) so the disallow rule
 * matches it as well (F19: an application record is job-specific user
 * data, never a public search surface).
 */
export default async function ApplicationsPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <ApplicationsView locale={locale} />;
}

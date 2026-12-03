import { assertSupportedLocale } from "@/i18n/locales";

import JobDetailPage from "./job-detail-page";

/**
 * The job detail route (FR-036, F9). A server component only so it can
 * resolve `[locale]` the same way `(app)/today/page.tsx` does; the
 * route's own `?id=` lookup and rendering are `JobDetailPage`'s job —
 * see that file for the static-export routing decision. `noindex` comes
 * from the `(app)/layout.tsx` group metadata already, same as every
 * other signed-in route.
 */
export default async function JobsPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <JobDetailPage locale={locale} />;
}

import { assertSupportedLocale } from "@/i18n/locales";

import { AdminReviews } from "./admin-reviews";

/** The admin Service reviews page (F12), built from `docs/design/pages/AdminReviews.dc.html`. Admins only; the API enforces it. */
export default async function AdminReviewsPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  return <AdminReviews locale={assertSupportedLocale(rawLocale)} />;
}

import { assertSupportedLocale } from "@/i18n/locales";

import { AdminUsage } from "./admin-usage";

/** The admin Usage page (F15), built from `docs/design/pages/AdminUsage.dc.html`. Admins only; the API enforces it. */
export default async function AdminUsagePage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  return <AdminUsage locale={assertSupportedLocale(rawLocale)} />;
}

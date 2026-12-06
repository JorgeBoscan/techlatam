import { assertSupportedLocale } from "@/i18n/locales";

import { AdminOverview } from "./admin-overview";

/** The Admin overview (FR-011), built from `docs/design/pages/Admin.dc.html`. Admins only; the API enforces it. */
export default async function AdminPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  return <AdminOverview locale={assertSupportedLocale(rawLocale)} />;
}

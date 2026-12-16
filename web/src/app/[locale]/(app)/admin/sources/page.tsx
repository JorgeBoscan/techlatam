import { assertSupportedLocale } from "@/i18n/locales";

import { AdminSourcesTab } from "./admin-sources-tab";

/**
 * Admin Sources (v1-21): each source's last run and a Re-run button. No render draws this tab; it is built from
 * `docs/design/pages/Admin.dc.html` and `AdminUsers.dc.html` (docs/design/checklists/AdminSources.md). Admins only,
 * behind the second factor of the admin layout; the API enforces both.
 */
export default async function AdminSourcesPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  return <AdminSourcesTab locale={assertSupportedLocale(rawLocale)} />;
}

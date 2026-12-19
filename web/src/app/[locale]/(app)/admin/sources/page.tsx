import { assertSupportedLocale } from "@/i18n/locales";

import { AdminCompanies } from "./admin-companies";

/**
 * Admin "Companies and sources" (v1-41; it replaces the v1-21 Sources tab at the same route). Built from
 * `docs/design/pages/AdminCompanies.dc.html` (docs/design/checklists/AdminCompanies.md). Admins only, behind the second
 * factor of the admin layout; the API enforces both.
 */
export default async function AdminCompaniesPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  return <AdminCompanies locale={assertSupportedLocale(rawLocale)} />;
}

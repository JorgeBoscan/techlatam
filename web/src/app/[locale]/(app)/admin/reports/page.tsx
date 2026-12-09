import { AdminReports } from "@/components/app/admin/reports/admin-reports";
import { assertSupportedLocale } from "@/i18n/locales";

/** The admin Job reports page (F14), built from `docs/design/pages/AdminReports.dc.html`. Admins only; the API enforces it. */
export default async function AdminReportsPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  return <AdminReports locale={assertSupportedLocale(rawLocale)} />;
}

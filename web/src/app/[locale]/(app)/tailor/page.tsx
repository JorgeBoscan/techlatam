import { assertSupportedLocale } from "@/i18n/locales";

import { TailorView } from "./tailor-view";

/** CV tailoring (F22), reached from the job detail's Apply kit. The job comes from `?id=`, as on the job detail. */
export default async function TailorPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <TailorView locale={locale} />;
}

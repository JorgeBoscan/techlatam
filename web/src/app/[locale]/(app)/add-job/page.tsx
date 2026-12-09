import { assertSupportedLocale } from "@/i18n/locales";

import { AddJobView } from "./add-job-view";

/**
 * Add a job from anywhere (F18, AddJob.dc.html): the dialog as a route inside the signed-in shell, so it inherits the
 * auth guard and `noindex` from `(app)/layout.tsx`. `?from=today|applications` says where it returns to.
 */
export default async function AddJobPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;

  return <AddJobView locale={assertSupportedLocale(rawLocale)} />;
}

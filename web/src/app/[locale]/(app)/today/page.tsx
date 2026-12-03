import { assertSupportedLocale } from "@/i18n/locales";

import { TodayView } from "./today-view";

/**
 * Today (FR-032–FR-034, F9): "the ranked list only." The "+ Add a job
 * from anywhere" button F9's mock also shows is F18, explicitly out of
 * scope (PRD §12.1 lists it under "Later") — this page never renders
 * it. Built from `docs/design/pages/Today.dc.html` and
 * `TodayEmpty.dc.html`; lives in the `(app)` group, inside the shell
 * `(app)/layout.tsx` already provides.
 */
export default async function TodayPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <TodayView locale={locale} />;
}

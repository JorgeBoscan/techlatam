import { assertSupportedLocale } from "@/i18n/locales";

import { AiRunView } from "./ai-run-view";

/**
 * The monthly AI run (F12), built from `docs/design/pages/AIRun.dc.html` and `AIRunStates.dc.html`. The service review
 * prompt (AIRun.dc.html:50-55) is not here: it ships with the admin reviews in v1-01.
 */
export default async function AiRunPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return <AiRunView locale={locale} />;
}

import { PreferencesForm } from "@/components/app/forms/preferences-form";
import { assertSupportedLocale } from "@/i18n/locales";

/** Step 2 (T066): preferences, built from `docs/design/pages/OnboardingPrefs.dc.html`. */
export default async function OnboardingPreferencesPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);

  return <PreferencesForm locale={locale} />;
}

import { OnboardingList } from "@/components/app/forms/onboarding-list";
import { assertSupportedLocale } from "@/i18n/locales";

/** Step 3 (T067): the first ranked list and "Go to Today". */
export default async function OnboardingListPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);

  return <OnboardingList locale={locale} />;
}

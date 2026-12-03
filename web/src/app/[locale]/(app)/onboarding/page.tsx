import { ProfileForm } from "@/components/app/forms/profile-form";
import { assertSupportedLocale } from "@/i18n/locales";

/**
 * Step 1 (T065): the profile form and its JSON-paste twin. Built from
 * `docs/design/pages/Onboarding.dc.html`, minus the "Upload your CV"
 * method card — see `ProfileForm`'s own comment for why.
 */
export default async function OnboardingProfilePage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const locale = assertSupportedLocale((await params).locale);

  return <ProfileForm locale={locale} />;
}

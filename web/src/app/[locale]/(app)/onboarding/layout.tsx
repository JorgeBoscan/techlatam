import { notFound } from "next/navigation";

import { OnboardingShell } from "@/components/app/forms/onboarding-shell";
import { isSupportedLocale, type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

// Nested layouts under [locale] must each export generateStaticParams,
// or static export silently drops their routes ([locale]/layout.tsx's
// comment, which (app)/layout.tsx and (public)/layout.tsx also follow).
export const dynamicParams = false;

export function generateStaticParams(): { locale: Locale }[] {
  return SUPPORTED_LOCALES.map((locale) => ({ locale }));
}

/**
 * The onboarding route group's shell (T064): the progress indicator,
 * the step guard and the way out, all owned by `OnboardingShell` so the
 * three step pages underneath only render their own step's content.
 */
export default async function OnboardingLayout({
  children,
  params,
}: Readonly<{
  children: React.ReactNode;
  params: Promise<{ locale: string }>;
}>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  if (!isSupportedLocale(rawLocale)) {
    notFound();
  }
  const locale: Locale = rawLocale;

  return <OnboardingShell locale={locale}>{children}</OnboardingShell>;
}

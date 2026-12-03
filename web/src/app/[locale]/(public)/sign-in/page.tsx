import type { Metadata } from "next";

import { t } from "@/i18n/dictionaries";
import { assertSupportedLocale } from "@/i18n/locales";
import { pageMetadata } from "@/lib/seo/metadata";

import { SignInCard } from "./sign-in-card";

export async function generateMetadata({ params }: { params: Promise<{ locale: string }> }): Promise<Metadata> {
  const locale = assertSupportedLocale((await params).locale);
  return pageMetadata({
    locale,
    title: t(locale, "account", "signIn.title"),
    description: t(locale, "account", "signIn.description"),
    pathSuffix: "/sign-in",
  });
}

/**
 * Sign-in (T058, FR-027). Built from docs/design/pages/SignIn.dc.html.
 * Lives in the `(public)` group — a signed-out visitor must reach it —
 * and renders inside the public shell ((public)/layout.tsx), which
 * already provides the surrounding `<main>`.
 *
 * The waitlist state (F1's user cap, Waitlist.dc.html) is out of scope:
 * PRD §12.1 lists it under "Later". This page never renders it.
 */
export default async function SignInPage({
  params,
}: Readonly<{ params: Promise<{ locale: string }> }>): Promise<React.ReactElement> {
  const { locale: rawLocale } = await params;
  const locale = assertSupportedLocale(rawLocale);

  return (
    <div className="flex justify-center px-5 py-10 sm:px-6">
      <SignInCard locale={locale} />
    </div>
  );
}

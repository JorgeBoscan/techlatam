import type { ReactElement, ReactNode } from "react";

import { assertSupportedLocale } from "@/i18n/locales";

import { SecondFactorArea } from "./second-factor-gate";

/** Every admin page sits behind the second factor (FR-011); the server enforces it, this keeps the pages from asking. */
export default async function AdminLayout({
  children,
  params,
}: Readonly<{ children: ReactNode; params: Promise<{ locale: string }> }>): Promise<ReactElement> {
  const { locale } = await params;
  return <SecondFactorArea locale={assertSupportedLocale(locale)}>{children}</SecondFactorArea>;
}

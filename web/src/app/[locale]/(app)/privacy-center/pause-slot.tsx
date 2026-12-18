"use client";

import { usePathname } from "next/navigation";
import type { ReactElement } from "react";

import { DEFAULT_LOCALE, isSupportedLocale } from "@/i18n/locales";

import { PauseCard } from "./pause-card";

/**
 * The "Pause my account" card, drawn beside Download my data (Privacy.dc.html:49). The Privacy center view renders the
 * slot without a locale, so it is read from the path's first segment, as the not-found page does.
 */
export function PauseSlot(): ReactElement {
  // `usePathname` is null outside a mounted router (the view's unit tests).
  const pathname = usePathname() as string | null;
  const segment = pathname?.split("/")[1];
  return <PauseCard locale={segment !== undefined && isSupportedLocale(segment) ? segment : DEFAULT_LOCALE} />;
}

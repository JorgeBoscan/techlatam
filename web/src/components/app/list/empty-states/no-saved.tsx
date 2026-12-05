import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { EmptyCard } from "./empty-card";

/** The Saved tab with nothing saved. No render draws it, so it is the same card as the designed states. */
export function NoSaved({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <EmptyCard title={t(locale, "today", "empty.noSaved.heading")} body={t(locale, "today", "empty.noSaved.body")} />
  );
}

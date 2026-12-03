import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

export function ApplicationsError({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div role="alert" className="flex flex-col items-start gap-3 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-lg font-semibold text-text">{t(locale, "applications", "error.heading")}</h2>
      <p className="text-sm text-muted">{t(locale, "applications", "error.body")}</p>
    </div>
  );
}

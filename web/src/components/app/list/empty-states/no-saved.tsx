import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * T075's third empty state: the Saved tab, with nothing saved — always
 * this message, regardless of active filters (`derive-list-state.ts`'s
 * precedence comment, and the edge case: unsaving the last job during
 * this session still shows this, not "no matches").
 */
export function NoSaved({ locale }: { readonly locale: Locale }): ReactElement {
  return (
    <div className="flex flex-col items-start gap-3 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-lg font-semibold text-text">{t(locale, "today", "empty.noSaved.heading")}</h2>
      <p className="text-sm text-muted">{t(locale, "today", "empty.noSaved.body")}</p>
    </div>
  );
}

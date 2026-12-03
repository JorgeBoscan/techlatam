import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

/**
 * T084's two distinct empty states: no applications at all ("none"), and
 * a search that matched nothing ("noMatches") — kept separate so a user
 * who has applications but a search with no hits never sees "nothing
 * here yet", which would read as if their data were gone.
 */
export function ApplicationsEmptyState({
  locale,
  variant,
}: {
  readonly locale: Locale;
  readonly variant: "none" | "noMatches";
}): ReactElement {
  return (
    <div className="flex flex-col items-start gap-3 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-lg font-semibold text-text">
        {t(locale, "applications", `empty.${variant}.heading`)}
      </h2>
      <p className="text-sm text-muted">{t(locale, "applications", `empty.${variant}.body`)}</p>
    </div>
  );
}

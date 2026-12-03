import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

type Analysis = components["schemas"]["Analysis"];

/**
 * Our ranking score, rendered as its own region — a different place on
 * the card/detail layout and a different visual treatment (a filled
 * chip, not the source badge's dashed outline) from `SourceBadge`
 * (T076 step 5, PRD F9: "our score is visually separate from the
 * source"). The two components never share a wrapper element, on
 * purpose: a user glancing at the card must not read this number as the
 * board's own rating.
 */
export function JobScore({ analysis, locale }: { readonly analysis: Analysis; readonly locale: Locale }): ReactElement {
  return (
    <div
      aria-label={t(locale, "job", "analysis.regionLabel")}
      className="flex flex-none flex-col items-center gap-1 rounded-[14px] bg-chip px-4 py-3"
    >
      <span className="font-display text-xl font-bold text-text">{formatPercent(locale, analysis.score)}</span>
      <span className="text-xs text-muted">
        {t(locale, "job", "analysis.confidence", { value: analysis.confidence })}
      </span>
    </div>
  );
}

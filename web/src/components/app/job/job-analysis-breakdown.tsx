import type { ReactElement } from "react";

import { formatNumber, formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

type Analysis = components["schemas"]["Analysis"];

/** `12.5` -> `"12%"`, never locale-formatted: used for a CSS width, not displayed text. */
function widthPercent(value: number): string {
  return `${String(Math.max(0, Math.min(100, Math.round(value * 100))))}%`;
}

/**
 * The per-component score bars (`JobDetail.dc.html`'s "Our analysis" card): a 13 px label and value, then an 8 px
 * `accent` bar on a `panel` track, radius 4. `breakdown`'s keys are config-driven component names
 * (`analysis.v1.json`'s own schema comment), not a closed set the locale files could translate, so they are rendered as
 * readable text (underscores to spaces), not run through `t()`. The render shows "22 / 25": a component reads "n / max"
 * from `breakdown_max`; when that map lacks the key (older payloads) it shows the single number, as a percentage.
 */
export function JobAnalysisBreakdown({
  analysis,
  locale,
}: {
  readonly analysis: Analysis;
  readonly locale: Locale;
}): ReactElement {
  const maxes = new Map(Object.entries(analysis.breakdown_max ?? {}));
  return (
    <div className="flex flex-col gap-3.5">
      {Object.entries(analysis.breakdown).map(([key, points]) => {
        const max = maxes.get(key);
        const value = max ? points / max : points;
        return (
          <div key={key} className="flex flex-col gap-1">
            <div className="flex justify-between gap-2 text-[13px]">
              <span className="block text-text first-letter:uppercase">{key.replaceAll("_", " ")}</span>
              <span className="text-muted">
                {max ? `${formatNumber(locale, points)} / ${formatNumber(locale, max)}` : formatPercent(locale, value)}
              </span>
            </div>
            <div aria-hidden="true" className="h-2 rounded-[4px] bg-panel">
              <div className="h-2 rounded-[4px] bg-accent" style={{ width: widthPercent(value) }} />
            </div>
          </div>
        );
      })}
    </div>
  );
}

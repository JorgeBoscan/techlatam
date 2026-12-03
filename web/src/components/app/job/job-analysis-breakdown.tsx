import type { ReactElement } from "react";

import { formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

type Analysis = components["schemas"]["Analysis"];

/** `12.5` -> `"12%"`, never locale-formatted: used for a CSS width, not displayed text. */
function widthPercent(value: number): string {
  return `${String(Math.max(0, Math.min(100, Math.round(value * 100))))}%`;
}

/**
 * The per-component score bars (`JobDetail.dc.html`'s "Score
 * breakdown"). `breakdown`'s keys are config-driven component names
 * (`analysis.v1.json`'s own schema comment), not a closed set the
 * locale files could translate — rendered as readable text (underscores
 * to spaces), not run through `t()`.
 */
export function JobAnalysisBreakdown({
  analysis,
  locale,
}: {
  readonly analysis: Analysis;
  readonly locale: Locale;
}): ReactElement {
  return (
    <div className="flex flex-col gap-3">
      {Object.entries(analysis.breakdown).map(([key, value]) => (
        <div key={key} className="flex flex-col gap-1">
          <div className="flex justify-between text-sm">
            <span className="text-text capitalize">{key.replaceAll("_", " ")}</span>
            <span className="text-muted">{formatPercent(locale, value)}</span>
          </div>
          <div className="h-2 rounded-full bg-chip">
            <div className="h-2 rounded-full bg-accent" style={{ width: widthPercent(value) }} />
          </div>
        </div>
      ))}
    </div>
  );
}

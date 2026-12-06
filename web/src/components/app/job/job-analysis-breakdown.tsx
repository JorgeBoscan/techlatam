import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import { formatNumber, formatPercent } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

type Analysis = components["schemas"]["Analysis"];

/** The scorer's fixed component order (contracts/analysis.v1: `components`); the labels live in the locale files. */
const COMPONENT_KEYS = ["role_title", "skills", "seniority", "salary", "languages", "work_mode_type"] as const;
type ComponentKey = (typeof COMPONENT_KEYS)[number];

interface Row {
  readonly key: string;
  readonly points: number;
  /** Absent only in an older payload whose `breakdown_max` lacks the key. */
  readonly max?: number | undefined;
  readonly unknown: boolean;
}

function isComponentKey(key: string): key is ComponentKey {
  return (COMPONENT_KEYS as readonly string[]).includes(key);
}

/** The rows, in the API's order; an older response (no `components`) falls back to `breakdown`, known keys first. */
function rowsOf(analysis: Analysis): readonly Row[] {
  if (analysis.components) {
    return analysis.components.map((c) => ({ ...c, unknown: c.state === "unknown" }));
  }
  const maxes = analysis.breakdown_max ?? {};
  const order = (key: string): number => {
    const at = (COMPONENT_KEYS as readonly string[]).indexOf(key);
    return at < 0 ? COMPONENT_KEYS.length : at;
  };
  const maxByKey = new Map(Object.entries(maxes));
  return Object.entries(analysis.breakdown)
    .sort(([a], [b]) => order(a) - order(b))
    .map(([key, points]) => ({ key, points, max: maxByKey.get(key), unknown: false }));
}

/** How full a bar is: points over max, or the bare 0..1 value of an older payload that sends no maximum. */
function fillOf(points: number, max: number | undefined): number {
  if (max === undefined) return points;
  return max > 0 ? points / max : 0;
}

/** `12.5` -> `"12%"`, never locale-formatted: used for a CSS width, not displayed text. */
function widthPercent(value: number): string {
  return `${String(Math.max(0, Math.min(100, Math.round(value * 100))))}%`;
}

/**
 * The six "Our analysis" rows (`JobDetail.dc.html`): a 13 px label and "points / max" spread apart, then an 8 px
 * `accent` bar on a `panel` track, radius 4. Labels come from the locale files by component key; a key the files do not
 * know (an older payload's config-driven name) is shown as readable text. An `unknown` component adds a muted
 * "· Not stated" (mission v0-20, Q4); its bar stays.
 */
export function JobAnalysisBreakdown({
  analysis,
  locale,
}: {
  readonly analysis: Analysis;
  readonly locale: Locale;
}): ReactElement {
  return (
    <div className="flex flex-col gap-3.5">
      {rowsOf(analysis).map(({ key, points, max, unknown }) => {
        const value = fillOf(points, max);
        const amount =
          max !== undefined
            ? `${formatNumber(locale, points)} / ${formatNumber(locale, max)}`
            : formatPercent(locale, value);
        return (
          <div key={key} data-row className="flex flex-col gap-1">
            <div className="flex justify-between gap-2 text-[13px]">
              <span className="block text-text first-letter:uppercase">
                {isComponentKey(key) ? t(locale, "job", `analysis.components.${key}`) : key.replaceAll("_", " ")}
              </span>
              <span className="text-muted">
                {unknown ? `${amount} · ${t(locale, "job", "analysis.notStated")}` : amount}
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

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

type Analysis = components["schemas"]["Analysis"];

/** The ring's circumference, 2 * pi * 24 (Today.dc.html `stroke-dasharray`). */
const RING_LENGTH = 150.8;

/** "high" -> "alta" in es; a level the locale files do not know (the schema leaves the set open) is shown as sent. */
function confidenceLabel(locale: Locale, level: string): string {
  if (level === "high" || level === "medium" || level === "low") {
    return t(locale, "job", `analysis.confidenceLevel.${level}`);
  }
  return level;
}

/**
 * Our ranking score as the design's ring (Today.dc.html): an `accent` arc over a track, the integer score in the
 * middle, and, on desktop, "Confidence: high" under it. `compact` is the phone card's ring (52 px, a `panel`
 * track, 16 px Inter digits, no confidence line). It stays a region of its own, never nested in `SourceBadge`: a
 * reader must not take our number for the board's own rating (PRD F9). The contract's score is an integer 0 to 100.
 */
export function JobScore({
  analysis,
  locale,
  compact = false,
}: {
  readonly analysis: Analysis;
  readonly locale: Locale;
  readonly compact?: boolean;
}): ReactElement {
  const score = Math.round(analysis.score);
  const offset = RING_LENGTH * (1 - Math.min(100, Math.max(0, score)) / 100);
  const size = compact ? 52 : 64;

  return (
    <div
      role="group"
      aria-label={t(locale, "job", "analysis.regionLabel")}
      className="flex flex-none flex-col items-center gap-1"
    >
      <svg
        role="img"
        aria-label={t(locale, "today", "card.scoreLabel", { score })}
        width={size}
        height={size}
        viewBox="0 0 56 56"
        className="flex-none"
      >
        <circle
          cx="28"
          cy="28"
          r="24"
          fill="none"
          strokeWidth="5"
          className={compact ? "stroke-panel" : "stroke-chip"}
        />
        <circle
          cx="28"
          cy="28"
          r="24"
          fill="none"
          strokeWidth="5"
          strokeLinecap="round"
          strokeDasharray={RING_LENGTH}
          strokeDashoffset={offset}
          transform="rotate(-90 28 28)"
          className="stroke-accent"
        />
        <text
          x="28"
          y="33"
          textAnchor="middle"
          fontSize={compact ? 16 : 15}
          fontWeight="700"
          className={compact ? "fill-text" : "fill-text font-display"}
        >
          {score}
        </text>
      </svg>
      {!compact && (
        <span className="text-xs text-muted">
          {t(locale, "job", "analysis.confidence", { value: confidenceLabel(locale, analysis.confidence) })}
        </span>
      )}
    </div>
  );
}

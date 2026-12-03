import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { EMPTY_FACET_FILTERS, type TodayFacetFilters } from "../types";
import { describeActiveFilters } from "./describe-active-filters";

/**
 * T075's second empty state: the source set has jobs (the baseline
 * query proved it, see `derive-list-state.ts`), but the active filters
 * exclude every one of them. Names the filters and offers to clear
 * them — "never show this message when the real cause is an empty
 * source set" is enforced one level up, in `derive-list-state.ts`.
 */
export function NoMatches({
  locale,
  filters,
  onClearFilters,
}: {
  readonly locale: Locale;
  readonly filters: TodayFacetFilters;
  readonly onClearFilters: (filters: TodayFacetFilters) => void;
}): ReactElement {
  return (
    <div className="flex flex-col items-start gap-3 rounded-[18px] border border-border bg-surface p-6">
      <h2 className="font-display text-lg font-semibold text-text">{t(locale, "today", "empty.noMatches.heading")}</h2>
      <p className="text-sm text-muted">
        {t(locale, "today", "empty.noMatches.body", { filters: describeActiveFilters(locale, filters) })}
      </p>
      <button
        type="button"
        onClick={() => {
          onClearFilters(EMPTY_FACET_FILTERS);
        }}
        className="min-h-11 rounded-[8px] border border-border px-4 text-sm font-medium text-text"
      >
        {t(locale, "today", "empty.noMatches.clearAll")}
      </button>
    </div>
  );
}

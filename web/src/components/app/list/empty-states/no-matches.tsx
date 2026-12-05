import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { EMPTY_FACET_FILTERS, type TodayFacetFilters } from "../types";
import { describeActiveFilters } from "./describe-active-filters";
import { actionClass, EmptyCard } from "./empty-card";

/** Filters exclude every job. No render draws it, so it is the same card as the designed states. */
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
    <EmptyCard
      title={t(locale, "today", "empty.noMatches.heading")}
      body={t(locale, "today", "empty.noMatches.body", { filters: describeActiveFilters(locale, filters) })}
      actions={
        <button
          type="button"
          onClick={() => {
            onClearFilters(EMPTY_FACET_FILTERS);
          }}
          className={actionClass(false)}
        >
          {t(locale, "today", "empty.noMatches.clearAll")}
        </button>
      }
    />
  );
}

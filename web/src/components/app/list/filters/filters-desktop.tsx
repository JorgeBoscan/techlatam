"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { TodayFacetFilters } from "../types";
import { FiltersContent } from "./filters-content";

/**
 * The always-visible desktop aside: `flex: 1 1 240px; max-width: 300px`, a 16 px column, an 18 / 700 heading.
 * `min-w-[266px]`: the source's salary `<input type=number>` has no width, so its natural width in the design's
 * font sets the aside's minimum, and the reference draws the aside 266 px wide at 1440. The fonts are not self-hosted
 * yet (v0-10), so the natural width here is smaller; the minimum keeps the layout (no wrapped "Only jobs whose
 * languages I have") until they are.
 */
export function FiltersDesktop({
  locale,
  filters,
  onChange,
}: {
  readonly locale: Locale;
  readonly filters: TodayFacetFilters;
  readonly onChange: (filters: TodayFacetFilters) => void;
}): ReactElement {
  return (
    <aside
      aria-label={t(locale, "today", "filters.heading")}
      className="flex max-w-[300px] min-w-[266px] flex-[1_1_240px] flex-col gap-4"
    >
      <h2 className="m-0 font-display text-lg leading-[1.2] font-bold tracking-[-0.01em] text-text">
        {t(locale, "today", "filters.heading")}
      </h2>
      <FiltersContent locale={locale} filters={filters} onChange={onChange} />
    </aside>
  );
}

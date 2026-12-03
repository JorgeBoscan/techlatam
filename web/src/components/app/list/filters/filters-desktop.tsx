"use client";

import type { ReactElement } from "react";

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { TodayFacetFilters } from "../types";
import { FiltersContent } from "./filters-content";

/** The always-visible desktop side panel (T072: "a side panel on desktop"). Hidden below `md`. */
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
    <aside aria-label={t(locale, "today", "filters.heading")} className="hidden w-64 shrink-0 md:block">
      <h2 className="pb-3 font-display text-lg font-semibold text-text">{t(locale, "today", "filters.heading")}</h2>
      <FiltersContent locale={locale} filters={filters} onChange={onChange} />
    </aside>
  );
}

"use client";

import type { ReactElement } from "react";

import { DialogClose, DialogContent, DialogRoot, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { activeFilterCount, type TodayFacetFilters } from "../types";
import { FiltersContent } from "./filters-content";

/**
 * The phone filters button and its full-screen dialog (T072: "behind a
 * Filters button on phones"). `DialogContent` is already full screen
 * below 640 px and focus-trapped with Radix's own focus restoration
 * (`dialog.tsx`'s own comment) — nothing extra to wire here. Hidden at
 * `md` and above, where `FiltersDesktop`'s panel takes over.
 */
export function FiltersMobile({
  locale,
  filters,
  onChange,
}: {
  readonly locale: Locale;
  readonly filters: TodayFacetFilters;
  readonly onChange: (filters: TodayFacetFilters) => void;
}): ReactElement {
  const count = activeFilterCount(filters);

  return (
    <DialogRoot>
      <DialogTrigger className="flex min-h-11 items-center gap-2 rounded-[8px] border border-border bg-surface px-3 text-sm font-medium text-text md:hidden">
        {count > 0 ? t(locale, "today", "filters.buttonWithCount", { count }) : t(locale, "today", "filters.button")}
      </DialogTrigger>
      <DialogContent aria-label={t(locale, "today", "filters.dialogLabel")}>
        <div className="flex items-center justify-between pb-4">
          <DialogTitle className="font-display text-lg font-semibold text-text">
            {t(locale, "today", "filters.heading")}
          </DialogTitle>
          <DialogClose className="min-h-11 min-w-11 text-text">×</DialogClose>
        </div>
        <FiltersContent locale={locale} filters={filters} onChange={onChange} />
        <DialogClose className="mt-4 min-h-11 rounded-[8px] bg-accent px-4 text-sm font-semibold text-inverse-text">
          {t(locale, "today", "filters.apply")}
        </DialogClose>
      </DialogContent>
    </DialogRoot>
  );
}

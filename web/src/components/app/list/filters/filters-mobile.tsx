"use client";

import type { ReactElement } from "react";

import {
  DialogClose,
  DialogCloseButton,
  DialogContent,
  DialogHeader,
  DialogRoot,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { activeFilterCount, type TodayFacetFilters } from "../types";
import { FiltersContent } from "./filters-content";

/**
 * The phone's "Filters (N)" button (Today.dc.html: 44 px, radius 10, a 16 px sliders icon) and the full-screen dialog
 * it opens. The render draws the button only; the dialog is built from the same dialog and filter parts, with 44 px rows.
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
      <DialogTrigger className="inline-flex h-11 cursor-pointer items-center gap-2 rounded-[10px] border border-border bg-surface px-3.5 text-sm font-medium text-text">
        <svg
          aria-hidden="true"
          width="16"
          height="16"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth={2}
          strokeLinecap="round"
        >
          <path d="M4 6h16M7 12h10M10 18h4" />
        </svg>
        {count > 0 ? t(locale, "today", "filters.buttonWithCount", { count }) : t(locale, "today", "filters.button")}
      </DialogTrigger>
      <DialogContent aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>{t(locale, "today", "filters.heading")}</DialogTitle>
          <DialogCloseButton label={t(locale, "today", "filters.closeLabel")} />
        </DialogHeader>
        <div className="flex flex-col gap-4">
          <FiltersContent locale={locale} filters={filters} onChange={onChange} compact={false} />
        </div>
        <DialogClose className="inline-flex min-h-12 cursor-pointer items-center justify-center rounded-xl border border-accent bg-accent px-5 text-[15px] font-semibold whitespace-nowrap text-on-accent">
          {t(locale, "today", "filters.apply")}
        </DialogClose>
      </DialogContent>
    </DialogRoot>
  );
}

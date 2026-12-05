import type { ReactElement, ReactNode } from "react";

import type { Locale } from "@/i18n/locales";
import type { JobListMeta } from "@/lib/queries/jobs";

import { FiltersDesktop } from "./filters/filters-desktop";
import { FiltersMobile } from "./filters/filters-mobile";
import { SortSelect } from "./sort-select";
import { TabsNav, TabsPanel, TodayTabs } from "./tabs-nav";
import { TodaySummary } from "./today-summary";
import type { TodayFacetFilters, TodaySort, TodayState, TodayTab } from "./types";

export interface TodayLayoutProps {
  readonly locale: Locale;
  readonly heading: string;
  readonly state: TodayState;
  readonly setTab: (tab: TodayTab) => void;
  readonly setSort: (sort: TodaySort) => void;
  readonly setFilters: (filters: TodayFacetFilters) => void;
  readonly body: ReactNode;
  /** From the list response: the tab counts and the summary line (desktop only, as drawn). */
  readonly meta: JobListMeta;
}

/**
 * Phone and desktop are two trees, as in Today.dc.html (`tl-only-p` and `tl-only-d` mains), and only one is mounted
 * (`use-is-phone.ts`). Phone: h1 28, the segmented tabs, the Filters button and Sort, then the list.
 */
export function PhoneLayout({
  locale,
  heading,
  state,
  setTab,
  setSort,
  setFilters,
  body,
}: TodayLayoutProps): ReactElement {
  return (
    <div className="mx-auto flex w-full max-w-[1200px] flex-col gap-3.5 p-4">
      <h1 className="m-0 font-display text-[28px] leading-[1.1] font-bold tracking-[-0.02em] text-text">{heading}</h1>
      <TodayTabs tab={state.tab} onChange={setTab} className="flex flex-col gap-3.5">
        <TabsNav locale={locale} phone tab={state.tab} />
        <div className="flex items-center gap-2">
          <FiltersMobile locale={locale} filters={state.filters} onChange={setFilters} />
          <SortSelect locale={locale} sort={state.sort} onChange={setSort} hideLabel />
        </div>
        <TabsPanel tab={state.tab}>{body}</TabsPanel>
      </TodayTabs>
    </div>
  );
}

/** Desktop: a wrap row with gap 32, the filters aside beside the results (h1 34, Sort, the pill tabs, the list). */
export function DesktopLayout({
  locale,
  heading,
  state,
  setTab,
  setSort,
  setFilters,
  body,
  meta,
}: TodayLayoutProps): ReactElement {
  return (
    <div className="mx-auto w-full max-w-[1200px] px-6 py-8">
      <div className="flex flex-wrap items-start gap-8">
        <FiltersDesktop locale={locale} filters={state.filters} onChange={setFilters} />
        <TodayTabs tab={state.tab} onChange={setTab} className="flex min-w-0 flex-[999_1_560px] flex-col gap-4">
          <div className="flex flex-wrap items-end justify-between gap-3">
            <div className="flex flex-col gap-1.5">
              <h1 className="m-0 font-display text-[34px] leading-[1.1] font-bold tracking-[-0.02em] text-text">
                {heading}
              </h1>
              <TodaySummary locale={locale} meta={meta} />
            </div>
            <SortSelect locale={locale} sort={state.sort} onChange={setSort} />
          </div>
          <TabsNav locale={locale} phone={false} tab={state.tab} counts={meta.counts} />
          <TabsPanel tab={state.tab}>{body}</TabsPanel>
        </TodayTabs>
      </div>
    </div>
  );
}

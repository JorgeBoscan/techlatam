import type { ReactElement, ReactNode } from "react";

import { DIALOG_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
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
  /** From the list response: the tab counts and the summary line (short on the phone, as drawn). */
  readonly meta: JobListMeta;
  /** The "See this month's AI ranking" link (Today.dc.html:57-58): drawn with a populated list, never on an empty state. */
  readonly aiLink?: boolean;
}

/** The entry to the monthly AI run: right of the tabs on desktop, centred under the list on the phone. */
function AiRankingLink({ locale, className }: { readonly locale: Locale; readonly className: string }): ReactElement {
  return (
    <a href={`${localePath(locale)}/ai-run`} className={`${className} text-sm font-semibold text-accent-text`}>
      {t(locale, "ai-run", "entry.today")}
    </a>
  );
}

/**
 * Phone and desktop are two trees, as in Today.dc.html (`tl-only-p` and `tl-only-d` mains), and only one is mounted
 * (`use-is-phone.ts`). Phone: h1 28 and the short summary line
 * (13 px, gap 4) with the compact "+ Add job" link at its right (44 px high; drawn 40, the touch-target rule), the
 * segmented tabs, the Filters button and Sort, then the list.
 */
export function PhoneLayout({
  locale,
  heading,
  state,
  setTab,
  setSort,
  setFilters,
  body,
  meta,
  aiLink,
}: TodayLayoutProps): ReactElement {
  return (
    <div className="mx-auto flex w-full max-w-[1200px] flex-col gap-3.5 p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="m-0 font-display text-[28px] leading-[1.1] font-bold tracking-[-0.02em] text-text">
            {heading}
          </h1>
          <TodaySummary locale={locale} meta={meta} phone />
        </div>
        <a
          href={`${localePath(locale)}/add-job?from=today`}
          aria-label={t(locale, "add-job", "entry.phoneLabel")}
          className="inline-flex h-11 flex-none items-center gap-1.5 rounded-[10px] border border-border bg-surface px-3 text-sm font-semibold whitespace-nowrap text-text no-underline"
        >
          {t(locale, "add-job", "entry.phone")}
        </a>
      </div>
      <TodayTabs tab={state.tab} onChange={setTab} className="flex flex-col gap-3.5">
        <TabsNav locale={locale} phone tab={state.tab} />
        <div className="flex items-center gap-2">
          <FiltersMobile locale={locale} filters={state.filters} onChange={setFilters} />
          <SortSelect locale={locale} sort={state.sort} onChange={setSort} hideLabel />
        </div>
        <TabsPanel tab={state.tab}>{body}</TabsPanel>
        {aiLink && <AiRankingLink locale={locale} className="flex min-h-11 items-center justify-center py-2" />}
      </TodayTabs>
    </div>
  );
}

/**
 * Desktop: a wrap row with gap 32, the filters aside beside the results (h1 34, Sort, the pill tabs, the list). At
 * 1440 px the render's header row wraps: Sort and "+ Add a job from anywhere" (F18) do not fit beside the title, so
 * they sit on their own line under the summary, at the left, 12 px under it (the row's gap); the header stacks them
 * there explicitly. The button is the dialog-sized secondary (radius 12, 13/20 padding, 15 px 600, 48 px).
 */
export function DesktopLayout({
  locale,
  heading,
  state,
  setTab,
  setSort,
  setFilters,
  body,
  meta,
  aiLink,
}: TodayLayoutProps): ReactElement {
  return (
    <div className="mx-auto w-full max-w-[1200px] px-6 py-8">
      <div className="flex flex-wrap items-start gap-8">
        <FiltersDesktop locale={locale} filters={state.filters} onChange={setFilters} />
        <TodayTabs tab={state.tab} onChange={setTab} className="flex min-w-0 flex-[999_1_560px] flex-col gap-4">
          <div className="flex flex-col items-start gap-3">
            <div className="flex flex-col gap-1.5">
              <h1 className="m-0 font-display text-[34px] leading-[1.1] font-bold tracking-[-0.02em] text-text">
                {heading}
              </h1>
              <TodaySummary locale={locale} meta={meta} />
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <SortSelect locale={locale} sort={state.sort} onChange={setSort} />
              <a
                href={`${localePath(locale)}/add-job?from=today`}
                className={`${DIALOG_SECONDARY_BUTTON} no-underline`}
              >
                {t(locale, "add-job", "entry.desktop")}
              </a>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <TabsNav locale={locale} phone={false} tab={state.tab} counts={meta.counts} />
            {aiLink && <AiRankingLink locale={locale} className="ml-auto inline-flex min-h-11 items-center" />}
          </div>
          <TabsPanel tab={state.tab}>{body}</TabsPanel>
        </TodayTabs>
      </div>
    </div>
  );
}

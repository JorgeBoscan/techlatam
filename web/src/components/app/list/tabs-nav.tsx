"use client";

import type { ReactElement, ReactNode } from "react";

import { TabsContent, TabsList, TabsRoot, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import type { TodayTab } from "./types";

const TABS: readonly TodayTab[] = ["new", "saved", "all"];

/**
 * F9's three tabs (FR-032) on WP03's `Tabs`, so arrow keys and the announced selection come with it. The root wraps
 * both the tab strip (`TabsNav`) and the list's panel (`TabsPanel`), so the active tab's `aria-controls` names the
 * real `role="tabpanel"`; the inactive tabs carry none, as no panel is mounted for them. One list sits in the panel, driven by the active tab: a tab switch changes the query filters
 * rather than mounting three panels.
 */
export function TodayTabs({
  tab,
  onChange,
  className,
  children,
}: {
  readonly tab: TodayTab;
  readonly onChange: (tab: TodayTab) => void;
  readonly className?: string;
  readonly children: ReactNode;
}): ReactElement {
  return (
    <TabsRoot
      value={tab}
      className={className}
      onValueChange={(value) => {
        onChange(value as TodayTab);
      }}
    >
      {children}
    </TabsRoot>
  );
}

/** The panel the active tab controls. `pt-0!`: the design has no gap between the list and what is above it. */
export function TabsPanel({ tab, children }: { readonly tab: TodayTab; readonly children: ReactNode }): ReactElement {
  return (
    <TabsContent value={tab} className="pt-0!">
      {children}
    </TabsContent>
  );
}

/**
 * The tab strip. Desktop: the round pills (Today.dc.html: active = `ink` fill, `bg` text). Phone: the three-column
 * segmented group (`panel`, radius 12, active = `surface` with a 1 px shadow).
 *
 * The desktop render shows a count on New and Saved ("New ([N])"), from the list response's `counts`; All matches and
 * the phone's tabs carry none. Without `counts` no number is drawn.
 */
export function TabsNav({
  locale,
  phone,
  tab,
  counts,
}: {
  readonly locale: Locale;
  readonly phone: boolean;
  readonly tab: TodayTab;
  readonly counts?: { readonly new: number; readonly saved: number } | undefined;
}): ReactElement {
  return (
    <TabsList
      aria-label={t(locale, "today", "tabs.label")}
      variant={phone ? "segmentedFill" : "pills"}
      className={phone ? "grid! grid-cols-3" : undefined}
    >
      {TABS.map((value) => (
        <TabsTrigger
          key={value}
          value={value}
          // Only the active panel is mounted, so an inactive tab must not point at one (undefined overrides Radix's).
          {...(value === tab ? {} : { "aria-controls": undefined })}
          className={phone ? "min-h-12! flex-col! px-0.5! py-1! text-xs!" : "font-semibold"}
        >
          {t(locale, "today", phone && value === "all" ? "tabs.allShort" : `tabs.${value}`)}
          {!phone &&
            value !== "all" &&
            counts &&
            ` (${formatNumber(locale, value === "new" ? counts.new : counts.saved)})`}
        </TabsTrigger>
      ))}
    </TabsList>
  );
}

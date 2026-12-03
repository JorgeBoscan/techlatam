"use client";

import type { ReactElement } from "react";

import { TabsList, TabsRoot, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { TodayTab } from "./types";

/**
 * F9's three tabs (FR-032), on WP05's `Tabs` primitive so arrow-key
 * navigation and the announced selection come for free (T071). Only the
 * trigger strip is rendered here — there is one list underneath, driven
 * by whichever tab is active, not three parallel `TabsContent` panels —
 * so switching tabs changes `JobList`'s query filters (and so its
 * `keys.jobs.list` key) rather than mounting/unmounting three lists.
 */
export function TabsNav({
  locale,
  tab,
  onChange,
}: {
  readonly locale: Locale;
  readonly tab: TodayTab;
  readonly onChange: (tab: TodayTab) => void;
}): ReactElement {
  return (
    <TabsRoot
      value={tab}
      onValueChange={(value) => {
        onChange(value as TodayTab);
      }}
    >
      <TabsList aria-label={t(locale, "today", "tabs.label")}>
        <TabsTrigger value="new">{t(locale, "today", "tabs.new")}</TabsTrigger>
        <TabsTrigger value="saved">{t(locale, "today", "tabs.saved")}</TabsTrigger>
        <TabsTrigger value="all">{t(locale, "today", "tabs.all")}</TabsTrigger>
      </TabsList>
    </TabsRoot>
  );
}

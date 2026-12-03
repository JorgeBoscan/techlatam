import type { ReactElement } from "react";

import { TabsList, TabsRoot, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { ApplicationsView } from "./types";

/**
 * F9's List/Board switch (T085): "a clearly labelled control... at the
 * top of the page", desktop only. Built on Radix's `Tabs` (the same
 * primitive Today's `TabsNav` already uses for New/Saved/All) so the
 * current view is announced via `aria-selected` and the whole thing is
 * keyboard-operable for free — arrow keys move between the two options,
 * no separate handling needed here.
 */
export function ApplicationsViewSwitch({
  locale,
  view,
  onChange,
}: {
  readonly locale: Locale;
  readonly view: ApplicationsView;
  readonly onChange: (view: ApplicationsView) => void;
}): ReactElement {
  return (
    <TabsRoot
      value={view}
      onValueChange={(value) => {
        onChange(value as ApplicationsView);
      }}
    >
      <TabsList aria-label={t(locale, "applications", "view.label")}>
        <TabsTrigger value="board">{t(locale, "applications", "view.board")}</TabsTrigger>
        <TabsTrigger value="list">{t(locale, "applications", "view.list")}</TabsTrigger>
      </TabsList>
    </TabsRoot>
  );
}

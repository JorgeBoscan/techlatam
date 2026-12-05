import type { ReactElement } from "react";

import { TabsList, TabsRoot, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import type { ApplicationsView } from "./types";

const ICON_PROPS = {
  "aria-hidden": true,
  width: 16,
  height: 16,
  viewBox: "0 0 24 24",
  fill: "none",
  stroke: "currentColor",
  strokeWidth: 2,
  strokeLinecap: "round",
} as const;

/**
 * The page head (Applications.dc.html): the h1 (34 px, 30 px on phones), the one-line description, and the List/Board
 * switch (F9, T085) at the right, wrapping under the text on a phone. The switch shows on phones too, as the design
 * draws it; there both views are the same grouped list (the board is desktop only, `use-applications-view.ts`).
 * Built on Radix's `Tabs` (the same primitive Today's `TabsNav` uses), so the current view is `aria-selected` and the
 * arrow keys move between the options. There is no tab panel (the view below the toolbar is not inside the tab list's
 * root), so the triggers drop Radix's `aria-controls`, which would point at an element that does not exist
 * (Lighthouse `aria-valid-attr-value`).
 */
export function ApplicationsHeader({
  locale,
  view,
  onViewChange,
}: {
  readonly locale: Locale;
  readonly view: ApplicationsView;
  readonly onViewChange: (view: ApplicationsView) => void;
}): ReactElement {
  return (
    <div className="flex flex-wrap items-end justify-between gap-3">
      <div className="flex flex-col gap-1.5">
        <h1 className="m-0 font-display text-[34px] leading-[1.1] font-bold tracking-[-0.02em] text-text max-[640px]:text-[30px]">
          {t(locale, "applications", "heading")}
        </h1>
        <p className="m-0 text-[14px] leading-[1.6] text-muted">{t(locale, "applications", "subtitle")}</p>
      </div>
      <TabsRoot
        value={view}
        onValueChange={(value) => {
          onViewChange(value as ApplicationsView);
        }}
      >
        <TabsList variant="segmented" aria-label={t(locale, "applications", "view.label")}>
          <TabsTrigger value="list" aria-controls={undefined}>
            <svg {...ICON_PROPS} className="mr-1.5">
              <path d="M4 6h16M4 12h16M4 18h16" />
            </svg>
            {t(locale, "applications", "view.list")}
          </TabsTrigger>
          <TabsTrigger value="board" aria-controls={undefined}>
            <svg {...ICON_PROPS} className="mr-1.5">
              <rect x="3" y="4" width="5" height="16" rx="1.5" />
              <rect x="10" y="4" width="5" height="11" rx="1.5" />
              <rect x="17" y="4" width="4" height="7" rx="1.5" />
            </svg>
            {t(locale, "applications", "view.board")}
          </TabsTrigger>
        </TabsList>
      </TabsRoot>
    </div>
  );
}

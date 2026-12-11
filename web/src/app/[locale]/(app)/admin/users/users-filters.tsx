"use client";

import type { ReactElement } from "react";

import { PAGE_PRIMARY_BUTTON, PAGE_SECONDARY_BUTTON } from "@/components/ui/button-classes";
import { t } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";
import type { UserTab } from "@/lib/queries/admin";

/** The render's tabs, All first; Banned (new) follows Paused. */
const TABS: readonly UserTab[] = ["all", "active", "waitlist", "paused", "banned"];

/** AdminUsers.dc.html: the tabs are buttons, the current one the filled accent button, the others the surface one. */
export function Tabs({
  locale,
  current,
  waitlistCount,
  onPick,
}: {
  readonly locale: Locale;
  readonly current: UserTab;
  readonly waitlistCount: number | undefined;
  readonly onPick: (tab: UserTab) => void;
}): ReactElement {
  return (
    <div role="group" aria-label={t(locale, "admin", "users.tabsLabel")} className="flex flex-wrap gap-2">
      {TABS.map((tab) => {
        const label = t(locale, "admin", `users.tabs.${tab}`);
        const withCount = tab === "waitlist" && waitlistCount !== undefined;
        return (
          <button
            key={tab}
            type="button"
            aria-pressed={tab === current}
            onClick={() => {
              onPick(tab);
            }}
            className={tab === current ? PAGE_PRIMARY_BUTTON : PAGE_SECONDARY_BUTTON}
          >
            {withCount
              ? t(locale, "admin", "users.tabWithCount", { label, count: formatNumber(locale, waitlistCount) })
              : label}
          </button>
        );
      })}
    </div>
  );
}

/**
 * AdminUsers.dc.html's tab buttons again, for the one filter that is not a status: accounts created today (UTC), which
 * the overview's sign-up burst warning links to (`?created=today`). A toggle: pressed is the filled accent button.
 */
export function CreatedTodayFilter({
  locale,
  on,
  onToggle,
}: {
  readonly locale: Locale;
  readonly on: boolean;
  readonly onToggle: () => void;
}): ReactElement {
  return (
    <div role="group" aria-label={t(locale, "admin", "users.filtersLabel")} className="flex flex-wrap gap-2">
      <button
        type="button"
        aria-pressed={on}
        onClick={onToggle}
        className={on ? PAGE_PRIMARY_BUTTON : PAGE_SECONDARY_BUTTON}
      >
        {t(locale, "admin", "users.createdToday")}
      </button>
    </div>
  );
}

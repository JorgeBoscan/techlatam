"use client";

import { usePathname } from "next/navigation";

import { ApplicationsTabIcon, ConnectTabIcon, ProfileTabIcon, TodayTabIcon } from "@/components/shell/icons";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { isNavActive, tabBarItems } from "./nav-items";

const TAB_ICONS: Record<string, React.ReactElement> = {
  today: <TodayTabIcon />,
  applications: <ApplicationsTabIcon />,
  profile: <ProfileTabIcon />,
  connectAi: <ConnectTabIcon />,
};

const TAB_CLASS = "flex min-h-14 min-w-0 flex-[1_1_0] flex-col items-center gap-1 px-1 pt-2.5 pb-3 text-xs";

/**
 * The phone bottom tab bar (docs/design/pages/Today.dc.html): sticky at the
 * bottom, `surface`, a `line` top border, four equal tabs (Today, Applications,
 * Profile, Connect AI), each an icon above a 12 px label, at least 56 px
 * high. The tab of the current route is 700 `accentText`, the others 500
 * `muted`. No Menu tab: the header's Menu button opens the drawer (maintainer design decision, 2026-12-10,
 * docs/DECISIONS.md); on settings and admin no tab is current. Hidden above 640 px, where the header's links
 * take over: one breakpoint, not two that could drift apart. Sits above the
 * safe-area inset on devices that have one.
 */
export function BottomTabBar({ locale }: { readonly locale: Locale }): React.ReactElement {
  const pathname = usePathname();

  return (
    <nav
      aria-label={t(locale, "account", "nav.tabBarLabel")}
      className="sticky bottom-0 z-50 flex border-t border-border bg-surface pb-[env(safe-area-inset-bottom)] min-[641px]:hidden"
    >
      {tabBarItems(locale).map((item) => {
        const isActive = isNavActive(pathname, locale, item);
        return (
          <a
            key={item.key}
            href={item.href}
            aria-current={isActive ? "page" : undefined}
            className={cn(TAB_CLASS, isActive ? "font-bold text-accent-text" : "font-medium text-muted")}
          >
            {TAB_ICONS[item.key]}
            {item.label}
          </a>
        );
      })}
    </nav>
  );
}

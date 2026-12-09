"use client";

import { usePathname } from "next/navigation";

import { nameWithVisibleText } from "@/components/shell/accessible-name";
import { ApplicationsTabIcon, ConnectTabIcon, MenuIcon, ProfileTabIcon, TodayTabIcon } from "@/components/shell/icons";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { isNavActive, tabBarItems } from "./nav-items";

const TAB_ICONS: Record<string, React.ReactElement> = {
  today: <TodayTabIcon />,
  applications: <ApplicationsTabIcon />,
  profile: <ProfileTabIcon />,
  connectAi: <ConnectTabIcon />,
  menu: <MenuIcon size={22} />,
};

const TAB_CLASS = "flex min-h-14 min-w-0 flex-[1_1_0] flex-col items-center gap-1 px-1 pt-2.5 pb-3 text-xs";

/**
 * The phone bottom tab bar (docs/design/pages/Today.dc.html): sticky at the
 * bottom, `surface`, a `line` top border, five equal tabs (Today, Applications,
 * Profile, Connect AI, Menu), each an icon above a 12 px label, at least 56 px
 * high. The tab of the current route is 700 `accentText`, the others 500
 * `muted`; Menu opens the drawer, and is the current tab on the pages it leads to (settings, admin). Hidden above 640 px, where the header's links
 * take over: one breakpoint, not two that could drift apart. Sits above the
 * safe-area inset on devices that have one.
 */
export function BottomTabBar({
  locale,
  menuOpen,
  onOpenMenu,
}: {
  readonly locale: Locale;
  readonly menuOpen: boolean;
  readonly onOpenMenu: () => void;
}): React.ReactElement {
  const pathname = usePathname();
  const items = tabBarItems(locale);

  return (
    <nav
      aria-label={t(locale, "account", "nav.tabBarLabel")}
      className="sticky bottom-0 z-50 flex border-t border-border bg-surface pb-[env(safe-area-inset-bottom)] min-[641px]:hidden"
    >
      {items.map((item) => {
        const icon = TAB_ICONS[item.key];
        const isActive = isNavActive(pathname, locale, item);
        const tone = isActive ? "font-bold text-accent-text" : "font-medium text-muted";
        if (item.href === undefined) {
          return (
            <button
              key={item.key}
              type="button"
              onClick={onOpenMenu}
              aria-haspopup="dialog"
              aria-expanded={menuOpen}
              aria-current={isActive ? "page" : undefined}
              aria-label={nameWithVisibleText(item.label, t(locale, "nav", "header.openMenu"))}
              className={cn(TAB_CLASS, tone)}
            >
              {icon}
              {item.label}
            </button>
          );
        }
        return (
          <a
            key={item.key}
            href={item.href}
            aria-current={isActive ? "page" : undefined}
            className={cn(TAB_CLASS, tone)}
          >
            {icon}
            {item.label}
          </a>
        );
      })}
    </nav>
  );
}

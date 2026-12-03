"use client";

import { usePathname } from "next/navigation";

import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

import { tabBarItems } from "./nav-items";

/**
 * The phone bottom tab bar (F9, T061): five items, in order — Today,
 * Applications, Profile, Connect AI, Menu — fixed to the bottom, above
 * the safe-area inset on devices that have one (`env(safe-area-inset-bottom)`,
 * so the bar sits above the home indicator rather than under it). Hidden
 * at `md` and above, where `AppHeader`'s links take over — one shared
 * breakpoint, not two independent ones that could drift apart.
 *
 * Touch targets: `min-h-14` (56 px) is comfortably over the 44 px
 * minimum on its own; at 360 px width, five `flex-1` items divide to
 * ~72 px each — tight, but still well over 44 px in both dimensions
 * (T061 edge case: "check the maths").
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
      className="fixed inset-x-0 bottom-0 z-40 flex border-t border-border bg-bg pb-[env(safe-area-inset-bottom)] md:hidden"
    >
      {items.map((item) => {
        if (item.href === undefined) {
          // The fifth item ("Menu") opens the panel instead of navigating
          // (nav-items.ts's TabBarItem comment).
          return (
            <button
              key={item.key}
              type="button"
              onClick={onOpenMenu}
              aria-haspopup="dialog"
              aria-expanded={menuOpen}
              className="flex min-h-14 flex-1 flex-col items-center justify-center text-xs font-medium text-muted"
            >
              {item.label}
            </button>
          );
        }
        const isActive = pathname.startsWith(item.href);
        return (
          <a
            key={item.key}
            href={item.href}
            aria-current={isActive ? "page" : undefined}
            className={cn(
              "flex min-h-14 flex-1 flex-col items-center justify-center text-xs font-medium",
              isActive ? "text-accent-text" : "text-muted",
            )}
          >
            {item.label}
          </a>
        );
      })}
    </nav>
  );
}

"use client";

import { usePathname } from "next/navigation";

import { MenuIcon } from "@/components/shell/icons";
import { LocaleMenu } from "@/components/shell/locale-menu";
import { ThemeKeeper, ThemeToggle } from "@/components/shell/theme-toggle";
import { Wordmark } from "@/components/shell/wordmark";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";

import { AccountMenu } from "./account-menu";
import { isNavActive, navItems } from "./nav-items";

/**
 * The signed-in header (docs/design/pages/Today.dc.html). Desktop: the logo, the
 * four nav links (the current one 600 ink with a 2 px `accent` underline), then
 * the language button, the theme toggle and the avatar. At 640 px and below it
 * is the phone bar: the logo, the theme toggle and a menu button that opens the
 * drawer (`MobileMenuPanel`); `BottomTabBar` is the phone's navigation.
 */
export function AppHeader({
  locale,
  menuOpen,
  onToggleMenu,
  barClassName,
  className,
}: {
  readonly locale: Locale;
  readonly menuOpen: boolean;
  readonly onToggleMenu: () => void;
  /**
   * The bar's vertical padding, 12 px by default. A public page passes the public header's vertical padding (14 px where it has it,
   * NotFound.dc.html and Main.dc.html, against Today.dc.html's 12 px), so the page does not move when this header
   * replaces the public one.
   */
  readonly barClassName?: string;
  /** Added to the `<header>` (a public page's `tl-when-in`, v1-27: shown only when the browser holds a session). */
  readonly className?: string;
}): React.ReactElement {
  const pathname = usePathname();
  const items = navItems(locale);

  return (
    <header className={cn("sticky top-[var(--tl-banner-h,0px)] z-50 border-b border-border bg-bg", className)}>
      <ThemeKeeper />
      <div
        className={cn(
          "mx-auto box-content flex max-w-[1200px] items-center justify-between gap-2 px-4 min-[641px]:flex-wrap min-[641px]:gap-4 min-[641px]:px-6",
          barClassName ?? "py-3",
        )}
      >
        <Wordmark href={localePath(locale)} label={t(locale, "nav", "home")} />

        <nav
          aria-label={t(locale, "account", "nav.mainLabel")}
          className="hidden items-center gap-6 text-[15px] min-[641px]:flex"
        >
          {items.map((item) => {
            const active = isNavActive(pathname, locale, item);
            return (
              // The link is a 44 px target; the underline hangs on an inner
              // span so it sits where the design draws it (8 px padding).
              <a
                key={item.key}
                href={item.href}
                aria-current={active ? "page" : undefined}
                className="inline-flex min-h-11 min-w-11 items-center"
              >
                <span
                  className={cn(
                    "border-b-2 py-2",
                    active ? "border-accent font-semibold text-text" : "border-transparent font-medium text-muted",
                  )}
                >
                  {item.label}
                </span>
              </a>
            );
          })}
        </nav>

        <div className="flex items-center gap-2">
          <div className="tl-needs-js hidden min-[641px]:block">
            <LocaleMenu locale={locale} />
          </div>
          <ThemeToggle locale={locale} />
          <div className="hidden min-[641px]:block">
            <AccountMenu locale={locale} />
          </div>
          <button
            type="button"
            onClick={onToggleMenu}
            aria-haspopup="dialog"
            aria-expanded={menuOpen}
            aria-label={t(locale, "nav", "header.openMenu")}
            className="tl-needs-js flex h-11 w-11 flex-none items-center justify-center rounded-[10px] border border-border bg-surface text-text min-[641px]:hidden"
          >
            <MenuIcon />
          </button>
        </div>
      </div>
    </header>
  );
}

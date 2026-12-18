import { MenuIcon } from "@/components/shell/icons";
import { LocaleMenu } from "@/components/shell/locale-menu";
import { ThemeToggle } from "@/components/shell/theme-toggle";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

import type { NavItem } from "./header-nav";

/**
 * The header's nav with JavaScript off, phone widths only: the menu button that holds these links does nothing without
 * JavaScript, so the same links (the menu's own items and hrefs) sit in the `<noscript>` row. Styled like the footer's
 * links; at the bar's wide widths the bar itself has them.
 */
export function NavFallbackLinks({
  locale,
  items,
  phoneOnly,
}: {
  readonly locale: Locale;
  readonly items: readonly NavItem[];
  readonly phoneOnly: string;
}): React.ReactElement {
  return (
    <nav
      aria-label={t(locale, "nav", "header.menuLabel")}
      className={cn("flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-text", phoneOnly)}
    >
      {items.map((item) => (
        <a key={item.key} href={item.href} className="inline-flex min-h-11 items-center">
          {t(locale, "nav", `header.${item.labelKey}`)}
        </a>
      ))}
    </nav>
  );
}

/**
 * Where the bar turns into the phone bar. Every page switches at 640 px
 * (the design's `tl-only-d` / `tl-only-p` rule); the landing's header
 * (`Main.dc.html`) is its own markup and switches at 820 px.
 */
export const BAR = {
  page: { wide: "hidden min-[641px]:block", nav: "hidden min-[641px]:flex", phoneOnly: "min-[641px]:hidden" },
  landing: { wide: "hidden min-[821px]:block", nav: "hidden min-[821px]:flex", phoneOnly: "min-[821px]:hidden" },
} as const;

/**
 * The bar's right side: the language button (desktop), the theme toggle, Sign
 * in, and the menu button (phone). A signed-in visitor gets the app header instead (SiteChrome). The design's Sign in is 40 px high and is
 * built at 44 (maintainer decision 2026-12-04: buttons are at least 44 px).
 */
export function HeaderActions({
  locale,
  landing,
  menuOpen,
  onOpenMenu,
}: {
  readonly locale: Locale;
  readonly landing: boolean;
  readonly menuOpen: boolean;
  readonly onOpenMenu: () => void;
}): React.ReactElement {
  const bar = landing ? BAR.landing : BAR.page;
  return (
    // gap-1.5 up to 360 px: Spanish "Iniciar sesión" makes the right-hand group 0.9 px too wide for a 360 px phone
    // (scrollWidth 361); 4 px less gap fits it. 361 px and wider, the design's 8 px gap.
    <div className="flex items-center gap-1.5 min-[361px]:gap-2">
      {/* The button prerenders as it hydrates (LocaleMenu reads the query only on a click), so the bar is laid out once.
          With JavaScript off the button takes no space (`tl-needs-js-collapse`, v1-29: Sign in sits flush at the bar's end; with
          scripts on the box is there as before) and the footer's <noscript> carries the plain language links (v1-30, NFR-010). On a phone the language
          control lives in the menu, as in the design. */}
      <div className={cn(bar.wide, "tl-needs-js tl-needs-js-collapse")}>
        <LocaleMenu locale={locale} />
      </div>
      <ThemeToggle locale={locale} />
      <a
        href={`${localePath(locale)}/sign-in`}
        className={cn(
          "inline-flex min-h-11 items-center justify-center rounded-[8px] bg-accent text-sm font-semibold whitespace-nowrap text-on-accent",
          landing ? "px-4 py-2.5" : "border border-accent px-3.5 py-[9px]",
        )}
      >
        {t(locale, "nav", "header.signIn")}
      </a>
      <button
        type="button"
        onClick={onOpenMenu}
        aria-label={t(locale, "nav", "header.openMenu")}
        aria-expanded={menuOpen}
        {...(!landing && { "aria-haspopup": "dialog" as const })}
        className={cn(
          "tl-needs-js tl-needs-js-collapse flex h-11 w-11 flex-none items-center justify-center rounded-[10px] border border-border bg-surface text-text",
          bar.phoneOnly,
        )}
      >
        <MenuIcon />
      </button>
    </div>
  );
}

import { usePathname } from "next/navigation";

import { MenuIcon } from "@/components/shell/icons";
import { LocaleMenu, mapPathForLocale } from "@/components/shell/locale-menu";
import { ThemeToggle } from "@/components/shell/theme-toggle";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localeNativeName, localePath, SUPPORTED_LOCALES } from "@/i18n/locales";

import type { NavItem } from "./header-nav";

/**
 * The language control with JavaScript off (the header puts it in a `<noscript>`, at every width): plain links to the
 * same page in each locale. With JavaScript on, `LocaleMenu` is the control and these links are not rendered at all, so
 * nothing about the bar's layout depends on them. `usePathname` resolves at build time for a static export page, so
 * `mapPathForLocale` (exported from `locale-menu.tsx` for exactly this) produces real per-locale URLs.
 */
export function LocaleFallbackLinks({ locale }: { readonly locale: Locale }): React.ReactElement {
  const pathname = usePathname();
  return (
    <nav
      aria-label={t(locale, "common", "localeMenu.label")}
      className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-text"
    >
      {SUPPORTED_LOCALES.map((candidate) => (
        // `min-h-11` is NFR-003's 44 px touch target; the row wraps rather
        // than widening the header past 360 px now that it renders on phones.
        <a
          key={candidate}
          href={mapPathForLocale(pathname, candidate)}
          aria-current={candidate === locale ? "true" : undefined}
          className="inline-flex min-h-11 items-center"
        >
          {localeNativeName(candidate)}
        </a>
      ))}
    </nav>
  );
}

/**
 * The header's nav with JavaScript off, phone widths only: the menu button that holds these links does nothing without
 * JavaScript, so the same links (the menu's own items and hrefs) sit in the `<noscript>` row. Styled like the language
 * links above; at the bar's wide widths the bar itself has them.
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
  pending = false,
}: {
  readonly locale: Locale;
  readonly landing: boolean;
  readonly menuOpen: boolean;
  readonly onOpenMenu: () => void;
  /** Hidden but keeping their room while a stored session is read (SiteChrome). */
  readonly pending?: boolean;
}): React.ReactElement {
  const bar = landing ? BAR.landing : BAR.page;
  return (
    // gap-1.5 up to 360 px: Spanish "Iniciar sesión" makes the right-hand group 0.9 px too wide for a 360 px phone
    // (scrollWidth 361); 4 px less gap fits it. 361 px and wider, the design's 8 px gap.
    <div className={cn("flex items-center gap-1.5 min-[361px]:gap-2", pending && "invisible")} aria-hidden={pending}>
      {/* The button prerenders as it hydrates (LocaleMenu reads the query only on a click), so the bar is laid out once.
          With JavaScript off the button is hidden (visibility keeps its box, so the bar is the same) and the header's
          <noscript> carries the plain links (NFR-010). On a phone the language
          control lives in the menu, as in the design. */}
      <div className={cn(bar.wide, "tl-needs-js")}>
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
          "tl-needs-js flex h-11 w-11 flex-none items-center justify-center rounded-[10px] border border-border bg-surface text-text",
          bar.phoneOnly,
        )}
      >
        <MenuIcon />
      </button>
    </div>
  );
}

import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";

export interface NavItem {
  key: string;
  href: string;
  labelKey: "howItWorks" | "countries" | "connectAi" | "faq";
}

/**
 * One list of nav items, rendered on every public page (F9: "same items
 * and wording on every public page"). A per-page copy is how wording
 * drifts — see web/e2e/specs/public-shell.spec.ts (T036), which asserts
 * this set is identical across pages.
 *
 * "How it works", "Connect your AI" and "FAQ" are landing-page sections,
 * not separate routes (there is no standalone page for them in
 * docs/design/README.md's page table), so their href always targets the
 * landing's anchor — `/{locale}#id` — even from another public page;
 * following it there is an ordinary cross-page navigation, which works
 * with JavaScript disabled (NFR-010). "Countries" and "Sign in" are real
 * routes built by WP08/the sign-in WP.
 *
 * The panel no longer carries its own `LocaleMenu` (WP21 T107): that copy
 * was behind `fallback={null}` and the `menuOpen` gate, so it was never the
 * no-JS language control, and once the header's own control stopped being
 * `hidden md:block` it would have been a visible duplicate with JS on.
 */
export function navItems(locale: Locale): NavItem[] {
  const root = localePath(locale);
  return [
    { key: "how", href: `${root}#how`, labelKey: "howItWorks" },
    { key: "countries", href: `${root}#countries`, labelKey: "countries" },
    { key: "ai", href: `${root}#ai`, labelKey: "connectAi" },
    { key: "faq", href: `${root}#faq`, labelKey: "faq" },
  ];
}

export function DesktopNav({
  locale,
  items,
}: {
  readonly locale: Locale;
  readonly items: readonly NavItem[];
}): React.ReactElement {
  return (
    <nav
      aria-label={t(locale, "nav", "header.mainLabel")}
      className="hidden flex-wrap gap-6 text-[15px] font-medium md:flex"
    >
      {items.map((item) => (
        // min-h-11 min-w-11: WP23's tail sweep measured these at
        // 20-23px tall, some under 44px wide too (below NFR-003's 44px
        // floor); MobileMenuPanel's own `<a>` below already has
        // min-h-11 for the same reason — this desktop sibling was
        // missed.
        <a
          key={item.key}
          href={item.href}
          className="inline-flex min-h-11 min-w-11 items-center text-muted hover:text-text"
        >
          {t(locale, "nav", `header.${item.labelKey}`)}
        </a>
      ))}
    </nav>
  );
}

export function MobileMenuPanel({
  locale,
  items,
  onNavigate,
}: {
  readonly locale: Locale;
  readonly items: readonly NavItem[];
  readonly onNavigate: () => void;
}): React.ReactElement {
  return (
    <nav
      aria-label={t(locale, "nav", "header.menuLabel")}
      className="flex flex-col border-t border-border px-5 pt-2 pb-4 md:hidden"
    >
      {items.map((item) => (
        <a
          key={item.key}
          href={item.href}
          onClick={onNavigate}
          className="min-h-11 border-b border-border py-3.5 text-[17px] font-medium text-text"
        >
          {t(locale, "nav", `header.${item.labelKey}`)}
        </a>
      ))}
    </nav>
  );
}

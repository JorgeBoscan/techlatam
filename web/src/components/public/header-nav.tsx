import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT } from "@/lib/country-stats/country-routes";

export interface NavItem {
  key: "how" | "countries" | "ai" | "faq";
  href: string;
  labelKey: "howItWorks" | "countries" | "connectAi" | "faq";
}

/** The landing is `/{locale}` itself; every other public page is a "page" for the header's purposes. */
export function isLandingPath(pathname: string, locale: Locale): boolean {
  return pathname === localePath(locale) || pathname === `${localePath(locale)}/`;
}

/**
 * One list of nav items, rendered on every public page (F9: "same items and
 * wording on every public page"). A per-page copy is how wording drifts — see
 * web/e2e/specs/public-shell.spec.ts, which asserts this set.
 *
 * Where each item goes follows the design source: `Main.dc.html` points the
 * four items at the landing's own anchors (`#how`, `#countries`, `#ai`,
 * `#faq`); every other page's header (`NotFound.dc.html`, `Countries.dc.html`)
 * sends Countries and Connect your AI to their pages and keeps How it works
 * and FAQ on the landing's anchors. Anchors are written `/{locale}#id`, so
 * they also work from another page and with JavaScript off (NFR-010).
 */
export function navItems(locale: Locale, landing: boolean): NavItem[] {
  const root = localePath(locale);
  return [
    { key: "how", href: `${root}#how`, labelKey: "howItWorks" },
    { key: "countries", href: landing ? `${root}#countries` : `${root}/countries`, labelKey: "countries" },
    { key: "ai", href: landing ? `${root}#ai` : `${root}/connect`, labelKey: "connectAi" },
    { key: "faq", href: `${root}#faq`, labelKey: "faq" },
  ];
}

/**
 * The item shown as current: Countries on the countries list and on a country
 * page (the design's `Countries.dc.html` and `Country.dc.html` headers set it
 * to 600 ink). Nothing else is current: the landing's items are anchors.
 */
export function activeNavKey(pathname: string, locale: Locale): NavItem["key"] | undefined {
  const root = localePath(locale);
  // eslint-disable-next-line security/detect-object-injection -- locale: Locale is a closed three-member union, never external input.
  const countrySegment = COUNTRY_PATH_SEGMENT[locale];
  const isUnder = (segment: string): boolean =>
    pathname === `${root}/${segment}` || pathname.startsWith(`${root}/${segment}/`);
  return isUnder("countries") || isUnder(countrySegment) ? "countries" : undefined;
}

/** The nav in the bar: 15 px, gap 24; the current item 600 ink, the rest 500 muted. */
export function DesktopNav({
  locale,
  items,
  activeKey,
  className,
}: {
  readonly locale: Locale;
  readonly items: readonly NavItem[];
  readonly activeKey: NavItem["key"] | undefined;
  readonly className: string;
}): React.ReactElement {
  return (
    <nav aria-label={t(locale, "nav", "header.mainLabel")} className={cn("flex-wrap gap-6 text-[15px]", className)}>
      {items.map((item) => (
        // A 44 px target (NFR-003) that does not change the nav's width: the link is 44 high, and an invisible ::after
        // makes "FAQ" 44 wide, so the nav keeps the design's width and, centred between the logo and the buttons, its
        // design position (a min-w-11 box widened it by 12 px and moved it 6 px left).
        <a
          key={item.key}
          href={item.href}
          aria-current={item.key === activeKey ? "page" : undefined}
          className={cn(
            "relative inline-flex min-h-11 items-center after:absolute after:inset-y-0 after:left-1/2 after:w-11 after:-translate-x-1/2 after:content-['']",
            item.key === activeKey ? "font-semibold text-text" : "font-medium text-muted hover:text-text",
          )}
        >
          {t(locale, "nav", `header.${item.labelKey}`)}
        </a>
      ))}
    </nav>
  );
}

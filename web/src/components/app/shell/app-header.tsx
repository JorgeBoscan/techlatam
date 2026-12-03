import { t } from "@/i18n/dictionaries";
import { type Locale, localePath } from "@/i18n/locales";
import type { ThemePreference } from "@/i18n/theme";

import { AccountMenu } from "./account-menu";
import { navItems } from "./nav-items";

/**
 * The signed-in desktop header (F9, T060): wordmark (home link goes to
 * Today for a signed-in user), the one nav item list (nav-items.ts,
 * same reason WP07's public header renders from a single list: a
 * per-page copy is how wording drifts), and the account menu. Hidden
 * below the `md` breakpoint — `BottomTabBar` is the phone equivalent,
 * sharing that same breakpoint as its one source of truth (T061).
 */
export function AppHeader({
  locale,
  themePreference,
  onThemeChange,
}: {
  readonly locale: Locale;
  readonly themePreference: ThemePreference;
  readonly onThemeChange: (preference: ThemePreference) => void;
}): React.ReactElement {
  const items = navItems(locale);

  return (
    <header className="sticky top-0 z-40 hidden border-b border-border bg-bg md:block">
      <div className="mx-auto flex max-w-[1200px] items-center justify-between gap-4 px-5 py-3.5 sm:px-6">
        {/* min-h-11 (and min-w-11 on the nav links, whose text alone can
            be narrower than 44px — "Today" measured 42px wide) on both
            the wordmark and the nav links below: WP23's tail sweep
            measured this header's links at 22.5-33px tall (below
            NFR-003's 44px floor, `docs/design/design-system.md` "Touch
            targets are at least 44 px") — the same established fix
            `public/header-actions.tsx`'s `LocaleFallbackLinks` and
            `job-card.tsx`'s title link already use elsewhere in this
            codebase. Each `<a>` is a flex item of its flex-row parent,
            which blockifies it per the flexbox spec, so `min-height`
            takes effect. */}
        <a
          href={`${localePath(locale)}/today`}
          aria-label={t(locale, "account", "nav.homeLabel")}
          className="flex min-h-11 items-center gap-2.5 font-display text-[22px] font-bold tracking-tight text-text"
        >
          <span>
            Tech<span className="text-accent-text">Latam</span>
          </span>
        </a>

        <nav
          aria-label={t(locale, "account", "nav.mainLabel")}
          className="flex flex-wrap items-center gap-6 text-[15px] font-medium"
        >
          {items.map((item) => (
            <a
              key={item.key}
              href={item.href}
              className="inline-flex min-h-11 min-w-11 items-center text-muted hover:text-text"
            >
              {item.label}
            </a>
          ))}
        </nav>

        <AccountMenu locale={locale} themePreference={themePreference} onThemeChange={onThemeChange} />
      </div>
    </header>
  );
}

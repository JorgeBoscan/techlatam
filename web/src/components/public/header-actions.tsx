import { usePathname } from "next/navigation";
import { Suspense } from "react";

import { LocaleMenu, mapPathForLocale } from "@/components/shell/locale-menu";
import { ThemeMenu } from "@/components/shell/theme-menu";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localeNativeName, localePath, SUPPORTED_LOCALES } from "@/i18n/locales";
import type { ThemePreference } from "@/i18n/theme";

/**
 * No-JS fallback for the `Suspense` boundary below (T032 fix, review
 * cycle 1 item 1; WP21 T107 made it reach phones too): plain links to
 * the same page in each locale. Unlike
 * `LocaleMenu`, this does not call `useSearchParams`, so it renders
 * during static prerender without needing the boundary itself — it IS
 * the language control until JS hydrates `LocaleMenu` over it, not a
 * decorative placeholder. `usePathname` resolves at build time for a
 * static export page, so `mapPathForLocale` (exported from
 * `locale-menu.tsx` for exactly this) produces real per-locale URLs.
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

export function HeaderActions({
  locale,
  themePreference,
  onThemeChange,
  menuOpen,
  onToggleMenu,
}: {
  readonly locale: Locale;
  readonly themePreference: ThemePreference;
  readonly onThemeChange: (preference: ThemePreference) => void;
  readonly menuOpen: boolean;
  readonly onToggleMenu: () => void;
}): React.ReactElement {
  return (
    <div className="flex flex-wrap items-center justify-end gap-2">
      {/* LocaleMenu (WP04/WP20's component) calls useSearchParams, which
          Next's static export requires inside a Suspense boundary at
          prerender time (next build's "missing-suspense-with-csr-bailout").
          Added here rather than inside locale-menu.tsx, which this WP does
          not own. The fallback is a real, usable language control
          (LocaleFallbackLinks above), not `null` — see review cycle 1
          item 1 and the WP20 handover note.

          WP21 T107: this used to sit in a `hidden md:block` wrapper, which
          made the only no-JS language control invisible below 768 px — i.e.
          no way to change language on a phone without JavaScript at all
          (FR-008, NFR-010). It is now unwrapped, so it renders at every
          viewport; nothing on the path to it is gated on JavaScript, and the
          duplicate copy inside MobileMenuPanel was removed instead. Do not
          reintroduce a `hidden` wrapper here — header.test.tsx asserts no
          ancestor hides it. */}
      <Suspense fallback={<LocaleFallbackLinks locale={locale} />}>
        <LocaleMenu locale={locale} />
      </Suspense>
      <ThemeMenu locale={locale} current={themePreference} onChange={onThemeChange} />
      {/* min-h-11: WP23's tail sweep measured this at 40px tall (below
          NFR-003's 44px floor) — this file's own LocaleFallbackLinks
          above already uses min-h-11 for the same reason; this one was
          missed. */}
      <a
        href={`${localePath(locale)}/sign-in`}
        className="inline-flex min-h-11 items-center rounded-[8px] bg-accent px-4 py-2.5 text-sm font-semibold text-on-accent"
      >
        {t(locale, "nav", "header.signIn")}
      </a>
      <button
        type="button"
        onClick={onToggleMenu}
        aria-label={t(locale, "nav", menuOpen ? "header.closeMenu" : "header.openMenu")}
        aria-expanded={menuOpen}
        className="flex h-11 w-11 items-center justify-center rounded-[8px] border border-border bg-surface text-text md:hidden"
      >
        <svg
          aria-hidden="true"
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
        >
          <path d="M4 7h16M4 12h16M4 17h16" strokeLinecap="round" />
        </svg>
      </button>
    </div>
  );
}

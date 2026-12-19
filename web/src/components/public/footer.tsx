"use client";

import { usePathname } from "next/navigation";

import { mapPathForLocale } from "@/components/shell/locale-menu";
import { cn } from "@/components/ui/cn";
import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";
import { localeNativeName, localePath, SUPPORTED_LOCALES } from "@/i18n/locales";

import { GitHubMark } from "./github-mark";
import { isLandingPath } from "./header-nav";

// General contact address used across the legal content files
// (web/content/legal/*.md: "Contact: hola@techlatam.dev"). There is no
// dedicated removal-request address yet, so "Remove my company" and
// "Support" both go to it for now — recorded in docs/DECISIONS.md and
// this WP's handover note, since the two links sharing one address is
// not obvious from the footer alone.
const CONTACT_EMAIL = "hola@techlatam.dev";

// The public code (a mirror; work stays private), linked beside Support (v0-40, maintainer-approved 2026-12-10).
const GITHUB_URL = "https://github.com/JorgeBoscan/techlatam";

// Where the footer stacks into a centred column: every page at 640 px (the
// design's `.tl-foot` rule), the landing at 820 px (`Main.dc.html`).
const FOOTER_BAR = {
  page: {
    inner:
      "min-[641px]:flex-row min-[641px]:flex-wrap min-[641px]:justify-between min-[641px]:gap-x-7 min-[641px]:text-left",
    links: "min-[641px]:justify-start",
  },
  landing: {
    inner:
      "min-[821px]:flex-row min-[821px]:flex-wrap min-[821px]:justify-between min-[821px]:gap-x-7 min-[821px]:text-left",
    links: "min-[821px]:justify-start",
  },
} as const;

/**
 * The language control with JavaScript off (maintainer decision 2026-12-17: the footer, so the header stays the render's
 * one row at 72 px): plain links to the same page in each locale, in the footer's own link style. With JavaScript on
 * `LocaleMenu` is the control and these are not rendered at all (they sit in a `<noscript>`). `usePathname` resolves at
 * build time for a static export page, so `mapPathForLocale` produces real per-locale URLs.
 */
function LocaleFallbackLinks({
  locale,
  linkClass,
  className,
}: {
  readonly locale: Locale;
  readonly linkClass: string;
  readonly className?: string;
}): React.ReactElement {
  const pathname = usePathname();
  return (
    <nav aria-label={t(locale, "common", "localeMenu.label")} className={className}>
      {SUPPORTED_LOCALES.map((candidate) => (
        <a
          key={candidate}
          href={mapPathForLocale(pathname, candidate)}
          aria-current={candidate === locale ? "true" : undefined}
          className={linkClass}
        >
          {localeNativeName(candidate)}
        </a>
      ))}
    </nav>
  );
}

/**
 * Footer (F9, docs/design: `<footer>` in every page): a `line` top border,
 * "techlatam · Free · No trackers" on the left and the links on the right,
 * 14 px `muted`. Pushed to the bottom of a short page by the layout wrapper's
 * flex column (see (public)/layout.tsx), not by a fixed or 100vh height.
 *
 * The links keep a 44 px target without changing the layout: each link's box
 * is 44 px tall (min-h-11) and 20 px wider than its text, and negative margins
 * of the same size give that space back, so the gaps stay the design's 16/20
 * and the bar as tall as the design's (docs/design/checklists/Shell.md, A3).
 * `leading-[normal]` overrides text-sm's 20 px line: the design's 14 px footer text has a `normal` line, which
 * makes the bar 74 px high, not 77.
 */
export function PublicFooter({ locale }: { readonly locale: Locale }): React.ReactElement {
  const root = localePath(locale);
  const bar = isLandingPath(usePathname(), locale) ? FOOTER_BAR.landing : FOOTER_BAR.page;
  const linkClass = "-mx-2.5 -my-[13.5px] inline-flex min-h-11 items-center px-2.5 underline hover:text-text";
  // The mark is 20 px wide, so its box is 44 px wide (10 px padding on its left, 14 on its right) and the margins give
  // back all but the mark's own 20 px: the gaps stay the design's and the target is a full 44 px, even on its own line.
  const iconLinkClass = linkClass.replace("-mx-2.5", "-ml-2.5 -mr-3.5").replace("px-2.5", "pl-2.5 pr-3.5");
  return (
    <footer className="mt-auto border-t border-border bg-bg">
      <div
        className={cn(
          "mx-auto box-content flex max-w-[1200px] flex-col items-center gap-4 px-6 py-7 text-center text-sm leading-[normal] text-muted",
          bar.inner,
        )}
      >
        <span>{t(locale, "nav", "footer.tagline")}</span>
        <nav
          aria-label={t(locale, "nav", "footer.navLabel")}
          className={cn("flex flex-wrap justify-center gap-x-5 gap-y-4", bar.links)}
        >
          <a href={`${root}/sources`} className={linkClass}>
            {t(locale, "nav", "footer.sources")}
          </a>
          <a href={`${root}/coverage`} className={linkClass}>
            {t(locale, "nav", "footer.coverage")}
          </a>
          <a href={`${root}/privacy`} className={linkClass}>
            {t(locale, "nav", "footer.privacyShort")}
          </a>
          <a href={`${root}/terms`} className={linkClass}>
            {t(locale, "nav", "footer.terms")}
          </a>
          {/* Support contact is an email now; the PRD (F9) plans GitHub
              Issues once the code is public — switch this link then,
              not before. */}
          <a href={`mailto:${CONTACT_EMAIL}`} className={linkClass}>
            {t(locale, "nav", "footer.removal")}
          </a>
          <a href={`mailto:${CONTACT_EMAIL}`} className={linkClass}>
            {t(locale, "nav", "footer.support")}
          </a>
          <a href={GITHUB_URL} aria-label={t(locale, "nav", "footer.github")} className={iconLinkClass}>
            <GitHubMark />
          </a>
        </nav>
      </div>
      <noscript>
        <LocaleFallbackLinks
          locale={locale}
          linkClass={cn(linkClass, "aria-[current=true]:font-semibold aria-[current=true]:text-text")}
          className={cn(
            // -mt-3: on a phone the language row is the next row of links, the render's 16 px (`.tl-foot-links` gap 16px 20px)
            // under the last one, not the footer's 28 px bottom padding; from 641 px it keeps that padding.
            "mx-auto -mt-3 box-content flex max-w-[1200px] flex-wrap justify-center gap-x-5 gap-y-4 px-6 pb-7 text-sm leading-[normal] text-muted min-[641px]:mt-0",
            bar.links,
          )}
        />
      </noscript>
    </footer>
  );
}

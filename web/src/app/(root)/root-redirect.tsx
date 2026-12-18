"use client";

import { useEffect } from "react";

import { t } from "@/i18n/dictionaries";
import { readBrowserLanguages, readStoredLocale, readViewerCountry, storeLocale } from "@/i18n/locale-env";
import { DEFAULT_LOCALE, localeNativeName, localePath, SUPPORTED_LOCALES } from "@/i18n/locales";
import { negotiateLocale } from "@/i18n/negotiate";

/**
 * The only route that redirects (ARCHITECTURE §12, T016). It's client-side on purpose: a static export has no server
 * to redirect from. The language chooser (heading, text and one link per language) is inside `<noscript>` and is
 * built from the design system (v0-40; no render draws `/`): a visitor with JavaScript sees only the page background
 * until the redirect and never a flash of the chooser (maintainer, 2026-12-05); one without it, a crawler reading the
 * HTML, and a link preview get working links to `/en`, `/es` and `/pt` (NFR-010). `<noscript>` content is parsed as
 * text when scripting is on, so it is never rendered or announced then.
 */
export function RootRedirect(): React.ReactElement {
  const name = t(DEFAULT_LOCALE, "common", "rootRedirect.heading"); // "techlatam"
  useEffect(() => {
    void redirectToNegotiatedLocale();
  }, []);

  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-bg p-6 text-text">
      <noscript>
        <div className="flex w-full max-w-[420px] flex-col gap-4 rounded-2xl border border-border bg-surface p-6 min-[641px]:p-8">
          <h1 className="m-0 font-display text-[28px] leading-[1.15] font-bold tracking-[-0.01em]">
            {/* The wordmark's colours (web/AGENTS.md, Brand): "tech" in the text colour, "latam" in accent-text. */}
            {name.slice(0, TECH.length)}
            <span className="text-accent-text">{name.slice(TECH.length)}</span>
          </h1>
          <p className="m-0 text-[15px] leading-[1.6] text-muted">{t(DEFAULT_LOCALE, "common", "rootRedirect.body")}</p>
          <nav aria-label={t(DEFAULT_LOCALE, "common", "rootRedirect.navLabel")} className="flex flex-col gap-2.5">
            {SUPPORTED_LOCALES.map((locale) => (
              <a
                key={locale}
                href={localePath(locale)}
                className="flex min-h-11 items-center rounded-[10px] border border-border bg-bg px-4 text-[15px] font-medium text-accent-text no-underline hover:underline"
              >
                {t(DEFAULT_LOCALE, "common", "rootRedirect.linkLabel", { language: localeNativeName(locale) })}
              </a>
            ))}
          </nav>
        </div>
      </noscript>
    </main>
  );
}

/** The wordmark's first part, in the text colour; the rest of the name is in accent-text. */
const TECH = "tech";

async function redirectToNegotiatedLocale(): Promise<void> {
  const storedLocale = readStoredLocale();
  const viewerCountry = await readViewerCountry();
  const locale = negotiateLocale({
    ...(storedLocale !== undefined && { storedLocale }),
    browserLanguages: readBrowserLanguages(),
    ...(viewerCountry !== undefined && { viewerCountry }),
  });
  if (storedLocale === undefined) {
    storeLocale(locale);
  }
  // The fragment travels with the redirect (`/#countries` -> `/en#countries`); a bare "#" is nothing.
  const { hash } = window.location;
  window.location.replace(localePath(locale) + (hash.length > 1 ? hash : ""));
}

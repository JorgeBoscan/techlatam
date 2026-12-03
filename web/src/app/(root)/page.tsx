"use client";

import { useEffect } from "react";

import { t } from "@/i18n/dictionaries";
import { readBrowserLanguages, readStoredLocale, readViewerCountry, storeLocale } from "@/i18n/locale-env";
import { DEFAULT_LOCALE, localeNativeName, localePath, SUPPORTED_LOCALES } from "@/i18n/locales";
import { negotiateLocale } from "@/i18n/negotiate";

/**
 * The only route that redirects (ARCHITECTURE §12, T016). It's
 * client-side on purpose — a static export has no server to redirect
 * from — and renders real links before any script runs, so a visitor
 * with JavaScript disabled lands on a usable page instead of a blank
 * one (NFR-010).
 */
export default function RootRedirectPage(): React.ReactElement {
  useEffect(() => {
    void redirectToNegotiatedLocale();
  }, []);

  return (
    <main className="flex min-h-screen flex-col items-center justify-center gap-4 bg-bg p-8 text-text">
      <h1 className="font-display text-2xl">{t(DEFAULT_LOCALE, "common", "rootRedirect.heading")}</h1>
      <p className="text-muted">{t(DEFAULT_LOCALE, "common", "rootRedirect.body")}</p>
      <nav aria-label={t(DEFAULT_LOCALE, "common", "rootRedirect.navLabel")} className="flex flex-col gap-2">
        {SUPPORTED_LOCALES.map((locale) => (
          <a key={locale} href={localePath(locale)} className="text-accent-text underline">
            {t(DEFAULT_LOCALE, "common", "rootRedirect.linkLabel", { language: localeNativeName(locale) })}
          </a>
        ))}
      </nav>
    </main>
  );
}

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
  window.location.replace(localePath(locale));
}

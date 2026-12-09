"use client";

import { useEffect } from "react";

import { readBrowserLanguages, readStoredLocale, readViewerCountry } from "@/i18n/locale-env";
import { type Locale, localePath } from "@/i18n/locales";
import { negotiateLocale } from "@/i18n/negotiate";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/** The two values the API puts in `?error=`; anything else is dropped. */
const KNOWN_ERRORS = new Set(["invalid_request", "server_error"]);

/**
 * The query string that crosses to the locale page: `request` only when it is a UUID, `error` only when it is one of
 * the two the API sends. Nothing else is forwarded (the page never needs it, and the address is third-party reachable).
 */
export function forwardedQuery(search: string): string {
  const incoming = new URLSearchParams(search);
  const out = new URLSearchParams();
  const request = incoming.get("request");
  const error = incoming.get("error");
  if (request !== null && UUID.test(request)) out.set("request", request.toLowerCase());
  else if (error !== null && KNOWN_ERRORS.has(error)) out.set("error", error);
  const query = out.toString();
  return query === "" ? "" : `?${query}`;
}

/** The locale the root page would pick: the stored one, else the browser's languages, else the viewer's country. */
async function negotiatedLocale(): Promise<Locale> {
  const storedLocale = readStoredLocale();
  const viewerCountry = await readViewerCountry();
  return negotiateLocale({
    ...(storedLocale !== undefined && { storedLocale }),
    browserLanguages: readBrowserLanguages(),
    ...(viewerCountry !== undefined && { viewerCountry }),
  });
}

/** Sends the browser on to `/<locale>/oauth` with the request id; shows nothing (there is nothing to read first). */
export function OAuthRedirect(): React.ReactElement {
  useEffect(() => {
    void negotiatedLocale().then((locale) => {
      window.location.replace(`${localePath(locale)}/oauth${forwardedQuery(window.location.search)}`);
    });
  }, []);
  return <main className="min-h-screen bg-bg" />;
}

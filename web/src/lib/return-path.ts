import type { Locale } from "@/i18n/locales";
import { isSupportedLocale, localePath } from "@/i18n/locales";

/**
 * Shared by the sign-in page (T058) and the signed-in route guard
 * (T062): a `?return=` value is attacker/visitor-controlled input, so it
 * is validated before ever being handed to `window.location` —
 * otherwise a crafted link could redirect a visitor off-site (open
 * redirect) after they sign in. Only an absolute path under the given
 * locale is accepted; anything else (a full URL, a path for a different
 * locale, `javascript:`, empty) falls back to Today. A path is data
 * here, not a resource id — see the edge case this guards in T062's
 * handover note: the return path must never leak anything about another
 * user's resources, so it is passed through unparsed, never inspected
 * for meaning.
 */
export function sanitizeReturnPath(raw: string | null | undefined, locale: Locale): string {
  const fallback = `${localePath(locale)}/today`;
  if (!raw || !raw.startsWith("/") || raw.startsWith("//")) {
    return fallback;
  }
  const [, maybeLocale] = raw.split("/");
  if (maybeLocale === undefined || !isSupportedLocale(maybeLocale) || maybeLocale !== locale) {
    return fallback;
  }
  return raw;
}

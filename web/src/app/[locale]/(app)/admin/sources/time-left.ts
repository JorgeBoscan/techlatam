import { t } from "@/i18n/dictionaries";
import type { Locale } from "@/i18n/locales";

const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;

/**
 * The wait until `next`, measured from the server's own clock (`now` is the response's `generated_at`, never the
 * browser's, so a screenshot is the same on any day): whole hours rounded up, minutes under one hour. `undefined` when
 * there is no wait.
 */
export function timeLeft(locale: Locale, next: string | null | undefined, now: string): string | undefined {
  if (!next) return undefined;
  const ms = new Date(next).getTime() - new Date(now).getTime();
  if (ms <= 0) return undefined;
  return ms < HOUR_MS
    ? t(locale, "admin", "sources.minutes", { count: Math.ceil(ms / MINUTE_MS) })
    : t(locale, "admin", "sources.hours", { count: Math.ceil(ms / HOUR_MS) });
}

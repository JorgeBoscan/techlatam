import { t } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

import { type Cell, isHidden } from "./usage-model";

/** Times are UTC everywhere on this page (the days are UTC days), written 24 h in the page's language. */
const UTC_TIME: Intl.DateTimeFormatOptions = { hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone: "UTC" };
const UTC_DAY: Intl.DateTimeFormatOptions = { month: "short", day: "numeric", timeZone: "UTC" };

/** "14:05" for a moment that is today (UTC), otherwise "Dec 20, 14:05"; the page adds "UTC" where the line says so. */
export function utcStamp(locale: Locale, iso: string, now: Date = new Date()): string {
  const at = new Date(iso);
  const time = formatDate(locale, at, UTC_TIME);
  return at.toISOString().slice(0, 10) === now.toISOString().slice(0, 10)
    ? time
    : `${formatDate(locale, at, UTC_DAY)}, ${time}`;
}

/** "14:05": the time of day, UTC. */
export function utcHm(locale: Locale, iso: string): string {
  return formatDate(locale, new Date(iso), UTC_TIME);
}

/** "Dec 21, 06:40 UTC": a moment with its date, for the sources card. */
export function utcDateTime(locale: Locale, iso: string): string {
  const at = new Date(iso);
  return `${formatDate(locale, at, UTC_DAY)}, ${formatDate(locale, at, UTC_TIME)} UTC`;
}

/** A UTC calendar day (`2026-12-14`) as "Dec 14". */
export function dayLabel(locale: Locale, isoDay: string): string {
  return formatDate(locale, new Date(`${isoDay}T00:00:00Z`), UTC_DAY);
}

/** "12 %" (or "12.5 %") in the page's language. */
export function percent(locale: Locale, value: number, digits = 0): string {
  return t(locale, "admin", "usage.pct", { value: formatNumber(locale, value, { maximumFractionDigits: digits }) });
}

/** A count of people as text, for a chart's table: the number, or "fewer than k" (never a number for a hidden one). */
export function cellText(locale: Locale, cell: Cell): string {
  return isHidden(cell)
    ? t(locale, "admin", "usage.hidden.chip", { k: formatNumber(locale, cell.lt) })
    : formatNumber(locale, cell);
}

/** The host of the site's configured address, for "Signed-in users on [host]"; null when it is not a valid address. */
export function hostOf(origin: string): string | null {
  try {
    return new URL(origin).host;
  } catch {
    return null;
  }
}

/** A data key as words when it has no translation: `how_it_works` becomes "How it works". */
export function humanise(key: string): string {
  const spaced = key.replaceAll("_", " ");
  return spaced.charAt(0).toUpperCase() + spaced.slice(1);
}

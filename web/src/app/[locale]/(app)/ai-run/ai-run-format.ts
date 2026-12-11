import { formatDate } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

/** A `YYYY-MM-DD` from the API as a date in the page's language; UTC, because the month and its reset are UTC. */
export function longDate(locale: Locale, isoDate: string): string {
  return formatDate(locale, new Date(`${isoDate}T00:00:00Z`), { dateStyle: "medium", timeZone: "UTC" });
}

/** The day an instant from the API falls on, in the viewer's own zone. */
export function dayOf(locale: Locale, instant: string): string {
  return formatDate(locale, new Date(instant), { dateStyle: "medium" });
}

/** An instant from the API (the correction window's end) as a date and time in the viewer's own zone. */
export function dateTime(locale: Locale, instant: string): string {
  return formatDate(locale, new Date(instant), { dateStyle: "medium", timeStyle: "short" });
}

/** "OpenAI and Microsoft Azure", in the page's language. */
export function joinNames(locale: Locale, names: readonly string[]): string {
  return new Intl.ListFormat(locale, { style: "long", type: "conjunction" }).format(names);
}

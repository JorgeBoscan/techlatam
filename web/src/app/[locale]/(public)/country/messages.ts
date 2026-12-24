import { tOptional } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
import type { Locale } from "@/i18n/locales";

/** A "countries" message with a plural pair: `msg.one` for exactly 1 and `msg.other` otherwise; `{count}` is the formatted number. */
export function tCount(
  locale: Locale,
  msg: string,
  count: number,
  params: Readonly<Record<string, string>> = {},
): string {
  const key = `${msg}.${count === 1 ? "one" : "other"}`;
  return tOptional(locale, "countries", key, { ...params, count: formatNumber(locale, count) }) ?? "";
}

/** The "Last update: {date}" line's text; `updated` is a UTC day (`YYYY-MM-DD`), shown as that day whatever the host's timezone. */
export function updatedText(locale: Locale, updated: string): string {
  const date = formatDate(locale, new Date(`${updated}T00:00:00Z`), { timeZone: "UTC" });
  return tOptional(locale, "countries", "page.updated", { date }) ?? "";
}

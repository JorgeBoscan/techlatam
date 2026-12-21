import { type Locale, localeToBcp47 } from "./locales";

// Wrappers around Intl so call sites always go through locales.ts's
// BCP-47 mapping (`pt` -> `pt-BR`, etc.) instead of passing a Locale
// straight to Intl — see the INTL_TAG comment in locales.ts.

export function formatNumber(locale: Locale, value: number, options?: Intl.NumberFormatOptions): string {
  return new Intl.NumberFormat(localeToBcp47(locale), options).format(value);
}

/** A count of people that may be hidden: the number, or "<k" for the `{ lt: k }` the API sends for fewer than k people. */
export function formatCell(locale: Locale, cell: number | { readonly lt: number }): string {
  return typeof cell === "number" ? formatNumber(locale, cell) : `<${formatNumber(locale, cell.lt)}`;
}

export function formatPercent(locale: Locale, value: number): string {
  return new Intl.NumberFormat(localeToBcp47(locale), { style: "percent" }).format(value);
}

/** An ISO region code as a country name in the page's language; the code itself when Intl does not know it. */
export function formatRegion(locale: Locale, code: string): string {
  return new Intl.DisplayNames(localeToBcp47(locale), { type: "region" }).of(code.toUpperCase()) ?? code;
}

export function formatDate(locale: Locale, date: Date, options?: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(localeToBcp47(locale), options).format(date);
}

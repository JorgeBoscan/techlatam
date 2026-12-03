import { type Locale, localeToBcp47 } from "./locales";

// Wrappers around Intl so call sites always go through locales.ts's
// BCP-47 mapping (`pt` -> `pt-BR`, etc.) instead of passing a Locale
// straight to Intl — see the INTL_TAG comment in locales.ts.

export function formatNumber(locale: Locale, value: number, options?: Intl.NumberFormatOptions): string {
  return new Intl.NumberFormat(localeToBcp47(locale), options).format(value);
}

export function formatPercent(locale: Locale, value: number): string {
  return new Intl.NumberFormat(localeToBcp47(locale), { style: "percent" }).format(value);
}

export function formatDate(locale: Locale, date: Date, options?: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(localeToBcp47(locale), options).format(date);
}

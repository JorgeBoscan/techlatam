// Single source of truth for the three supported locales (ARCHITECTURE
// §12). No other file may hardcode this list — generateStaticParams,
// 404 handling, the negotiation chain and the language menu all import
// it from here.
export const SUPPORTED_LOCALES = ["en", "es", "pt"] as const;

export type Locale = (typeof SUPPORTED_LOCALES)[number];

export const DEFAULT_LOCALE: Locale = "en";

export function isSupportedLocale(value: string): value is Locale {
  return (SUPPORTED_LOCALES as readonly string[]).includes(value);
}

/**
 * Narrows `value` to Locale or throws. Used by [locale] pages/layouts
 * that already sit behind `generateStaticParams`/`dynamicParams =
 * false` (T016) — an unsupported value here means that invariant broke,
 * not a normal "unknown locale" visitor path (that's a 404 at the route
 * level, not this function's job).
 */
export function assertSupportedLocale(value: string): Locale {
  if (!isSupportedLocale(value)) {
    throw new Error(`unsupported locale "${value}": generateStaticParams should never have rendered this`);
  }
  return value;
}

/**
 * `pt` is deliberately bare, not `pt-BR`: ARCHITECTURE §12/§12.1 use `pt`
 * as the URL path prefix and as the key for `src/locales/pt/*.json`,
 * because that's the stable identifier other data (routes, stored
 * preferences, file names) is keyed on. `pt-BR` only matters where a
 * region actually changes behaviour: `hreflang` alternates and `Intl`
 * formatters (number/date separators, currency). The content itself is
 * Brazilian Portuguese either way — there is no plain `pt` content to
 * disambiguate from. Do not collapse this into one string; the two
 * spellings serve two different consumers.
 */
export const INTL_TAG: Record<Locale, string> = {
  en: "en-US",
  // Plain "es", not "es-419": CLDR gives "es-419" US-style grouping
  // (period decimal, comma thousands — same as "en-US"), because it
  // models Mexico's convention specifically. Plain "es" resolves to the
  // comma-decimal convention most of the product's Spanish-speaking
  // audience actually uses (and the one review checkpoint "Spanish and
  // Portuguese use different decimal separators from English" checks
  // for) — see format.test.ts.
  es: "es",
  pt: "pt-BR",
};

/** Safe accessor for INTL_TAG: `locale: Locale` is a closed three-member union, never external input, unlike an arbitrary bracket index. */
export function localeToBcp47(locale: Locale): string {
  // eslint-disable-next-line security/detect-object-injection -- see function comment above.
  return INTL_TAG[locale];
}

/** Native-language names for the language menu (never translated). */
export const LOCALE_NATIVE_NAME: Record<Locale, string> = {
  en: "English",
  es: "Español",
  pt: "Português",
};

/** Safe accessor for LOCALE_NATIVE_NAME: `locale: Locale` is a closed three-member union, never external input. */
export function localeNativeName(locale: Locale): string {
  // eslint-disable-next-line security/detect-object-injection -- see function comment above.
  return LOCALE_NATIVE_NAME[locale];
}

/**
 * The locale's root path, with no trailing slash: `output: "export"`'s
 * default (`trailingSlash: false` in next.config.ts, untouched by this
 * WP) writes `en.html`, not `en/index.html`, so every link into a
 * locale must use `/en`, never `/en/` — a mismatch here is exactly the
 * "trailing-slash mismatch" failure mode T016 calls out. Any static
 * host in front of the export (the AWS lane's CloudFront/S3 origin)
 * must map `/en` to `en.html` to match.
 */
export function localePath(locale: Locale): string {
  return `/${locale}`;
}

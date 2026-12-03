"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useRef } from "react";

import {
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuRoot,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { t } from "@/i18n/dictionaries";
import { readStoredLocale, storeLocale, syncStoredLocaleToAccount, useAccountLocale } from "@/i18n/locale-env";
import { type Locale, localeNativeName, SUPPORTED_LOCALES } from "@/i18n/locales";
import { COUNTRY_PATH_SEGMENT, mapCountrySlugForLocale } from "@/lib/country-stats";

/**
 * A `[segment, slug]` pair if `rest` is exactly a country route's two
 * segments in `fromLocale` (e.g. `["tech-jobs", "brazil"]`); otherwise
 * `undefined`, so the caller falls through to a plain pass-through.
 * Out-of-map edit (same pattern as dictionaries.ts's WP07/WP09
 * additions — locale-menu.tsx is not in WP09's owned_files, but the
 * seam this file's own comment leaves can only be filled from here;
 * recorded in docs/DECISIONS.md and WP09's handover note).
 */
function countryRouteSlug(fromLocale: Locale, rest: readonly string[]): string | undefined {
  // eslint-disable-next-line security/detect-object-injection -- fromLocale: Locale is a closed three-member union, never external input.
  if (rest.length !== 2 || rest[0] !== COUNTRY_PATH_SEGMENT[fromLocale]) {
    return undefined;
  }
  return rest[1];
}

/**
 * Swaps the path's locale segment and preserves the rest of the path
 * unchanged — a real navigation (new URL, shareable), not a
 * client-side locale swap (T020).
 *
 * This is deliberately NOT a whole-string replace: country slugs
 * differ per locale (decision 44, e.g. `/es/empleos-tecnologia/chile`
 * vs `/en/tech-jobs/chile`), so blindly substituting the old locale
 * string anywhere it appears in the path could corrupt a slug that
 * happens to contain it. When `pathname` is a country route in
 * `fromLocale` (the locale-specific segment plus a slug), both the
 * segment and the slug are looked up in `src/lib/country-stats`'s
 * per-locale map (T047's seam) before falling back to a pass-through
 * for every other path.
 */
export function mapPathForLocale(pathname: string, targetLocale: Locale): string {
  const segments = pathname.split("/").filter((segment) => segment !== "");
  if (segments.length === 0) {
    return `/${targetLocale}`;
  }
  const [fromLocaleRaw, ...rest] = segments;
  const fromLocale = SUPPORTED_LOCALES.find((candidate) => candidate === fromLocaleRaw);
  const slug = fromLocale === undefined ? undefined : countryRouteSlug(fromLocale, rest);
  const mappedSlug =
    fromLocale === undefined || slug === undefined
      ? undefined
      : mapCountrySlugForLocale(fromLocale, slug, targetLocale);
  if (mappedSlug !== undefined) {
    // eslint-disable-next-line security/detect-object-injection -- targetLocale: Locale is a closed three-member union, never external input.
    return `/${[targetLocale, COUNTRY_PATH_SEGMENT[targetLocale], mappedSlug].join("/")}`;
  }
  return `/${[targetLocale, ...rest].join("/")}`;
}

/**
 * ARCHITECTURE §12: the account wins over `localStorage` for a signed-in
 * user, and `localStorage` is the anonymous/pre-hydration fallback — see
 * `locale-env.ts`'s `useAccountLocale`/`syncStoredLocaleToAccount`
 * comments for the full four-case rule this hook only triggers once,
 * right after the session loads.
 *
 * This menu deliberately does not navigate on account/storage
 * disagreement (ARCHITECTURE §12: "localized URLs never redirect"): once
 * a page has a locale in its URL, that locale is authoritative for the
 * page, and only an explicit click in this menu changes it. The account
 * value is read here only to decide what to adopt and what to write on
 * the next explicit choice — not to silently switch the page the user is
 * already looking at.
 */
/**
 * Exported so review cycle 2's finding 2 can be closed from outside this
 * file without reaching into `LocaleMenu`'s private closure: a
 * `renderHook` test composes this with `useAccountLocale` the same way
 * `LocaleMenu` below does, which is what actually proves a stored choice
 * reaches `PATCH /v1/me/settings` in production, not just that the pure
 * `syncStoredLocaleToAccount` function picks the right case.
 */
export function useAdoptStoredLocaleOnSignIn(
  accountLocale: Locale | undefined,
  canAdopt: boolean,
  write: (locale: Locale) => void,
): void {
  const synced = useRef(false);
  useEffect(() => {
    // `canAdopt` is false while the account read is pending, AND false
    // forever if it failed or the account held an unsupported value —
    // only a confirmed, successful "the account has none" may adopt
    // (review cycle 1, finding 1).
    if (!canAdopt || synced.current) {
      return;
    }
    synced.current = true;
    syncStoredLocaleToAccount(accountLocale, readStoredLocale(), write);
  }, [accountLocale, canAdopt, write]);
}

export function LocaleMenu({ locale }: { readonly locale: Locale }): React.ReactElement {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const { accountLocale, canAdopt, writeAccountLocale } = useAccountLocale();
  useAdoptStoredLocaleOnSignIn(accountLocale, canAdopt, writeAccountLocale);

  function switchTo(target: Locale): void {
    if (target === locale) {
      return;
    }
    // Both menus already persist to storage — extend, not replace
    // (T109): a signed-in change also reaches the account;
    // `writeAccountLocale` is a safe no-op for an anonymous visitor
    // (no QueryClientProvider in the public header's tree). A failed
    // `PATCH` is not rolled back here — the visible choice (storage,
    // the URL navigation below) stands regardless, so a flaky write
    // never silently reverts what the user just picked.
    storeLocale(target);
    writeAccountLocale(target);
    const query = searchParams.toString();
    const path = mapPathForLocale(pathname, target);
    router.push(query === "" ? path : `${path}?${query}`);
  }

  return (
    <DropdownMenuRoot>
      {/* inline-flex min-h-11 items-center: WP23's tail sweep measured
          this trigger at 24px tall (below NFR-003's 44px floor) — the
          raw Radix primitive (dropdown-menu.tsx's DropdownMenuTrigger)
          applies no sizing of its own. */}
      <DropdownMenuTrigger
        aria-label={t(locale, "common", "localeMenu.label")}
        className="inline-flex min-h-11 items-center text-text"
      >
        {localeNativeName(locale)}
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {SUPPORTED_LOCALES.map((candidate) => (
          <DropdownMenuItem
            key={candidate}
            aria-current={candidate === locale}
            onSelect={() => {
              switchTo(candidate);
            }}
          >
            {t(locale, "common", "localeMenu.optionLabel", { language: localeNativeName(candidate) })}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenuRoot>
  );
}

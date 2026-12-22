"use client";

import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef } from "react";

import { t } from "@/i18n/dictionaries";
import { readStoredLocale, storeLocale, syncStoredLocaleToAccount, useAccountLocale } from "@/i18n/locale-env";
import { type Locale, localeNativeName, SUPPORTED_LOCALES } from "@/i18n/locales";
import {
  COUNTRY_PATH_SEGMENT,
  mapCountrySlugForLocale,
  mapRoleSlugForLocale,
} from "@/lib/country-stats/country-routes";

import { nameWithVisibleText } from "./accessible-name";
import { CheckIcon, ChevronDownIcon } from "./icons";
import { PopoverMenu } from "./popover-menu";

/**
 * The country slug, and the job type slug when there is one, if `rest` is a country route's segments in `fromLocale`
 * (`["tech-jobs", "brazil"]` or `["tech-jobs", "brazil", "design"]`); otherwise `undefined`, so the caller falls
 * through to a plain pass-through.
 * Out-of-map edit (same pattern as dictionaries.ts's WP07/WP09 additions — locale-menu.tsx is not in WP09's
 * owned_files, but the seam this file's own comment leaves can only be filled from here; recorded in
 * docs/DECISIONS.md and WP09's handover note).
 */
function countryRoute(fromLocale: Locale, rest: readonly string[]): { country: string; role?: string } | undefined {
  const [segment, country, role, ...more] = rest;
  // eslint-disable-next-line security/detect-object-injection -- fromLocale: Locale is a closed three-member union, never external input.
  if (segment !== COUNTRY_PATH_SEGMENT[fromLocale] || country === undefined || more.length > 0) {
    return undefined;
  }
  return role === undefined ? { country } : { country, role };
}

/** The country route in `targetLocale`, or `undefined` when a slug has no equivalent (the plain swap then applies). */
function mapCountryRoute(fromLocale: Locale, rest: readonly string[], targetLocale: Locale): string[] | undefined {
  const route = countryRoute(fromLocale, rest);
  const country = route && mapCountrySlugForLocale(fromLocale, route.country, targetLocale);
  const role = route?.role === undefined ? undefined : mapRoleSlugForLocale(fromLocale, route.role, targetLocale);
  if (country === undefined || (route?.role !== undefined && role === undefined)) {
    return undefined;
  }
  // eslint-disable-next-line security/detect-object-injection -- targetLocale: Locale is a closed three-member union, never external input.
  return [COUNTRY_PATH_SEGMENT[targetLocale], country, ...(role === undefined ? [] : [role])];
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
 * `fromLocale` (the locale-specific segment plus a slug, and a job type slug for a country by job type page), the
 * segment and every slug are looked up in `src/lib/country-stats`'s per-locale maps (T047's seam) before falling
 * back to a pass-through for every other path.
 */
export function mapPathForLocale(pathname: string, targetLocale: Locale): string {
  const segments = pathname.split("/").filter((segment) => segment !== "");
  if (segments.length === 0) {
    return `/${targetLocale}`;
  }
  const [fromLocaleRaw, ...rest] = segments;
  const fromLocale = SUPPORTED_LOCALES.find((candidate) => candidate === fromLocaleRaw);
  const mapped = fromLocale === undefined ? undefined : mapCountryRoute(fromLocale, rest, targetLocale);
  return `/${[targetLocale, ...(mapped ?? rest)].join("/")}`;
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

/**
 * The one place a language is chosen (the bar's listbox and the phone
 * drawer's select share it): stores the choice, tells the account, and
 * navigates to the same page's URL in the new language.
 */
export function useSwitchLocale(locale: Locale): (target: Locale) => void {
  const router = useRouter();
  const pathname = usePathname();
  const { writeAccountLocale } = useAccountLocale();

  return (target: Locale): void => {
    if (target === locale) {
      return;
    }
    // A signed-in change also reaches the account; `writeAccountLocale` is a
    // safe no-op for an anonymous visitor (no QueryClientProvider in the
    // public header's tree). A failed `PATCH` is not rolled back: the visible
    // choice (storage, the URL navigation below) stands regardless.
    storeLocale(target);
    writeAccountLocale(target);
    // The query and the hash are read when the choice is made, not while rendering: `useSearchParams` would make the
    // static export prerender this control as a fallback (a different box, so the header's nav moved on hydration), and
    // a click is the only moment they are needed. The hash keeps the page anchor (`/en#countries` -> `/es#countries`).
    const { search, hash } = window.location;
    router.push(`${mapPathForLocale(pathname, target)}${search}${hash}`);
  };
}

/**
 * The language control in the bar (docs/design/pages/*.dc.html): a 44 px
 * bordered button with a chevron that opens a 200 px listbox, a check on the
 * selected language. Choosing one navigates to the other-language URL.
 */
export function LocaleMenu({ locale }: { readonly locale: Locale }): React.ReactElement {
  const { accountLocale, canAdopt, writeAccountLocale } = useAccountLocale();
  useAdoptStoredLocaleOnSignIn(accountLocale, canAdopt, writeAccountLocale);
  const switchTo = useSwitchLocale(locale);
  const label = t(locale, "common", "localeMenu.label");

  return (
    <PopoverMenu
      role="listbox"
      triggerLabel={nameWithVisibleText(localeNativeName(locale), label)}
      panelLabel={label}
      triggerClassName="inline-flex h-11 items-center gap-2.5 rounded-[10px] border border-border bg-surface px-3.5 text-sm font-medium text-text"
      panelClassName="absolute top-[54px] right-0 z-[60] w-[200px] rounded-[14px] border border-border bg-surface p-1.5 shadow-menu"
      triggerContent={
        <>
          {localeNativeName(locale)}
          <ChevronDownIcon className="text-muted" />
        </>
      }
    >
      {(close) =>
        SUPPORTED_LOCALES.map((candidate) => (
          <button
            key={candidate}
            type="button"
            role="option"
            aria-selected={candidate === locale}
            onClick={() => {
              close();
              switchTo(candidate);
            }}
            className="flex min-h-11 w-full items-center justify-between gap-2 rounded-[10px] px-3 text-left text-[15px] font-medium text-text"
          >
            {localeNativeName(candidate)}
            {candidate === locale && <CheckIcon className="text-accent-text" />}
          </button>
        ))
      }
    </PopoverMenu>
  );
}

import { QueryClient, QueryClientContext, useMutation, useQuery } from "@tanstack/react-query";
import { useContext } from "react";

import { apiClient } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";
import type { components, operations } from "@/types/api";

import { isSupportedLocale, type Locale } from "./locales";

const STORAGE_KEY = "tl.locale";

/** `localStorage` read in try/catch (ARCHITECTURE §12): private browsing or a hardened browser can throw or return garbage. */
export function readStoredLocale(): Locale | undefined {
  try {
    const value = window.localStorage.getItem(STORAGE_KEY);
    return value !== null && isSupportedLocale(value) ? value : undefined;
  } catch {
    return undefined;
  }
}

export function storeLocale(locale: Locale): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, locale);
  } catch {
    // Storage unavailable: the choice simply isn't persisted this session.
  }
}

/**
 * `navigator.languages`, guarded: absent in some embeddings, and privacy settings can make it an empty array — both are normal, not errors. */
export function readBrowserLanguages(): readonly string[] {
  if (typeof navigator === "undefined") {
    return [];
  }
  return navigator.languages;
}

/**
 * The viewer's country, from the CloudFront Function response described
 * in ARCHITECTURE §12 (a cookie-free response header, or `/geo.json` for
 * static pages that can't read response headers themselves). Locally
 * neither source exists — `/geo.json` 404s, which is a normal case, not
 * an error: we never ask for location permission and never call a
 * third-party geolocation service.
 */
export async function readViewerCountry(): Promise<string | undefined> {
  try {
    const response = await fetch("/geo.json");
    if (!response.ok) {
      return undefined;
    }
    const body: unknown = await response.json();
    if (typeof body === "object" && body !== null && "country" in body && typeof body.country === "string") {
      return body.country;
    }
    return undefined;
  } catch {
    return undefined;
  }
}

// ---------------------------------------------------------------------------
// WP22 — the account step of ARCHITECTURE §12's chain. `readAccountLocale()`
// used to be a parameterless stub (WP04/WP12): reaching the account needs
// the session, which can only be a hook, not a bare function (review
// cycle 1 on WP12, "The unfilled account seams"). `useAccountLocale` below
// is that hook; `negotiateLocale` (negotiate.ts, not owned by this WP)
// stays pure and untouched — the caller assembles the environment, the
// resolver still never fetches on its own.
//
// v1-76: the locale comes from the cached `GET /v1/me` (`keys.me.session()`), not from `GET /v1/me/settings`: that
// read fired before the sign-in was restored, got a 401 without a token and cost a second token request.
// ---------------------------------------------------------------------------

type Session = components["schemas"]["Session"];
type SettingsBody = operations["patchMySettings"]["requestBody"]["content"]["application/json"];

/**
 * A `QueryClient` that is never actually used to fetch anything — only to
 * satisfy `useQuery`/`useMutation`'s "a client is required" contract when
 * this hook renders with no `QueryClientProvider` above it at all. That
 * happens on every `(public)` page (the public header renders `LocaleMenu`
 * too, and `(public)/layout.tsx` has no provider — see
 * `app-shell-providers.tsx`'s comment and WP12's review, "signed-in user
 * on a public page"): calling `useQueryClient()` there would throw, not
 * resolve to "signed out". `enabled: false` below means this placeholder
 * is never asked to fetch.
 */
const NO_PROVIDER_CLIENT = new QueryClient();

function toSupportedLocale(value: string | undefined): Locale | undefined {
  // An invalid/unsupported account locale (older client's data) falls
  // through rather than throwing — same contract as readStoredLocale.
  return value !== undefined && isSupportedLocale(value) ? value : undefined;
}

export interface AccountLocaleState {
  readonly accountLocale: Locale | undefined;
  /**
   * True only once a signed-in session's account read has resolved
   * *successfully* with a locale field that is genuinely absent
   * (`isSuccess && data.locale === undefined`) — the one condition §12
   * allows `syncStoredLocaleToAccount` to adopt from. False while the
   * read is still pending, AND false forever if it fails or if the
   * account holds a value outside the locale enum: review cycle 1,
   * finding 1 — a failed or garbled read must never be mistaken for
   * "the account has none," or a cold render (or a transient error,
   * `retry` is off) silently overwrites the account's real value with
   * whatever the browser happened to hold. `accountLocale` above
   * collapses that same unsupported-value case to `undefined` too, but
   * only for *display* purposes (an older client's unsupported value
   * can't be rendered); `canAdopt` does not make that collapse, because
   * doing so is exactly the bug.
   */
  readonly canAdopt: boolean;
  /** No-op outside a real session — see `NO_PROVIDER_CLIENT` above. */
  readonly writeAccountLocale: (locale: Locale) => void;
}

/**
 * Reads the account's locale from the cached `GET /v1/me` (`useSession`'s own cache entry; maintainer
 * decision 2026-12-26, v1-76, which lifts the earlier "never read `/v1/me`" rule) and exposes the one call that writes
 * it back (`PATCH /v1/me/settings`). The read only observes that entry (`enabled: false`): the session provider fills
 * it once the sign-in is restored, so this hook sends no request of its own and none goes out without a token. A
 * successful write puts the response (the same full `Session`) into that cache entry.
 */
export function useAccountLocale(): AccountLocaleState {
  const ambientClient = useContext(QueryClientContext);
  const hasAccount = ambientClient !== undefined;
  const client = ambientClient ?? NO_PROVIDER_CLIENT;

  // `enabled: false` and no fetcher: this only observes the entry `useSession` fills; it never sends a request of its
  // own. It must not import that fetcher (`queries/me.ts`): the public header mounts these hooks, and the API client
  // and the token code would land in every public page's first-load bundle.
  const sessionQuery = useQuery<Session>({ queryKey: keys.me.session(), enabled: false }, client);

  const mutation = useMutation<Session, Error, SettingsBody>(
    {
      mutationFn: (body) => apiClient.request("/v1/me/settings", "patch", { body }),
      onSuccess: (data) => {
        client.setQueryData(keys.me.session(), data);
      },
    },
    client,
  );

  const rawLocale: string | undefined = sessionQuery.data?.locale;
  return {
    accountLocale: toSupportedLocale(rawLocale),
    canAdopt: hasAccount && sessionQuery.isSuccess && rawLocale === undefined,
    writeAccountLocale: (locale) => {
      if (hasAccount) {
        mutation.mutate({ locale });
      }
    },
  };
}

/**
 * ARCHITECTURE §12: "On sign-in, a stored visitor choice is written to
 * the account only if the account has none." `writeToAccount` is
 * injected the same way `negotiate.ts` injects its environment, so the
 * decision itself stays a pure function of its two inputs — the actual
 * `PATCH` lives in the one caller that has a session
 * (`locale-menu.tsx`'s account-sync effect). The four cases this rule
 * distinguishes (all tested in locale-env.test.ts):
 *   - account set, storage set   → account already wins; do nothing.
 *   - account set, storage empty → nothing to adopt; do nothing.
 *   - account empty, storage set → adopt: write the stored choice.
 *   - account empty, storage empty → nothing to adopt; do nothing.
 */
export function syncStoredLocaleToAccount(
  accountLocale: Locale | undefined,
  storedLocale: Locale | undefined,
  writeToAccount: (locale: Locale) => void,
): void {
  if (accountLocale !== undefined || storedLocale === undefined) {
    return;
  }
  writeToAccount(storedLocale);
}

import { QueryClient, QueryClientContext, useMutation, useQuery } from "@tanstack/react-query";
import { useContext } from "react";

import { apiClient } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";
import type { operations } from "@/types/api";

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
// resolver still never fetches.
// ---------------------------------------------------------------------------

type Session = operations["getMySettings"]["responses"][200]["content"]["application/json"];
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
 * Reads `users.locale` for a signed-in user and exposes the one call that
 * writes it back (`PATCH /v1/me/settings`, WP06's contract). Its own
 * key, `keys.me.settings()` — NOT `useSession`'s `keys.me.session()`
 * (review cycle 1, finding 2): binding this query's `GET
 * /v1/me/settings` fetcher to `useSession`'s key made that key's one
 * shared query state go to `error` whenever this read failed, which took
 * the whole signed-in shell's session down with it (React commits child
 * effects first, so `LocaleMenu` mounting under an already-resolved
 * `SessionProvider` doesn't save it — that was luck, not design). A
 * successful write still refreshes `keys.me.session()` too (below),
 * since the contract's `PATCH` response is the same full `Session`
 * `GET /v1/me` would return.
 *
 * This lane's mock transport has not wired a `GET /v1/me/settings`
 * handler yet (only `PATCH` exists — verified directly, a `GET` call
 * 404s with "No mock handler"). Fixing it is outside this WP's owned
 * files (`src/lib/api-mock/index.ts`); flagged for the maintainer
 * (`docs/DECISIONS.md`) rather than patched here or routed around with
 * `GET /v1/me`'s payload instead (this WP's hard constraint).
 */
export function useAccountLocale(): AccountLocaleState {
  const ambientClient = useContext(QueryClientContext);
  const hasAccount = ambientClient !== undefined;
  const client = ambientClient ?? NO_PROVIDER_CLIENT;

  const sessionQuery = useQuery<Session>(
    {
      queryKey: keys.me.settings(),
      queryFn: () => apiClient.request("/v1/me/settings", "get"),
      enabled: hasAccount,
      staleTime: 30_000,
      // The missing `GET /v1/me/settings` mock handler (see the comment
      // above) means a cache miss here always errors; retrying it three
      // times with backoff would only slow every cold render down for
      // no benefit, so this matches `me.ts`'s mutations in not retrying.
      // It also means a failed read must never read as "the account has
      // none" — see `canAdopt` below.
      retry: false,
    },
    client,
  );

  const mutation = useMutation<Session, Error, SettingsBody>(
    {
      mutationFn: (body) => apiClient.request("/v1/me/settings", "patch", { body }),
      onSuccess: (data) => {
        client.setQueryData(keys.me.settings(), data);
        client.setQueryData(keys.me.session(), data);
      },
    },
    client,
  );

  const rawLocale = sessionQuery.data?.locale;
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

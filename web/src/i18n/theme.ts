import { QueryClient, QueryClientContext, useMutation, useQuery } from "@tanstack/react-query";
import { useContext } from "react";

import { apiClient } from "@/lib/api-client";
import { keys } from "@/lib/queries/keys";
import type { components, operations } from "@/types/api";

const STORAGE_KEY = "tl.theme";

export type ThemePreference = "system" | "light" | "dark";

export interface ThemeEnvironment {
  /** `users.theme`, once a session exists (WP12). Undefined when signed out. */
  accountTheme?: ThemePreference;
  /** `localStorage.tl.theme`, read in try/catch by readStoredTheme(). */
  storedTheme?: ThemePreference;
}

/**
 * ARCHITECTURE §12's theme chain, same precedence shape as the locale
 * chain: account, then stored choice, then "system" (which is itself
 * resolved against `prefers-color-scheme` separately — see
 * colors.css's media query, which this module does not duplicate).
 * Pure, for the same reason negotiate.ts is pure.
 */
export function resolveThemePreference(env: Readonly<ThemeEnvironment>): ThemePreference {
  return env.accountTheme ?? env.storedTheme ?? "system";
}

export function readStoredTheme(): ThemePreference | undefined {
  try {
    const value = window.localStorage.getItem(STORAGE_KEY);
    return value === "light" || value === "dark" || value === "system" ? value : undefined;
  } catch {
    return undefined;
  }
}

export function storeTheme(preference: ThemePreference): void {
  try {
    window.localStorage.setItem(STORAGE_KEY, preference);
  } catch {
    // Storage unavailable: the choice simply isn't persisted this session.
  }
}

// ---------------------------------------------------------------------------
// WP22 — the account step, mirroring locale-env.ts's useAccountLocale (see
// its comments for why a hook rather than a bare function and why the read
// is the cached `GET /v1/me` rather than `GET /v1/me/settings`, v1-76).
// ---------------------------------------------------------------------------

type Session = components["schemas"]["Session"];
type SettingsBody = operations["patchMySettings"]["requestBody"]["content"]["application/json"];

/** Same role as locale-env.ts's `NO_PROVIDER_CLIENT`: never fetches, just satisfies the hook contract on a public page with no `QueryClientProvider`. */
const NO_PROVIDER_CLIENT = new QueryClient();

function toThemePreference(value: string | undefined): ThemePreference | undefined {
  return value === "light" || value === "dark" || value === "system" ? value : undefined;
}

export interface AccountThemeState {
  readonly accountTheme: ThemePreference | undefined;
  /**
   * True only once the account read has resolved *successfully* with a
   * theme field that is genuinely absent — see locale-env.ts's
   * `AccountLocaleState.canAdopt` for the full reasoning (review cycle
   * 1, finding 1). False while pending, and false forever on a failed
   * or garbled read, so `useAccountThemeSync` never mistakes either for
   * "the account has none."
   */
  readonly canAdopt: boolean;
  readonly writeAccountTheme: (preference: ThemePreference) => void;
}

/**
 * Reads the account's theme from the cached `GET /v1/me` (`useSession`'s cache entry; maintainer decision 2026-12-26,
 * v1-76) and exposes the write call (`PATCH /v1/me/settings`). See locale-env.ts's `useAccountLocale`.
 */
export function useAccountTheme(): AccountThemeState {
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

  const rawTheme: string | undefined = sessionQuery.data?.theme;
  return {
    accountTheme: toThemePreference(rawTheme),
    canAdopt: hasAccount && sessionQuery.isSuccess && rawTheme === undefined,
    writeAccountTheme: (preference) => {
      if (hasAccount) {
        mutation.mutate({ theme: preference });
      }
    },
  };
}

/**
 * ARCHITECTURE §12's sign-in adopt rule, mirroring
 * locale-env.ts's `syncStoredLocaleToAccount` — see its comment for the
 * four cases and why `writeToAccount` is injected rather than called
 * directly. An account theme of `"system"` is a real, present value here
 * (not an absent one): `accountTheme !== undefined` is true for it, so it
 * correctly blocks adoption, same as `"light"` or `"dark"` would.
 */
export function syncStoredThemeToAccount(
  accountTheme: ThemePreference | undefined,
  storedTheme: ThemePreference | undefined,
  writeToAccount: (preference: ThemePreference) => void,
): void {
  if (accountTheme !== undefined || storedTheme === undefined) {
    return;
  }
  writeToAccount(storedTheme);
}

/**
 * Applies a resolved preference to the document by toggling the
 * `light`/`dark` classes that colors.css defines (web/AGENTS.md: color
 * values live only in colors.css, so this file only ever adds/removes
 * class names, never a color). "system" removes both classes on
 * purpose: colors.css's `@media (prefers-color-scheme: dark)` block
 * then governs directly, including a live OS theme change while the
 * page is open — no matchMedia listener needed here.
 */
export function applyTheme(preference: ThemePreference): void {
  if (typeof document === "undefined") {
    return;
  }
  const root = document.documentElement;
  root.classList.remove("light", "dark");
  if (preference === "light" || preference === "dark") {
    root.classList.add(preference);
  }
}

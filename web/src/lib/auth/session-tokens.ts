import { setSessionToken } from "@/lib/api-client";

import { type AuthConfig, readAuthConfig, tokenEndpoint } from "./config";
import { clearSessionHint } from "./session-hint";
import { readRefreshToken, REFRESH_TOKEN_KEY } from "./stored-session";

// The ID token lives in this module's memory only and is handed to the API client; the API checks the ID token, so the
// access token is never read. The refresh token is the one thing kept: localStorage, shared by every tab, so a new tab
// and a later visit stay signed in for Cognito's 30 days (maintainer decision, 2026-12-09, v0-29; it was sessionStorage,
// per tab, from 2026-12-04). Signing out in one tab signs out the others (`followOtherTabs`). Nothing here ever reaches
// a log, a cookie or a URL.
/** The ID token is renewed this long before it expires. */
const REFRESH_LEAD_MS = 60_000;
/** A floor, so a very short `expires_in` cannot turn the renewal into a tight loop. */
const MIN_REFRESH_DELAY_MS = 5_000;

/** How long a refresh waits before its one retry after a network error. */
const NETWORK_RETRY_DELAY_MS = 2_000;

/** The token endpoint could not be reached (fetch rejected). The only failure a refresh retries. */
export class TokenNetworkError extends Error {}

/** The token endpoint answered with an error status. Only the status is kept: the body can echo codes and tokens. */
export class TokenHttpError extends Error {
  constructor(readonly status: number) {
    super("token request failed");
  }
}

export interface TokenSet {
  readonly id_token: string;
  /** Absent on a refresh: the stored one stays valid. */
  readonly refresh_token?: string;
  /** Seconds. */
  readonly expires_in: number;
}

let refreshTimer: ReturnType<typeof setTimeout> | undefined;
/** Wall-clock end of the in-memory ID token: a timer can fire late (a slept laptop, a suspended tab), so it alone proves nothing. */
let tokenValidUntil = 0;
let restoring: Promise<void> | undefined;
let onSessionLost: (() => void) | undefined;
/** The refresh token this tab's ID token came from: what "the token this tab used" means when the store changed. */
let usedRefreshToken: string | undefined;
let adopting: Promise<boolean> | undefined;

/** Called when a refresh fails after the tokens were cleared: the provider sends the person to sign-in. */
export function setOnSessionLost(handler: (() => void) | undefined): void {
  onSessionLost = handler;
}

function isTokenSet(value: unknown): value is TokenSet {
  const body = value as Partial<Record<keyof TokenSet, unknown>> | null;
  return (
    typeof body === "object" &&
    body !== null &&
    typeof body.id_token === "string" &&
    body.id_token !== "" &&
    typeof body.expires_in === "number" &&
    body.expires_in > 0 &&
    (body.refresh_token === undefined || typeof body.refresh_token === "string")
  );
}

/** One POST to the token endpoint. The error carries no detail on purpose: the response can echo codes and tokens. */
export async function requestTokens(config: AuthConfig, params: Record<string, string>): Promise<TokenSet> {
  const response = await fetch(tokenEndpoint(config), {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({ ...params, client_id: config.clientId }),
  }).catch(() => {
    throw new TokenNetworkError("token request failed");
  });
  if (!response.ok) throw new TokenHttpError(response.status);
  const body: unknown = await response.json();
  if (!isTokenSet(body)) throw new Error("token response malformed");
  return body;
}

export async function exchangeCode(
  config: AuthConfig,
  params: { code: string; codeVerifier: string },
): Promise<TokenSet> {
  return requestTokens(config, {
    grant_type: "authorization_code",
    code: params.code,
    redirect_uri: config.redirectUri,
    code_verifier: params.codeVerifier,
  });
}

function scheduleRefresh(expiresInSeconds: number): void {
  clearTimeout(refreshTimer);
  const delay = Math.max(expiresInSeconds * 1000 - REFRESH_LEAD_MS, MIN_REFRESH_DELAY_MS);
  refreshTimer = setTimeout(() => {
    void refresh();
  }, delay);
}

/** Keeps the ID token in memory for the API client, stores the refresh token, schedules the renewal. */
export function adopt(tokens: TokenSet): void {
  setSessionToken(tokens.id_token);
  if (tokens.refresh_token !== undefined) {
    localStorage.setItem(REFRESH_TOKEN_KEY, tokens.refresh_token);
    usedRefreshToken = tokens.refresh_token;
  }
  tokenValidUntil = Date.now() + tokens.expires_in * 1000;
  scheduleRefresh(tokens.expires_in);
}

/**
 * Forgets the session: the timer, the in-memory token and the stored refresh token. Not an unfinished sign-in: a
 * signed-out visitor's session check answers 401 and lands here, sometimes after "Continue with Google" was clicked, and
 * deleting the pending entry then made the callback fail (v0-27). Sign-out deletes it itself.
 */
export function clear(): void {
  forget();
  localStorage.removeItem(REFRESH_TOKEN_KEY);
  clearSessionHint();
}

/** This tab's part of the session: the renewal timer and the in-memory ID token. */
function forget(): void {
  clearTimeout(refreshTimer);
  refreshTimer = undefined;
  usedRefreshToken = undefined;
  tokenValidUntil = 0;
  setSessionToken(undefined);
}

/**
 * Another tab signed out (or its refresh failed): the shared refresh token is gone, so this tab forgets its ID token and
 * reports the session lost, which shows the signed-out state. Returns the unsubscribe.
 */
export function followOtherTabs(): () => void {
  const onStorage = (event: StorageEvent): void => {
    if ((event.key === REFRESH_TOKEN_KEY || event.key === null) && event.newValue === null) {
      forget();
      onSessionLost?.();
    }
  };
  window.addEventListener("storage", onStorage);
  return () => {
    window.removeEventListener("storage", onStorage);
  };
}

/** One refresh call; a network error (and only that) is tried once more. Any other failure is Cognito's answer. */
async function requestRefresh(config: AuthConfig, refreshToken: string): Promise<TokenSet> {
  const params = { grant_type: "refresh_token", refresh_token: refreshToken };
  try {
    return await requestTokens(config, params);
  } catch (error) {
    if (!(error instanceof TokenNetworkError)) throw error;
    await new Promise((resolve) => setTimeout(resolve, NETWORK_RETRY_DELAY_MS));
    return requestTokens(config, params);
  }
}

async function refresh(): Promise<void> {
  const refreshToken = readRefreshToken();
  const config = readAuthConfig();
  if (refreshToken === null || config === undefined) return;
  try {
    const tokens = await requestRefresh(config, refreshToken);
    adopt(tokens);
    usedRefreshToken = tokens.refresh_token ?? refreshToken;
  } catch {
    // Compare, then delete: the token that failed may already be gone from storage because another tab signed in again
    // and stored a newer one. That one is not ours to remove; carry on with it (a failure of its own comes back here,
    // finds it stored, and clears it). Nothing stored, or the same token, is the session lost.
    const stored = readRefreshToken();
    if (stored !== null && stored !== refreshToken) return refresh();
    sessionLost();
  }
}

function sessionLost(): void {
  clear();
  onSessionLost?.();
}

/**
 * The API refused this tab's ID token (a 401). The same rule as a failed refresh: only the refresh token this tab used
 * may be removed. If another tab stored a newer one meanwhile, this tab carries on with it and resolves `true` (the
 * caller retries its request, once: a second 401 finds the stored token is now the one used, and signs out). Otherwise
 * the session is lost, as on any 401, and it resolves `false`. Calls made together share one answer.
 */
export function recoverFromUnauthorized(): Promise<boolean> {
  adopting ??= (async () => {
    const stored = readRefreshToken();
    if (stored === null || stored === usedRefreshToken) {
      sessionLost();
      return false;
    }
    await refresh();
    return usedRefreshToken !== undefined;
  })().finally(() => {
    adopting = undefined;
  });
  return adopting;
}

/**
 * App start: with a refresh token stored, gets a fresh ID token before the first API call. Safe to call twice. Moving
 * between public and app pages remounts the provider with the in-memory token still valid and its renewal scheduled
 * (`refreshTimer`, and the wall clock still short of the renewal lead): that needs no token request.
 */
export function restore(): Promise<void> {
  if (refreshTimer !== undefined && Date.now() < tokenValidUntil - REFRESH_LEAD_MS) return Promise.resolve();
  restoring ??= refresh().finally(() => {
    restoring = undefined;
  });
  return restoring;
}

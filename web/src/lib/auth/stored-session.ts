// Kept apart from session-tokens.ts so a public page can tell whether this browser is signed in without loading the
// sign-in and API client code.

/**
 * The refresh token's localStorage key. Every tab of this browser shares it, so a new tab and a later visit stay signed
 * in until Cognito's 30-day refresh token validity ends (maintainer, 2026-12-09, v0-29; it was sessionStorage, per
 * tab, from 2026-12-04). The ID token is never stored.
 */
export const REFRESH_TOKEN_KEY = "techlatam.refresh_token";

/**
 * The stored refresh token, or `null`. A token an older build left in this tab's sessionStorage is moved to
 * localStorage first, once, and removed from sessionStorage.
 */
export function readRefreshToken(): string | null {
  const legacy = window.sessionStorage.getItem(REFRESH_TOKEN_KEY);
  if (legacy !== null) {
    window.sessionStorage.removeItem(REFRESH_TOKEN_KEY);
    if (window.localStorage.getItem(REFRESH_TOKEN_KEY) === null) window.localStorage.setItem(REFRESH_TOKEN_KEY, legacy);
  }
  return window.localStorage.getItem(REFRESH_TOKEN_KEY);
}

/**
 * Whether this browser holds a session: the stored refresh token the app restores at start. It is not checked here; a
 * token the identity provider no longer accepts sends the app to sign-in, as on any app page.
 */
export function hasStoredSession(): boolean {
  try {
    return readRefreshToken() !== null;
  } catch {
    // Blocked storage holds no session.
    return false;
  }
}

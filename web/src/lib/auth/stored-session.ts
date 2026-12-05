// Kept apart from session-tokens.ts so a public page can tell whether this tab is signed in without loading the
// sign-in and API client code.

/** The refresh token's sessionStorage key: this tab only, so a reload stays signed in (maintainer, 2026-12-04). */
export const REFRESH_TOKEN_KEY = "techlatam.refresh_token";

/**
 * Whether this tab holds a session: the stored refresh token the app restores at start. It is not checked here; a
 * token the identity provider no longer accepts sends the app to sign-in, as on any app page.
 */
export function hasStoredSession(): boolean {
  try {
    return window.sessionStorage.getItem(REFRESH_TOKEN_KEY) !== null;
  } catch {
    // Blocked storage holds no session.
    return false;
  }
}

import { type Locale, localePath } from "@/i18n/locales";
import { isMockMode } from "@/lib/api-client";
import { logoutUrl, readAuthConfig } from "@/lib/auth/config";
import { sanitizeReturnPath } from "@/lib/return-path";

/** Where the browser lands once the hosted sign-in session has ended; each is a static page, registered as a logout address. */
export type SessionEndPage = "account-suspended" | "account-deleted" | "sign-in";

// sessionStorage: this tab only, gone when it closes. Cognito's `logout_uri` must match a registered address exactly,
// so the sign-in address cannot carry `?return=`; the page the person was on waits here until the sign-in card takes it.
const RETURN_KEY = "techlatam.return_path";

// The first call wins: once the browser is on its way out, a later one (a refetched `/v1/me` answering 401 after a
// delete, say) must not send it somewhere else. A page load starts fresh, so nothing resets this but the tests.
let ending = false;

/** For tests: lets the next `endHostedSession` act. */
export function resetHostedSessionEnd(): void {
  ending = false;
}

/**
 * Ends the hosted sign-in session (Cognito's own cookie, which would sign the same account straight back in) and lands
 * on `page`. Mock mode and a build without sign-in settings have no hosted session: straight to the page.
 */
export function endHostedSession(locale: Locale, page: SessionEndPage, returnPath?: string): void {
  if (ending) return;
  ending = true;
  if (returnPath !== undefined) sessionStorage.setItem(RETURN_KEY, returnPath);
  const config = isMockMode() ? undefined : readAuthConfig();
  const path = `${localePath(locale)}/${page}`;
  // replace, not href: Back from the page it lands on must not return to the dropped page and bounce through /logout again.
  window.location.replace(config === undefined ? path : logoutUrl(config, path));
}

/**
 * The page kept by `endHostedSession`, or `null`. Validated like `?return=`: a local path under this locale, never an
 * address (no open redirect). A pure read, so a render that React throws away does not lose it; the caller drops it
 * once it has taken hold of it (`dropReturnPath`), which makes it one-shot.
 */
export function peekReturnPath(locale: Locale): string | null {
  const raw = sessionStorage.getItem(RETURN_KEY);
  return raw === null ? null : sanitizeReturnPath(raw, locale);
}

export function dropReturnPath(): void {
  sessionStorage.removeItem(RETURN_KEY);
}

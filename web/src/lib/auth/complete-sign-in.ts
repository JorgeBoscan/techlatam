import { DEFAULT_LOCALE, type Locale } from "@/i18n/locales";
import { sanitizeReturnPath } from "@/lib/return-path";

import { readAuthConfig } from "./config";
import { markSignedIn } from "./landing";
import { clearPending, type PendingSignIn, readPending } from "./pending";
import { adopt, exchangeCode } from "./session-tokens";

export type SignInOutcome =
  | { readonly ok: true; readonly returnPath: string; readonly locale: Locale }
  | { readonly ok: false; readonly locale: Locale };

/** The one-time code, when the query is a success answer for the sign-in this tab started: no error, a code, a matching state. */
function acceptedCode(query: URLSearchParams, pending: PendingSignIn | undefined): string | undefined {
  const code = query.get("code");
  const state = query.get("state");
  if (pending === undefined || query.has("error") || !code || !state) return undefined;
  return state === pending.state ? code : undefined;
}

/**
 * Finishes sign-in from the callback's query string. The code is exchanged only when the state matches the one this
 * tab stored; the stored verifier and state are deleted whatever happens, since a code works once.
 */
export async function completeSignIn(query: URLSearchParams): Promise<SignInOutcome> {
  const pending = readPending();
  clearPending();
  const locale = pending?.locale ?? DEFAULT_LOCALE;
  const code = acceptedCode(query, pending);
  const config = readAuthConfig();
  if (pending === undefined || code === undefined || config === undefined) return { ok: false, locale };
  try {
    adopt(await exchangeCode(config, { code, codeVerifier: pending.verifier }));
  } catch {
    return { ok: false, locale };
  }
  markSignedIn();
  return { ok: true, returnPath: sanitizeReturnPath(pending.returnPath, locale), locale };
}

import { DEFAULT_LOCALE, type Locale } from "@/i18n/locales";
import { sanitizeReturnPath } from "@/lib/return-path";

import { readAuthConfig } from "./config";
import { markSignedIn } from "./landing";
import { clearPending, type PendingSignIn, readPending } from "./pending";
import { adopt, exchangeCode, TokenHttpError, TokenNetworkError } from "./session-tokens";

export type SignInOutcome =
  | { readonly ok: true; readonly returnPath: string; readonly locale: Locale }
  | { readonly ok: false; readonly locale: Locale; readonly reason: string };

// An OAuth error code is a short snake_case word; anything else is not echoed back onto the page.
const ERROR_CODE = /^[a-z_]{1,40}$/;

/**
 * Why the query is not a success answer for the sign-in this tab started, or `undefined` when it is. The reason is a
 * fixed word (plus the provider's OAuth error code), never the code, state or verifier.
 */
function refusal(query: URLSearchParams, pending: PendingSignIn | undefined): string | undefined {
  const error = query.get("error");
  if (error !== null) return `provider_error:${ERROR_CODE.test(error) ? error : "other"}`;
  if (pending === undefined) return "missing_pending";
  if (!query.get("code")) return "missing_code";
  return query.get("state") === pending.state ? undefined : "state_mismatch";
}

function exchangeFailure(error: unknown): string {
  if (error instanceof TokenHttpError) return `exchange_failed:${String(error.status)}`;
  return error instanceof TokenNetworkError ? "exchange_failed:network" : "exchange_failed:malformed";
}

/**
 * Finishes sign-in from the callback's query string. The code is exchanged only when the state matches the one this
 * tab stored; the stored verifier and state are deleted whatever happens, since a code works once.
 */
export async function completeSignIn(query: URLSearchParams): Promise<SignInOutcome> {
  const pending = readPending();
  clearPending();
  const locale = pending?.locale ?? DEFAULT_LOCALE;
  const reason = refusal(query, pending);
  if (reason !== undefined || pending === undefined) return { ok: false, locale, reason: reason ?? "missing_pending" };
  const config = readAuthConfig();
  if (config === undefined) return { ok: false, locale, reason: "no_config" };
  try {
    adopt(await exchangeCode(config, { code: query.get("code") ?? "", codeVerifier: pending.verifier }));
  } catch (error) {
    return { ok: false, locale, reason: exchangeFailure(error) };
  }
  markSignedIn();
  return { ok: true, returnPath: sanitizeReturnPath(pending.returnPath, locale), locale };
}

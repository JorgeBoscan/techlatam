import type { Locale } from "@/i18n/locales";

import { type AuthConfig, authorizeUrl } from "./config";
import { savePending } from "./pending";
import { challengeFor, createState, createVerifier } from "./pkce";

/** Remembers the verifier, state and return path for the callback, then sends the browser to the hosted UI. */
export async function startSignIn(config: AuthConfig, params: { returnPath: string; locale: Locale }): Promise<void> {
  const verifier = createVerifier();
  const state = createState();
  const codeChallenge = await challengeFor(verifier);
  savePending({ verifier, state, returnPath: params.returnPath, locale: params.locale });
  window.location.assign(authorizeUrl(config, { state, codeChallenge }));
}

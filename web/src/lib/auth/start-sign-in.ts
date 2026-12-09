import type { Locale } from "@/i18n/locales";

import { type AuthConfig, authorizeUrl } from "./config";
import { type PendingSignIn, readPending, savePending } from "./pending";
import { challengeFor, createState, createVerifier } from "./pkce";

// A sign-in started this recently is still in flight: a second start reuses it, so whichever redirect comes back
// still matches the stored state.
const REUSE_MS = 60_000;

function inFlight(): PendingSignIn | undefined {
  const pending = readPending();
  if (pending?.startedAt === undefined) return undefined;
  const age = Date.now() - pending.startedAt;
  return age >= 0 && age < REUSE_MS ? pending : undefined;
}

/** Remembers the verifier, state and return path for the callback, then sends the browser to the hosted UI. */
export async function startSignIn(config: AuthConfig, params: { returnPath: string; locale: Locale }): Promise<void> {
  let pending = inFlight();
  if (pending === undefined) {
    pending = { verifier: createVerifier(), state: createState(), ...params, startedAt: Date.now() };
    savePending(pending);
  }
  const codeChallenge = await challengeFor(pending.verifier);
  window.location.assign(authorizeUrl(config, { state: pending.state, codeChallenge }));
}

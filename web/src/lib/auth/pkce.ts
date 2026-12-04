// PKCE (RFC 7636) with the Web Crypto API only. Randomness comes from `crypto.getRandomValues` only, never a non-cryptographic generator.

const VERIFIER_BYTES = 64;
const STATE_BYTES = 32;

/** Base64url without padding (RFC 7636 appendix A). */
function base64url(bytes: Uint8Array): string {
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replaceAll("+", "-").replaceAll("/", "_").replaceAll("=", "");
}

function randomBase64url(byteLength: number): string {
  return base64url(crypto.getRandomValues(new Uint8Array(byteLength)));
}

/** 64 random bytes, which is 86 characters: inside the 43 to 128 the RFC allows. */
export function createVerifier(): string {
  return randomBase64url(VERIFIER_BYTES);
}

/** Ties the callback to the tab that started sign-in. */
export function createState(): string {
  return randomBase64url(STATE_BYTES);
}

/** `BASE64URL(SHA-256(verifier))`, the `S256` challenge method. */
export async function challengeFor(verifier: string): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  return base64url(new Uint8Array(digest));
}

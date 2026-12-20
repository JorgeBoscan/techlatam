// A display hint for the public pages' header (2026-12-06): with it the signed-in header renders at once, while the
// session is verified in the background (public-session.ts). It holds only what the header draws before the verify
// ends: the signed-in flag, the avatar initial and the role. Never the email, never a token. It decides nothing:
// every API call still needs the real session, and a failed verify removes it.
import type { components } from "@/types/api";

type Role = components["schemas"]["Session"]["role"];

export const SESSION_HINT_KEY = "techlatam.session_hint";

export interface SessionHint {
  readonly signedIn: true;
  readonly initial: string;
  readonly role: Role;
}

/**
 * Exactly one code point that is visible: the rule of `isOneChar` in public/theme-init.js, so this reader and the theme
 * script agree on what a valid initial is. Not empty, not a lone surrogate, not a control character, space or other
 * blank (NBSP, C1), not a quote or a backslash.
 */
function isOneChar(v: unknown): v is string {
  if (typeof v !== "string" || !/^(?:[^\ud800-\udfff]|[\ud800-\udbff][\udc00-\udfff])$/.test(v)) return false;
  const c = v.charCodeAt(0);
  return c > 0x20 && c !== 0x22 && c !== 0x5c && c !== 0x7f && !(c >= 0x80 && c <= 0xa0) && !/\s/.test(v);
}

function isHint(value: unknown): value is SessionHint {
  if (typeof value !== "object" || value === null) return false;
  const v = value as Partial<Record<keyof SessionHint, unknown>>;
  return v.signedIn === true && isOneChar(v.initial) && (v.role === "user" || v.role === "admin");
}

export function readSessionHint(): SessionHint | undefined {
  try {
    const parsed: unknown = JSON.parse(window.localStorage.getItem(SESSION_HINT_KEY) ?? "null");
    return isHint(parsed) ? parsed : undefined;
  } catch {
    return undefined;
  }
}

export function writeSessionHint(session: { readonly email: string; readonly role: Role }): void {
  // The first code point, never half of a surrogate pair; upper-cased only when that stays one character ("ß" does not).
  const first = Array.from(session.email.trim())[0] ?? "";
  const upper = first.toUpperCase();
  const hint: SessionHint = {
    signedIn: true,
    initial: Array.from(upper).length === 1 ? upper : first,
    role: session.role,
  };
  if (!isHint(hint)) return; // an initial the readers would refuse is not stored
  try {
    window.localStorage.setItem(SESSION_HINT_KEY, JSON.stringify(hint));
  } catch {
    // Blocked storage: no hint, the header waits for the verify as before.
  }
}

export function clearSessionHint(): void {
  try {
    window.localStorage.removeItem(SESSION_HINT_KEY);
  } catch {
    // Blocked storage holds no hint.
  }
}

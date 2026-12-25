// A display hint for the public pages' header (2026-12-06): with it the signed-in header renders at once, while the
// session is verified in the background (public-session.ts). It holds only what the header draws before the verify
// ends: the signed-in flag, the avatar initials and the role. Never the email, never a token. It decides nothing:
// every API call still needs the real session, and a failed verify removes it.
import type { components } from "@/types/api";

import { initialsOf } from "./initials";

type Role = components["schemas"]["Session"]["role"];

export const SESSION_HINT_KEY = "techlatam.session_hint";

export interface SessionHint {
  readonly signedIn: true;
  /** One or two characters: the name's initials, or the email's first letter. */
  readonly initials: string;
  readonly role: Role;
}

/**
 * One code point that is visible: the rule of `isOneChar` in public/theme-init.js, so this reader and the theme script
 * agree on what a valid initial is. Not empty, not a lone surrogate, not a control character, space or other blank
 * (NBSP, C1), not a quote or a backslash.
 */
function isOneChar(v: unknown): v is string {
  if (typeof v !== "string" || !/^(?:[^\ud800-\udfff]|[\ud800-\udbff][\udc00-\udfff])$/.test(v)) return false;
  const c = v.charCodeAt(0);
  return c > 0x20 && c !== 0x22 && c !== 0x5c && c !== 0x7f && !(c >= 0x80 && c <= 0xa0) && !/\s/.test(v);
}

/** One or two code points, each passing `isOneChar` (v1-70: the up-to-two initials of the name). */
function isInitials(v: unknown): v is string {
  if (typeof v !== "string") return false;
  const chars = v.match(/[\ud800-\udbff][\udc00-\udfff]|[^]/g) ?? [];
  return chars.length >= 1 && chars.length <= 2 && chars.every(isOneChar);
}

/** A hint written before v1-70 holds `initial` (one character) instead of `initials`; it is read as the same thing. */
function parseHint(value: unknown): SessionHint | undefined {
  if (typeof value !== "object" || value === null) return undefined;
  const v = value as { signedIn?: unknown; initials?: unknown; initial?: unknown; role?: unknown };
  const initials = "initials" in v ? v.initials : v.initial;
  if (v.signedIn !== true || !isInitials(initials) || (v.role !== "user" && v.role !== "admin")) return undefined;
  return { signedIn: true, initials, role: v.role };
}

export function readSessionHint(): SessionHint | undefined {
  try {
    return parseHint(JSON.parse(window.localStorage.getItem(SESSION_HINT_KEY) ?? "null"));
  } catch {
    return undefined;
  }
}

export function writeSessionHint(session: {
  readonly email: string;
  readonly role: Role;
  readonly name?: string | undefined;
}): void {
  const hint: SessionHint = {
    signedIn: true,
    initials: initialsOf(session.name, session.email),
    role: session.role,
  };
  if (!isInitials(hint.initials)) return; // initials the readers would refuse are not stored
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

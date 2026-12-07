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

function isHint(value: unknown): value is SessionHint {
  if (typeof value !== "object" || value === null) return false;
  const v = value as Partial<Record<keyof SessionHint, unknown>>;
  return (
    v.signedIn === true &&
    typeof v.initial === "string" &&
    v.initial.length <= 1 &&
    (v.role === "user" || v.role === "admin")
  );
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
  const hint: SessionHint = {
    signedIn: true,
    initial: session.email.trim().charAt(0).toUpperCase(),
    role: session.role,
  };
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

"use client";

import { useEffect, useLayoutEffect, useState } from "react";

import { clearSessionHint, readSessionHint, type SessionHint, writeSessionHint } from "@/lib/auth/session-hint";
import { hasStoredSession } from "@/lib/auth/stored-session";
import type { components } from "@/types/api";

type Session = components["schemas"]["Session"];

/** What the signed-in header draws: a verified session, or the display hint's initials and role until the verify ends. */
export interface HeaderSession {
  readonly id: string;
  readonly email: string;
  readonly role: Session["role"];
  /** The name from the sign-in, when the session carries one (the hint holds none). */
  readonly display_name?: string | undefined;
  /** The hint's initials (one or two characters), until the verify ends. */
  readonly initial?: string;
}

/**
 * What a public page knows about the visitor: `out` (the static default), `checking` (this tab holds a session that is
 * being read, and there is no display hint) or `in`, with the session (or the hint, while it is verified).
 */
export type PublicSessionState =
  | { readonly status: "out" }
  | { readonly status: "checking" }
  | { readonly status: "in"; readonly session: HeaderSession };

/**
 * `<html data-session>`: set before first paint by theme-init.js (and by the layout effect below) for a browser that
 * holds a stored session. While it is there CSS shows the signed-in header and hides the public one (`.tl-when-in` /
 * `.tl-when-out`, globals.css); removing it, once the visitor is known to be signed out, swaps them.
 */
const SESSION_MARK = "data-session";

function releaseSessionMark(): void {
  document.documentElement.removeAttribute(SESSION_MARK);
}

function fromHint(hint: SessionHint): HeaderSession {
  return { id: "", email: "", role: hint.role, initial: hint.initials };
}

/**
 * Reads the session on a public page without ever sending anyone to sign-in (maintainer, 2026-12-05). Only a tab that
 * holds a stored session is checked: its ID token is restored, then `GET /v1/me` is read. A refresh the identity
 * provider refuses, a 401, any other error, or a waitlisted account leaves the visitor signed out on this page; the
 * app pages handle those as they always do. The sign-in and API code loads only for such a tab.
 *
 * Header delay fix (2026-12-06): a display hint (session-hint.ts) gives the signed-in header its avatar letter before
 * the verify, and a failed verify removes the hint and shows the visitor signed out. v1-27: the signed-in header itself
 * is in the page as built and CSS shows it from the first paint while `<html data-session>` is set (theme-init.js, from
 * the stored token); this hook only feeds it the session, and removes the mark when the visitor is signed out.
 */
export function usePublicSession(): PublicSessionState {
  const [state, setState] = useState<PublicSessionState>({ status: "out" });
  // A language switch loads the other locale's <html>, which theme-init.js never marked (as with `data-js`, see
  // ThemeKeeper): put the mark back before the page paints, so its first frame is the signed-in header. A stored
  // session is the only mark; a display hint alone does not count. The effect below releases it again when the visitor
  // turns out to be signed out.
  useLayoutEffect(() => {
    if (hasStoredSession()) document.documentElement.setAttribute(SESSION_MARK, "");
  }, []);
  useEffect(() => {
    if (!hasStoredSession()) {
      releaseSessionMark();
      return;
    }
    let live = true;
    const hint = readSessionHint();
    setState(hint === undefined ? { status: "checking" } : { status: "in", session: fromHint(hint) });
    const settle = (session: Session | undefined): void => {
      if (session === undefined) {
        clearSessionHint();
        releaseSessionMark();
      } else writeSessionHint({ email: session.email, name: session.display_name, role: session.role });
      if (live) setState(session === undefined ? { status: "out" } : { status: "in", session });
    };
    // A read or a settle that throws leaves the visitor signed out, never stuck on the signed-in bar.
    void readSession()
      .then(settle)
      .catch(() => {
        settle(undefined);
      });
    return () => {
      live = false;
    };
  }, []);
  return state;
}

async function readSession(): Promise<Session | undefined> {
  try {
    const [{ restore }, { apiClient }] = await Promise.all([
      import("@/lib/auth/session-tokens"),
      import("@/lib/api-client"),
    ]);
    await restore();
    if (!hasStoredSession()) return undefined; // the refresh was refused and the token forgotten
    const session = await apiClient.request("/v1/me", "get");
    return session.status === "waitlist" ? undefined : session;
  } catch {
    return undefined;
  }
}

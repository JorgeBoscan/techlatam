"use client";

import { useEffect, useState } from "react";

import { clearSessionHint, readSessionHint, type SessionHint, writeSessionHint } from "@/lib/auth/session-hint";
import { hasStoredSession } from "@/lib/auth/stored-session";
import type { components } from "@/types/api";

type Session = components["schemas"]["Session"];

/** What the signed-in header draws: a verified session, or the display hint's initial and role until the verify ends. */
export interface HeaderSession {
  readonly id: string;
  readonly email: string;
  readonly role: Session["role"];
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

function fromHint(hint: SessionHint): HeaderSession {
  return { id: "", email: "", role: hint.role, initial: hint.initial };
}

/**
 * Reads the session on a public page without ever sending anyone to sign-in (maintainer, 2026-12-05). Only a tab that
 * holds a stored session is checked: its ID token is restored, then `GET /v1/me` is read. A refresh the identity
 * provider refuses, a 401, any other error, or a waitlisted account leaves the visitor signed out on this page; the
 * app pages handle those as they always do. The sign-in and API code loads only for such a tab.
 *
 * Header delay fix (2026-12-06): a display hint (session-hint.ts) shows the signed-in header at once, the header's
 * code starts downloading alongside the verify, and a failed verify removes the hint and shows the visitor signed out.
 */
export function usePublicSession(): PublicSessionState {
  const [state, setState] = useState<PublicSessionState>({ status: "out" });
  useEffect(() => {
    if (!hasStoredSession()) return;
    let live = true;
    void import("./signed-in-chrome"); // the same chunk the lazy header uses, fetched in parallel with the verify
    const hint = readSessionHint();
    setState(hint === undefined ? { status: "checking" } : { status: "in", session: fromHint(hint) });
    void readSession().then((session) => {
      if (session === undefined) clearSessionHint();
      else writeSessionHint(session);
      if (live) setState(session === undefined ? { status: "out" } : { status: "in", session });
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

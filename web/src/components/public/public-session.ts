"use client";

import { useEffect, useState } from "react";

import { hasStoredSession } from "@/lib/auth/stored-session";
import type { components } from "@/types/api";

type Session = components["schemas"]["Session"];

/**
 * What a public page knows about the visitor: `out` (the static default), `checking` (this tab holds a session that is
 * being read) or `in`, with the session.
 */
export type PublicSessionState =
  { readonly status: "out" } | { readonly status: "checking" } | { readonly status: "in"; readonly session: Session };

/**
 * Reads the session on a public page without ever sending anyone to sign-in (maintainer, 2026-12-05). Only a tab that
 * holds a stored session is checked: its ID token is restored, then `GET /v1/me` is read. A refresh the identity
 * provider refuses, a 401, any other error, or a waitlisted account leaves the visitor signed out on this page; the
 * app pages handle those as they always do. The sign-in and API code loads only for such a tab.
 */
export function usePublicSession(): PublicSessionState {
  const [state, setState] = useState<PublicSessionState>({ status: "out" });
  useEffect(() => {
    if (!hasStoredSession()) return;
    let live = true;
    setState({ status: "checking" });
    void readSession().then((session) => {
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

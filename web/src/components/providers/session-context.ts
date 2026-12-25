// The session context, apart from the provider (v1-27): the signed-in header on a public page reads the session through
// this module, and it imports no token, API or query code, so a signed-out visitor's first-load scripts do not carry them
// (NFR-003). `session-provider.tsx` re-exports everything here, so app pages import from either.
import { createContext, useContext } from "react";

import type { ApiError } from "@/lib/api-client";
import type { components } from "@/types/api";

type Role = components["schemas"]["Session"]["role"];

/** Identity plus role and nothing else (data-model.md: Session). */
export interface Identity {
  readonly id: string;
  readonly email: string;
  /** The person's name from their Google sign-in (the API's `display_name`); absent when there is none. */
  readonly name?: string | undefined;
  /**
   * The pre-paint hint's initials (one or two characters). Set only on a public page while the session is verified
   * from the display hint (the email is not known yet).
   */
  readonly initial?: string | undefined;
}

/**
 * The shape every signed-in component may read (T059). Deliberately
 * thinner than the API contract's `Session` (which also carries
 * `locale`/`theme`/`onboarding` for the WPs that own those screens,
 * via `useSession` in `@/lib/queries/me`) — every field added here is a
 * field the real identity provider (Cognito) must supply later, so this
 * stays minimal even though a richer shape already exists one import
 * away. No component may branch rendering on `role`: see
 * `nav-items.test.ts`'s equality assertion (FR-053).
 */
export interface AppSession {
  readonly identity: Identity;
  readonly role: Role;
}

export interface SessionContextValue {
  readonly session: AppSession | undefined;
  readonly isLoading: boolean;
  /** `undefined` when there is no error. Check `.status` to tell "signed out" (401) from a real service error (e.g. 503 under the kill switch). */
  readonly error: ApiError | undefined;
  /** Clears the query cache and returns to the public landing page (T059: a stale cache after sign-out is a data-leak shape). */
  readonly signOut: () => void;
}

// Exported (not just the hook) so tests can supply a session directly —
// `<SessionContext.Provider value={...}>` — without going through the
// mock API's role switch at all. See nav-items.test.ts.
export const SessionContext = createContext<SessionContextValue | undefined>(undefined);

export function useAppSession(): SessionContextValue {
  const ctx = useContext(SessionContext);
  if (ctx === undefined) {
    throw new Error("useAppSession must be used within a SessionProvider");
  }
  return ctx;
}

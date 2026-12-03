"use client";

import { useQueryClient } from "@tanstack/react-query";
import { createContext, type ReactNode, useContext, useMemo } from "react";

import type { Locale } from "@/i18n/locales";
import { localePath } from "@/i18n/locales";
import { ApiError } from "@/lib/api-client";
import { useSession as useSessionQuery } from "@/lib/queries/me";
import type { components } from "@/types/api";

type Role = components["schemas"]["Session"]["role"];

/** Identity plus role and nothing else (data-model.md: Session). */
export interface Identity {
  readonly id: string;
  readonly email: string;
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

export function SessionProvider({
  locale,
  children,
}: Readonly<{ locale: Locale; children: ReactNode }>): React.ReactElement {
  const query = useSessionQuery();
  const queryClient = useQueryClient();

  const value = useMemo<SessionContextValue>(() => {
    const session: AppSession | undefined = query.data
      ? { identity: { id: query.data.id, email: query.data.email }, role: query.data.role }
      : undefined;
    return {
      session,
      isLoading: query.isLoading,
      error: query.error instanceof ApiError ? query.error : undefined,
      signOut: () => {
        // The leak shape this guards against: the next person using this
        // browser must not see the previous user's cached list
        // (data-model.md, T059). See session-provider.test.tsx's
        // cache-emptiness assertion.
        queryClient.clear();
        window.location.href = localePath(locale);
      },
    };
  }, [query.data, query.isLoading, query.error, queryClient, locale]);

  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useAppSession(): SessionContextValue {
  const ctx = useContext(SessionContext);
  if (ctx === undefined) {
    throw new Error("useAppSession must be used within a SessionProvider");
  }
  return ctx;
}

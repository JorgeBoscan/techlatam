"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";

import { ApiError } from "@/lib/api-client";

// T029 defaults:
// - No refetch on window focus: a ranked list that reshuffles the moment
//   the tab regains focus is hostile to a user actively scanning it.
// - A modest `staleTime` so leaving and returning to a screen that was
//   just fetched does not cost a network round trip.
// - Mutations never retry automatically: a retried status change or
//   token action must be a deliberate user retry, never an automatic one
//   that could double-apply a side effect.
// - A 409 `profile_required` is an answer, not a blip: the account has no complete profile and asking again changes
//   nothing, so it is fetched once (the redirect to onboarding follows). Everything else keeps TanStack's three retries.
const DEFAULT_RETRIES = 3;

export function isProfileRequired(error: unknown): boolean {
  return error instanceof ApiError && error.status === 409 && error.code === "profile_required";
}

function retryQuery(failureCount: number, error: Error): boolean {
  return !isProfileRequired(error) && failureCount < DEFAULT_RETRIES;
}

export function createQueryClient(): QueryClient {
  const client = new QueryClient({
    defaultOptions: {
      queries: {
        refetchOnWindowFocus: false,
        retry: retryQuery,
        staleTime: 30_000,
      },
      mutations: {
        retry: false,
      },
    },
  });

  return client;
}

export function QueryProvider({ children }: Readonly<{ children: React.ReactNode }>): React.ReactElement {
  const [client] = useState(createQueryClient);
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

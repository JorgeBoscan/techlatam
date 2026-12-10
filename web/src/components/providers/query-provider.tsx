"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";

// T029 defaults:
// - No refetch on window focus: a ranked list that reshuffles the moment
//   the tab regains focus is hostile to a user actively scanning it.
// - A modest `staleTime` so leaving and returning to a screen that was
//   just fetched does not cost a network round trip.
// - Mutations never retry automatically: a retried status change or
//   token action must be a deliberate user retry, never an automatic one
//   that could double-apply a side effect.
export function createQueryClient(): QueryClient {
  const client = new QueryClient({
    defaultOptions: {
      queries: {
        refetchOnWindowFocus: false,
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

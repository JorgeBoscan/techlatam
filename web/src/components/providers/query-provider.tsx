"use client";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { useState } from "react";

import { keys } from "@/lib/queries/keys";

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

  // `keys.me.jobStatuses()` is client-tracked state, not a cache of a GET
  // response (see keys.ts) — it is the only record of which status the
  // user put each job in. TanStack's default `gcTime` (5 minutes) would
  // silently drop it once no screen observes it: mark a job, browse
  // elsewhere for five minutes, open My applications, see nothing (WP06
  // review cycle 1, finding 2). Setting this as a *query default* — rather
  // than only on the `useQuery` call that reads it — means it is pinned
  // from the moment anything (including `useSetJobStatus`'s optimistic
  // write) touches the key, not only while a component observes it. It is
  // only ever cleared by `useDeleteAccount`'s `queryClient.clear()`.
  client.setQueryDefaults(keys.me.jobStatuses(), { gcTime: Number.POSITIVE_INFINITY });

  return client;
}

export function QueryProvider({ children }: Readonly<{ children: React.ReactNode }>): React.ReactElement {
  const [client] = useState(createQueryClient);
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

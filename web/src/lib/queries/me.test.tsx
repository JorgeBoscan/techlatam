process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { keys } from "@/lib/queries/keys";
import { useCreateToken, useDeleteAccount, useUpdateProfile } from "@/lib/queries/me";

function renderWithClient<T>(hook: () => T, client: QueryClient) {
  return renderHook(hook, {
    wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  });
}

/** Scans every entry the query cache AND the mutation cache hold —
 *  recursively through nested objects and arrays — for a string anywhere
 *  equal to `needle`. A cached token in either cache is a leak (review
 *  cycle 1, finding 3: the first version of this scan covered only the
 *  query cache and missed the token sitting in the mutation cache). */
function cacheContainsValue(client: QueryClient, needle: string): boolean {
  const seen = new Set<unknown>();
  function scan(value: unknown): boolean {
    if (value === needle) return true;
    if (!value || typeof value !== "object" || seen.has(value)) return false;
    seen.add(value);
    return Object.values(value).some(scan);
  }
  const inQueries = client
    .getQueryCache()
    .getAll()
    .some((query) => scan(query.state.data));
  const inMutations = client
    .getMutationCache()
    .getAll()
    .some((mutation) => scan(mutation.state.data));
  return inQueries || inMutations;
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("useCreateToken — the token value never enters the query cache (data-model.md, T030)", () => {
  it("returns the plaintext token to the caller but never writes it to any cache entry", async () => {
    const client = new QueryClient();
    const { result } = renderWithClient(() => useCreateToken(), client);

    const created = await result.current.mutateAsync({ name: "New device" });

    // The creation response really does carry the value (sanity check on
    // the mock, not the assertion that matters).
    expect(created.token).toMatch(/^tl_mock_/);

    // This is the privacy requirement: inspect the cache's contents, not
    // just the `me.tokens()` entry, since a cached token anywhere is a
    // leak. Review attention is not a control.
    expect(cacheContainsValue(client, created.token)).toBe(false);

    const tokensList = client.getQueryData<{ tokens: { id: string }[] }>(keys.me.tokens());
    for (const token of tokensList?.tokens ?? []) {
      expect(token).not.toHaveProperty("token");
    }
  });
});

describe("useDeleteAccount (T030)", () => {
  it("clears the entire query cache", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.session(), { id: "x" });
    client.setQueryData(keys.me.profile(), { schema: "profile.v1" });
    expect(client.getQueryCache().getAll().length).toBeGreaterThan(0);

    const { result } = renderWithClient(() => useDeleteAccount(), client);
    await result.current.mutateAsync();

    expect(client.getQueryCache().getAll()).toHaveLength(0);
  });
});

describe("useUpdateProfile (v0-27)", () => {
  it("never sends the generated type's $defs block: profile.v1 refuses it at the root", async () => {
    const request = vi.spyOn(apiClient, "request");
    const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
    const { result } = renderWithClient(() => useUpdateProfile(), client);
    const profile = {
      schema: "profile.v1" as const,
      $defs: { skill: {}, language: { code: "en", level: "A1" as const }, leadership: {} },
      target_titles: ["Engineer"],
    };
    await result.current
      .mutateAsync(profile as Parameters<typeof result.current.mutateAsync>[0])
      .catch(() => undefined);
    const options = request.mock.calls[0]?.[2] as { body: Record<string, unknown> } | undefined;
    expect(options?.body).toEqual({ schema: "profile.v1", target_titles: ["Engineer"] });
    request.mockRestore();
  });

  it("sends no query parameter by default and source=paste when asked", async () => {
    const request = vi.spyOn(apiClient, "request");
    const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
    const profile = {
      schema: "profile.v1" as const,
      $defs: { skill: {}, language: { code: "en", level: "A1" as const }, leadership: {} },
    };
    const plain = renderWithClient(() => useUpdateProfile(), client);
    await plain.result.current
      .mutateAsync(profile as Parameters<typeof plain.result.current.mutateAsync>[0])
      .catch(() => undefined);
    const pasted = renderWithClient(() => useUpdateProfile({ source: "paste" }), client);
    await pasted.result.current
      .mutateAsync(profile as Parameters<typeof pasted.result.current.mutateAsync>[0])
      .catch(() => undefined);
    expect(request.mock.calls[0]?.[2]).not.toHaveProperty("params");
    expect(request.mock.calls[1]?.[2]).toMatchObject({ params: { query: { source: "paste" } } });
    request.mockRestore();
  });
});

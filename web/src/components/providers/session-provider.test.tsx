process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { SESSIONS } from "@/lib/api-mock/fixtures/users";

import { SessionProvider, useAppSession } from "./session-provider";

function renderSession(client: QueryClient) {
  return renderHook(() => useAppSession(), {
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>
        <SessionProvider locale="en">{children}</SessionProvider>
      </QueryClientProvider>
    ),
  });
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("SessionProvider (T059)", () => {
  it("exposes identity and role, and nothing else, once the session resolves", async () => {
    const client = new QueryClient();
    const { result } = renderSession(client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.session).toStrictEqual({
      identity: { id: SESSIONS.user.id, email: SESSIONS.user.email },
      role: "user",
    });
    expect(result.current.error).toBeUndefined();
    // The contract's `Session` also carries locale/theme/onboarding (see
    // this file's comment); this context deliberately does not.
    expect(Object.keys(result.current.session ?? {})).toStrictEqual(["identity", "role"]);
  });

  it("carries the admin role when the mock's active session is admin (the positive control nav-items.test.ts relies on)", async () => {
    setMockRole("admin");
    const client = new QueryClient();
    const { result } = renderSession(client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.session?.role).toBe("admin");
    expect(result.current.session?.identity.id).toBe(SESSIONS.admin.id);
  });

  it("surfaces a non-401 error (e.g. the kill switch's 503) distinctly from loading", async () => {
    const { setMockRouteFailure } = await import("@/lib/api-mock");
    setMockRouteFailure("GET /v1/me", { status: 503, code: "paused" });
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const { result } = renderSession(client);

    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });

    expect(result.current.error?.status).toBe(503);
    expect(result.current.session).toBeUndefined();
  });

  it("clears the entire query cache on sign-out — the leak shape: the next person on this browser must not see the previous user's data", async () => {
    const replaceHref = vi.fn();
    const originalLocation = window.location;
    // A bare stand-in, not a spread of the real `Location` (spreading a
    // class instance loses its prototype): signOut only ever assigns
    // `.href`, so that setter is the only member this test needs.
    Object.defineProperty(window, "location", {
      configurable: true,
      value: {
        set href(value: string) {
          replaceHref(value);
        },
      },
    });

    const client = new QueryClient();
    const { result } = renderSession(client);
    await waitFor(() => {
      expect(result.current.isLoading).toBe(false);
    });
    // Touch another cache entry so there is something besides the
    // session query to prove gets cleared too.
    client.setQueryData(["jobs", "list", { probe: true }], { jobs: [] });
    expect(client.getQueryCache().getAll().length).toBeGreaterThan(1);

    // Review cycle 1, item 4: without a mutation actually entering the
    // cache first, `toHaveLength(0)` below would pass against an empty
    // array even with `queryClient.clear()` removed — the exact vacuous
    // shape this mission's non-vacuity rule guards against, for the
    // query cache one line above. Build and run one mutation so there is
    // something for the post-signOut assertion to prove.
    await client
      .getMutationCache()
      .build(client, { mutationFn: () => Promise.resolve("ok") })
      .execute(undefined);
    expect(client.getMutationCache().getAll().length).toBeGreaterThan(0);

    result.current.signOut();

    expect(client.getQueryCache().getAll()).toHaveLength(0);
    expect(client.getMutationCache().getAll()).toHaveLength(0);
    expect(replaceHref).toHaveBeenCalledWith("/en");

    Object.defineProperty(window, "location", { configurable: true, value: originalLocation });
  });
});

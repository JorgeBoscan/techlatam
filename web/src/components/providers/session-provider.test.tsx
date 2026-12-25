process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider, useMutation, useQuery } from "@tanstack/react-query";
import { render, renderHook, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { ApiError } from "@/lib/api-client";
import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { SESSIONS } from "@/lib/api-mock/fixtures/users";
import { resetHostedSessionEnd } from "@/lib/auth/after-logout";
import { clear as clearTokens } from "@/lib/auth/session-tokens";
import { useProfile } from "@/lib/queries/me";

import { SessionProvider, useAppSession } from "./session-provider";

// The waitlist screen composes in the public header, which calls Next's app-router hooks; no router is mounted here.
vi.mock("next/navigation", () => ({
  usePathname: () => "/en/today",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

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
  resetHostedSessionEnd();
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
      identity: { id: SESSIONS.user.id, email: SESSIONS.user.email, name: undefined },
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

  it("mock mode: a ban goes straight to the account-suspended page, with no hosted sign-in address", async () => {
    vi.stubEnv("NEXT_PUBLIC_E2E_MOCK_BUILD", "1");
    localStorage.setItem("tl.e2eSuspended", "1");
    const hrefs: string[] = [];
    const originalLocation = window.location;
    Object.defineProperty(window, "location", {
      configurable: true,
      value: {
        pathname: "/en/today",
        search: "",
        replace(value: string) {
          hrefs.push(value);
        },
      },
    });
    try {
      render(
        <QueryClientProvider client={new QueryClient()}>
          <SessionProvider locale="en">
            <p>the app</p>
          </SessionProvider>
        </QueryClientProvider>,
      );
      await waitFor(() => {
        expect(hrefs).toStrictEqual(["/en/account-suspended"]);
      });
    } finally {
      Object.defineProperty(window, "location", { configurable: true, value: originalLocation });
      localStorage.removeItem("tl.e2eSuspended");
      vi.unstubAllEnvs();
    }
  });
});

describe("SessionProvider in real mode", () => {
  const fetchMock = vi.fn<typeof fetch>();
  const replace = vi.fn();
  const originalLocation = window.location;
  const REFRESH_KEY = "techlatam.refresh_token";
  const me = { id: "u-1", email: "marker@example.test", role: "user", status: "active" };

  function requestUrl(input: Parameters<typeof fetch>[0]): string {
    if (typeof input === "string") return input;
    return input instanceof URL ? input.href : input.url;
  }

  function json(body: unknown, status = 200): Response {
    return new Response(JSON.stringify(body), { status });
  }

  function calls(path: string): [string, RequestInit | undefined][] {
    return fetchMock.mock.calls
      .filter(([url]) => requestUrl(url).endsWith(path))
      .map(([url, init]) => [requestUrl(url), init]);
  }

  function authorization(init: RequestInit | undefined): string | undefined {
    return (init?.headers as Record<string, string> | undefined)?.["Authorization"];
  }

  const RETURN_KEY = "techlatam.return_path";

  /** The hosted logout that returns to `/en/<page>`: the exact address registered on the app client. */
  function logoutTo(page: string): string {
    const logoutUri = encodeURIComponent("https://e2e.test/en/" + page);
    return "https://auth.example.test/logout?client_id=exampleclientid&logout_uri=" + logoutUri;
  }

  /** `window.location` stand-in that records every `replace` call (the hosted session ends by replace, not href). */
  function recordHrefs(pathname = "/en/applications", search = ""): string[] {
    const hrefs: string[] = [];
    replace.mockImplementation((value: string) => hrefs.push(value));
    setLocation(pathname, undefined, search);
    return hrefs;
  }

  function setLocation(pathname = "/en/applications", onHref?: (value: string) => void, search = ""): void {
    const location = { pathname, search, replace };
    if (onHref) Object.defineProperty(location, "href", { set: onHref });
    Object.defineProperty(window, "location", { configurable: true, value: location });
  }

  beforeEach(() => {
    vi.stubEnv("NEXT_PUBLIC_API_MOCK", "0");
    vi.stubEnv("NEXT_PUBLIC_API_BASE_URL", "https://api.e2e.test");
    vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", "auth.example.test");
    vi.stubEnv("NEXT_PUBLIC_COGNITO_CLIENT_ID", "exampleclientid");
    vi.stubEnv("NEXT_PUBLIC_SITE_URL", "https://e2e.test");
    vi.stubGlobal("fetch", fetchMock);
    fetchMock.mockReset();
    replace.mockReset();
    sessionStorage.clear();
    localStorage.clear();
    setLocation();
  });

  afterEach(() => {
    clearTokens();
    Object.defineProperty(window, "location", { configurable: true, value: originalLocation });
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("turns a stored refresh token into an ID token before the first GET /v1/me, and sends that token", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
    fetchMock.mockImplementation((url) =>
      Promise.resolve(
        requestUrl(url).endsWith("/oauth2/token") ? json({ id_token: "id-fresh", expires_in: 3600 }) : json(me),
      ),
    );
    const { result } = renderSession(new QueryClient());

    await waitFor(() => {
      expect(result.current.session?.identity.email).toBe("marker@example.test");
    });
    expect(fetchMock.mock.calls.map(([url]) => requestUrl(url))).toStrictEqual([
      "https://auth.example.test/oauth2/token",
      "https://api.e2e.test/v1/me",
    ]);
    expect(authorization(calls("/v1/me")[0]?.[1])).toBe("Bearer id-fresh");
  });

  it("does not wait on anything, and sends no token, when nothing is stored; the 401 ends the hosted session and sends the person to sign-in and back", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ error: { code: "no_session", message: "no" } }, 401)));
    const hrefs = recordHrefs();
    renderSession(new QueryClient());

    await waitFor(() => {
      expect(hrefs).toStrictEqual([logoutTo("sign-in")]);
    });
    expect(sessionStorage.getItem(RETURN_KEY)).toBe("/en/applications");
    expect(calls("/oauth2/token")).toHaveLength(0);
    expect(authorization(calls("/v1/me")[0]?.[1])).toBeUndefined();
  });

  it("stays 'loading' for the signed-in shell while the 401 is on its way to the hosted logout (the shell's own guard would replace that navigation)", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ error: { code: "no_session", message: "no" } }, 401)));
    const hrefs = recordHrefs();
    const { result } = renderSession(new QueryClient());
    await waitFor(() => {
      expect(hrefs).toHaveLength(1);
    });
    expect(result.current.isLoading).toBe(true);
    expect(result.current.error).toBeUndefined();
  });

  it("keeps the query string in the return path after a 401", async () => {
    const hrefs = recordHrefs("/en/oauth", "?request=abc-123");
    fetchMock.mockImplementation(() => Promise.resolve(json({ error: { code: "no_session", message: "no" } }, 401)));
    renderSession(new QueryClient());

    await waitFor(() => {
      expect(hrefs).toStrictEqual([logoutTo("sign-in")]);
    });
    expect(sessionStorage.getItem(RETURN_KEY)).toBe("/en/oauth?request=abc-123");
  });

  it("clears the stored refresh token and goes to sign-in on a 401 from the API", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
    fetchMock.mockImplementation((url) => {
      // A runaway retry loop must fail an assertion below, not hang the run.
      if (calls("/v1/me").length >= 5) return Promise.reject(new TypeError("runaway retry loop"));
      return Promise.resolve(
        requestUrl(url).endsWith("/oauth2/token")
          ? json({ id_token: "id-fresh", expires_in: 3600 })
          : json({ error: { code: "invalid_token", message: "no" } }, 401),
      );
    });
    const hrefs = recordHrefs();
    renderSession(new QueryClient());

    await waitFor(() => {
      expect(hrefs).toStrictEqual([logoutTo("sign-in")]);
    });
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    expect(sessionStorage.getItem(RETURN_KEY)).toBe("/en/applications");
  });

  describe("a 401 never deletes a newer sign-in from another tab (FR-012, SC-005)", () => {
    /** A runaway retry loop must fail an assertion, not hang the run: past this many API calls the fetch rejects. */
    const MAX_API_CALLS = 5;

    /** The token endpoint names each ID token after its refresh token; /v1/me accepts the ones in `accepted`. */
    function serve(accepted: string[], onApiCall?: () => void): void {
      fetchMock.mockImplementation((url, init) => {
        if (calls("/v1/me").length >= MAX_API_CALLS) return Promise.reject(new TypeError("runaway retry loop"));
        if (requestUrl(url).endsWith("/oauth2/token")) {
          const sent = new URLSearchParams(init?.body as URLSearchParams).get("refresh_token") ?? "";
          return Promise.resolve(json({ id_token: `id-for-${sent}`, expires_in: 3600 }));
        }
        onApiCall?.();
        const ok = accepted.some((token) => authorization(init) === `Bearer id-for-${token}`);
        return Promise.resolve(ok ? json(me) : json({ error: { code: "invalid_token", message: "no" } }, 401));
      });
    }

    it("keeps a newer token another tab stored, adopts it and asks once more, with no redirect", async () => {
      localStorage.setItem(REFRESH_KEY, "refresh-X");
      const hrefs = recordHrefs();
      // Another tab signs in while this tab's first request, made with X's ID token, is in flight.
      serve(["refresh-Y"], () => {
        if (calls("/v1/me").length === 1) localStorage.setItem(REFRESH_KEY, "refresh-Y");
      });
      const { result } = renderSession(new QueryClient());

      await waitFor(() => {
        expect(result.current.session?.identity.email).toBe("marker@example.test");
      });
      expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-Y");
      expect(hrefs).toHaveLength(0);
      expect(calls("/v1/me").map(([, init]) => authorization(init))).toStrictEqual([
        "Bearer id-for-refresh-X",
        "Bearer id-for-refresh-Y",
      ]);
    });

    it("adopts the newer token for a mutation but never replays it: sent once, its error surfaces, the next call is signed in", async () => {
      localStorage.setItem(REFRESH_KEY, "refresh-X");
      const hrefs = recordHrefs();
      const deletes: (string | undefined)[] = [];
      const client = new QueryClient();
      fetchMock.mockImplementation((url, init) => {
        if (deletes.length >= MAX_API_CALLS) return Promise.reject(new TypeError("runaway replay loop"));
        if (requestUrl(url).endsWith("/oauth2/token")) {
          const sent = new URLSearchParams(init?.body as URLSearchParams).get("refresh_token") ?? "";
          return Promise.resolve(json({ id_token: `id-for-${sent}`, expires_in: 3600 }));
        }
        if (init?.method !== "DELETE") return Promise.resolve(json(me));
        deletes.push(authorization(init));
        // Another tab signs in while the first call, made with X's ID token, is in flight.
        if (deletes.length === 1) localStorage.setItem(REFRESH_KEY, "refresh-Y");
        return Promise.resolve(
          authorization(init) === "Bearer id-for-refresh-Y"
            ? new Response(null, { status: 204 })
            : json({ error: { code: "invalid_token", message: "no" } }, 401),
        );
      });
      const { result } = renderHook(
        () => ({
          session: useAppSession(),
          remove: useMutation({
            mutationFn: () => apiClient.request("/v1/me/tokens/{id}", "delete", { params: { path: { id: "t-1" } } }),
          }),
        }),
        {
          wrapper: ({ children }) => (
            <QueryClientProvider client={client}>
              <SessionProvider locale="en">{children}</SessionProvider>
            </QueryClientProvider>
          ),
        },
      );
      await waitFor(() => {
        expect(result.current.session.session).toBeDefined();
      });
      result.current.remove.mutate();

      await waitFor(() => {
        expect(calls("/oauth2/token")).toHaveLength(2); // restore with X, then the adoption of Y
      });
      // The hand-over has finished once a plain read carries the adopted token; a (wrong) replay would be sent by then.
      await waitFor(async () => {
        await apiClient.request("/v1/me", "get");
        expect(authorization(calls("/v1/me").at(-1)?.[1])).toBe("Bearer id-for-refresh-Y");
      });
      expect(deletes).toHaveLength(1);
      expect(result.current.remove.isError).toBe(true);
      expect((result.current.remove.error as ApiError).status).toBe(401);
      expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-Y");
      expect(hrefs).toHaveLength(0);

      result.current.remove.mutate(); // the person tries again, knowingly
      await waitFor(() => {
        expect(result.current.remove.isSuccess).toBe(true);
      });
      expect(deletes).toStrictEqual(["Bearer id-for-refresh-X", "Bearer id-for-refresh-Y"]);
    });

    /** The token endpoint names each ID token after its refresh token; every other call goes to `answer`. */
    function serveWith(answer: (url: string, init: RequestInit | undefined) => Promise<Response> | Response): void {
      fetchMock.mockImplementation((url, init) => {
        if (requestUrl(url).endsWith("/oauth2/token")) {
          const sent = new URLSearchParams(init?.body as URLSearchParams).get("refresh_token") ?? "";
          return Promise.resolve(json({ id_token: `id-for-${sent}`, expires_in: 3600 }));
        }
        return Promise.resolve(answer(requestUrl(url), init));
      });
    }

    const refused = (): Response => json({ error: { code: "invalid_token", message: "no" } }, 401);

    /** Renders the provider around `useProbes`, which gets the live session and may start queries as `on` turns true. */
    function renderWithQueries(useProbes: (signedIn: boolean, on: boolean) => void) {
      const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
      return renderHook(
        ({ on }: { on: boolean }) => {
          useProbes(useAppSession().session !== undefined, on);
        },
        {
          initialProps: { on: false },
          wrapper: ({ children }) => (
            <QueryClientProvider client={client}>
              <SessionProvider locale="en">{children}</SessionProvider>
            </QueryClientProvider>
          ),
        },
      );
    }

    it("does not sign out, and asks again with the newer token, when a request sent with an older token is refused late", async () => {
      localStorage.setItem(REFRESH_KEY, "refresh-X");
      const hrefs = recordHrefs();
      let refuseA: () => void = () => undefined;
      serveWith((url, init) => {
        if (url.endsWith("/v1/me")) return json(me);
        const withX = authorization(init) === "Bearer id-for-refresh-X";
        if (url.endsWith("/v1/me/tokens")) {
          // Request A: held open when it carries X's ID token, answered for the newer one.
          return withX
            ? new Promise<Response>((resolve) => {
                refuseA = () => {
                  resolve(refused());
                };
              })
            : json([]);
        }
        if (!withX) return json({});
        // Request B, also made with X's ID token: another tab has signed in meanwhile, and B is refused.
        localStorage.setItem(REFRESH_KEY, "refresh-Y");
        return refused();
      });
      let a: { isSuccess: boolean } | undefined;
      let b: { isSuccess: boolean } | undefined;
      const { rerender } = renderWithQueries((signedIn, on) => {
        a = useQuery({
          queryKey: ["a"],
          enabled: signedIn,
          queryFn: () => apiClient.request("/v1/me/tokens", "get"),
        });
        b = useQuery({ queryKey: ["b"], enabled: on, queryFn: () => apiClient.request("/v1/me/profile", "get") });
      });
      await waitFor(() => {
        expect(calls("/v1/me/tokens")).toHaveLength(1); // A is in flight with X's ID token
      });
      rerender({ on: true });
      await waitFor(() => {
        expect(b?.isSuccess).toBe(true); // B's refusal made the tab adopt Y, and B was asked again with it
      });

      refuseA(); // A's refusal arrives late: it belongs to X, which this tab no longer uses
      await waitFor(() => {
        expect(a?.isSuccess).toBe(true);
      });
      expect(hrefs).toHaveLength(0);
      expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-Y");
      expect(calls("/v1/me/tokens").map(([, init]) => authorization(init))).toStrictEqual([
        "Bearer id-for-refresh-X",
        "Bearer id-for-refresh-Y",
      ]);
    });

    it("never asks again for a cached query that is not a GET: the newer token is adopted, the request is sent once", async () => {
      localStorage.setItem(REFRESH_KEY, "refresh-X");
      const hrefs = recordHrefs();
      const posts: (string | undefined)[] = [];
      serveWith((url, init) => {
        if (!url.endsWith("/v1/me/pause")) return json(me);
        posts.push(authorization(init));
        if (posts.length > 1) return new Response(null, { status: 204 });
        // Another tab signs in while the first call, made with X's ID token, is in flight.
        localStorage.setItem(REFRESH_KEY, "refresh-Y");
        return refused();
      });
      let query: { isError: boolean } | undefined;
      const { rerender } = renderWithQueries((_signedIn, on) => {
        query = useQuery({
          queryKey: ["pause"],
          enabled: on,
          queryFn: () => apiClient.request("/v1/me/pause", "post"),
        });
      });
      await waitFor(() => {
        expect(calls("/oauth2/token")).toHaveLength(1);
      });
      rerender({ on: true });

      await waitFor(() => {
        expect(calls("/oauth2/token")).toHaveLength(2); // restore with X, then the adoption of Y
      });
      // The hand-over has finished once a plain read carries the adopted token; a (wrong) replay would be sent by then.
      await waitFor(async () => {
        await apiClient.request("/v1/me", "get");
        expect(authorization(calls("/v1/me").at(-1)?.[1])).toBe("Bearer id-for-refresh-Y");
      });
      expect(posts).toStrictEqual(["Bearer id-for-refresh-X"]);
      expect(query?.isError).toBe(true);
      expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-Y");
      expect(hrefs).toHaveLength(0);
    });

    it("removes the token and goes to sign-in when the stored token is the one this tab used", async () => {
      localStorage.setItem(REFRESH_KEY, "refresh-X");
      const hrefs = recordHrefs();
      serve([]);
      renderSession(new QueryClient());

      await waitFor(() => {
        expect(hrefs).toStrictEqual([logoutTo("sign-in")]);
      });
      expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
      expect(calls("/v1/me")).toHaveLength(1);
    });

    it("signs out on a second 401, after adopting the newer token (one retry, no loop)", async () => {
      localStorage.setItem(REFRESH_KEY, "refresh-X");
      const hrefs = recordHrefs();
      serve([], () => {
        if (calls("/v1/me").length === 1) localStorage.setItem(REFRESH_KEY, "refresh-Y");
      });
      renderSession(new QueryClient());

      await waitFor(() => {
        expect(hrefs).toStrictEqual([logoutTo("sign-in")]);
      });
      expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
      expect(calls("/v1/me")).toHaveLength(2);
      expect(calls("/v1/me").map(([, init]) => authorization(init))).toStrictEqual([
        "Bearer id-for-refresh-X",
        "Bearer id-for-refresh-Y",
      ]);
    });
  });

  it("goes to sign-in when the refresh token is rejected", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
    fetchMock.mockImplementation((url) =>
      Promise.resolve(requestUrl(url).endsWith("/oauth2/token") ? json({ error: "invalid_grant" }, 400) : json(me)),
    );
    const hrefs = recordHrefs();
    renderSession(new QueryClient());

    await waitFor(() => {
      expect(hrefs).toStrictEqual([logoutTo("sign-in")]);
    });
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    expect(sessionStorage.getItem(RETURN_KEY)).toBe("/en/applications");
  });

  it("does not redirect again when it is already on the sign-in page", async () => {
    const hrefs = recordHrefs("/en/sign-in");
    fetchMock.mockImplementation(() => Promise.resolve(json({ error: { code: "no_session", message: "no" } }, 401)));
    const { result } = renderSession(new QueryClient());
    await waitFor(() => {
      expect(result.current.error?.status).toBe(401);
    });
    expect(replace).not.toHaveBeenCalled();
    expect(hrefs).toHaveLength(0); // no hosted logout either: that would loop through this page forever
    expect(sessionStorage.getItem(RETURN_KEY)).toBeNull();
  });

  it("signs out: clears the cache, the refresh token and the API token, then goes to the hosted logout", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
    fetchMock.mockImplementation((url) =>
      Promise.resolve(
        requestUrl(url).endsWith("/oauth2/token") ? json({ id_token: "id-fresh", expires_in: 3600 }) : json(me),
      ),
    );
    const hrefs: string[] = [];
    setLocation("/en/applications", (value) => hrefs.push(value));
    const client = new QueryClient();
    const { result } = renderSession(client);
    await waitFor(() => {
      expect(result.current.session).toBeDefined();
    });
    expect(client.getQueryCache().getAll().length).toBeGreaterThan(0);

    result.current.signOut();

    expect(client.getQueryCache().getAll()).toHaveLength(0);
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    expect(hrefs).toStrictEqual([
      "https://auth.example.test/logout?client_id=exampleclientid&logout_uri=https%3A%2F%2Fe2e.test%2F",
    ]);
    // A call made now carries no token.
    fetchMock.mockClear();
    const { apiClient } = await import("@/lib/api-client");
    await apiClient.request("/v1/me", "get");
    expect(authorization(fetchMock.mock.calls[0]?.[1])).toBeUndefined();
  });

  function renderApp(client: QueryClient, child: React.ReactNode): void {
    render(
      <QueryClientProvider client={client}>
        <SessionProvider locale="en">{child}</SessionProvider>
      </QueryClientProvider>,
    );
  }

  it("shows the waitlist, with the person's own email, instead of the app for a waitlisted session", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json({ ...me, status: "waitlist" })));
    renderApp(new QueryClient(), <p>the app</p>);
    expect(await screen.findByRole("heading", { name: "Thanks for signing up" })).not.toBeNull();
    expect(screen.queryByText("the app")).toBeNull();
    expect(screen.getByText(/marker@example\.test/)).not.toBeNull();
  });

  it("shows nothing but the person's own email from the session on the waitlist screen", async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(
        json({ ...me, id: "u-secret-id", status: "waitlist", role: "admin", otherEmail: "x@example.test" }),
      ),
    );
    renderApp(new QueryClient(), <p>the app</p>);
    await screen.findByRole("heading", { name: "Thanks for signing up" });
    const text = screen.getByRole("main").textContent;
    expect(text).toContain("marker@example.test");
    for (const leaked of ["u-secret-id", "x@example.test", "admin"]) expect(text).not.toContain(leaked);
  });

  it("shows the app for an active session", async () => {
    fetchMock.mockImplementation(() => Promise.resolve(json(me)));
    renderApp(new QueryClient(), <p>the app</p>);
    expect(await screen.findByText("the app")).not.toBeNull();
    expect(screen.queryByRole("heading", { name: "Thanks for signing up" })).toBeNull();
  });

  it("reads the session again, and shows the waitlist, when another route refuses with 403 waitlisted", async () => {
    let meCalls = 0;
    fetchMock.mockImplementation((url) => {
      if (requestUrl(url).endsWith("/v1/me")) {
        meCalls += 1;
        return Promise.resolve(json({ ...me, status: meCalls === 1 ? "active" : "waitlist" }));
      }
      return Promise.resolve(json({ error: { code: "waitlisted", message: "on the waitlist" } }, 403));
    });
    function Probe(): React.ReactElement {
      useProfile();
      return <p>the app</p>;
    }
    renderApp(new QueryClient({ defaultOptions: { queries: { retry: false } } }), <Probe />);
    expect(await screen.findByRole("heading", { name: "Thanks for signing up" })).not.toBeNull();
    expect(screen.queryByText("the app")).toBeNull();
  });

  it("shows the suspended notice, and nothing of the app, when the session answers 403 account_suspended", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
    // After a few reads the stand-in stops answering, so a loop of re-reads fails the count below instead of exhausting memory.
    fetchMock.mockImplementation((url) => {
      if (requestUrl(url).endsWith("/oauth2/token"))
        return Promise.resolve(json({ id_token: "id-fresh", expires_in: 3600 }));
      if (calls("/v1/me").length > 3) return new Promise<Response>(() => undefined);
      return Promise.resolve(json({ error: { code: "account_suspended", message: "suspended" } }, 403));
    });
    renderApp(new QueryClient(), <p>the app</p>);
    expect(await screen.findByRole("heading", { name: "This account is suspended" })).not.toBeNull();
    expect(screen.queryByText("the app")).toBeNull();
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(calls("/v1/me")).toHaveLength(1); // the refusal is the answer; it is not read again
    // Signed out in this browser: no refresh token is kept, and no sign-in redirect hides the notice.
    await waitFor(() => {
      expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    });
    // The only navigation is the hosted sign-out back to the suspended page, never a sign-in redirect hiding the notice.
    expect(replace.mock.calls).toStrictEqual([[logoutTo("account-suspended")]]);
    expect(screen.getByRole("main").textContent).not.toContain("marker@example.test");
  });

  it("ends the hosted session on a ban: the suspended session read goes to the hosted logout, which returns to the account-suspended page", async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(json({ error: { code: "account_suspended", message: "suspended" } }, 403)),
    );
    const hrefs = recordHrefs();
    renderApp(new QueryClient(), <p>the app</p>);
    await waitFor(() => {
      expect(hrefs).toStrictEqual([logoutTo("account-suspended")]);
    });
    expect(sessionStorage.getItem(RETURN_KEY)).toBeNull();
  });

  it("does not follow a 403 account_inactive (a paused account keeps its session to reactivate)", async () => {
    fetchMock.mockImplementation(() =>
      Promise.resolve(json({ error: { code: "account_inactive", message: "paused" } }, 403)),
    );
    const hrefs = recordHrefs();
    const { result } = renderSession(new QueryClient());
    await waitFor(() => {
      expect(result.current.error?.code).toBe("account_inactive");
    });
    expect(hrefs).toHaveLength(0);
    expect(replace).not.toHaveBeenCalled();
  });

  it("reads the session again, and shows the paused banner, when another route refuses with 403 account_inactive", async () => {
    let meCalls = 0;
    fetchMock.mockImplementation((url) => {
      if (requestUrl(url).endsWith("/v1/me")) {
        meCalls += 1;
        // After a few reads the stand-in stops answering, so a loop of re-reads fails the count below, not the memory.
        if (meCalls > 3) return new Promise<Response>(() => undefined);
        return Promise.resolve(json({ ...me, status: meCalls === 1 ? "active" : "paused" }));
      }
      return Promise.resolve(json({ error: { code: "account_inactive", message: "paused" } }, 403));
    });
    function Probe(): React.ReactElement {
      useProfile();
      return <p>the app</p>;
    }
    renderApp(new QueryClient({ defaultOptions: { queries: { retry: false } } }), <Probe />);
    expect(await screen.findByTestId("paused-banner")).not.toBeNull();
    expect(screen.getByText("the app")).not.toBeNull();
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(meCalls).toBe(2); // the first read, then the one re-read after the refusal
  });

  it("reads the session again, and shows the notice, when another route refuses with 403 account_suspended", async () => {
    let meCalls = 0;
    fetchMock.mockImplementation((url) => {
      if (requestUrl(url).endsWith("/v1/me")) {
        meCalls += 1;
        // After a few reads the stand-in stops answering, so a loop of re-reads fails the count below, not the memory.
        if (meCalls > 3) return new Promise<Response>(() => undefined);
        return Promise.resolve(
          meCalls === 1 ? json(me) : json({ error: { code: "account_suspended", message: "suspended" } }, 403),
        );
      }
      return Promise.resolve(json({ error: { code: "account_suspended", message: "suspended" } }, 403));
    });
    function Probe(): React.ReactElement {
      useProfile();
      return <p>the app</p>;
    }
    renderApp(new QueryClient({ defaultOptions: { queries: { retry: false } } }), <Probe />);
    expect(await screen.findByRole("heading", { name: "This account is suspended" })).not.toBeNull();
    expect(screen.queryByText("the app")).toBeNull();
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(meCalls).toBe(2); // the first read, then the one re-read; the refusal is the answer and is not read again
  });
});

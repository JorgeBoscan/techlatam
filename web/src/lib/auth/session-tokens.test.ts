import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { setSessionToken } from "@/lib/api-client";

import { adopt, clear, exchangeCode, followOtherTabs, restore, setOnSessionLost } from "./session-tokens";

vi.mock("@/lib/api-client", () => ({ setSessionToken: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
const REFRESH_KEY = "techlatam.refresh_token";

function tokenResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function lastBody(): URLSearchParams {
  const init = fetchMock.mock.calls.at(-1)?.[1];
  return new URLSearchParams(init?.body as URLSearchParams);
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", "auth.example.test");
  vi.stubEnv("NEXT_PUBLIC_COGNITO_CLIENT_ID", "exampleclientid");
  vi.stubGlobal("fetch", fetchMock);
  sessionStorage.clear();
  localStorage.clear();
  vi.mocked(setSessionToken).mockClear();
  fetchMock.mockReset();
  setOnSessionLost(undefined);
});

afterEach(() => {
  clear();
  vi.useRealTimers();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

describe("adopt", () => {
  it("hands the ID token to the API client and keeps only the refresh token, in localStorage (v0-29)", () => {
    const setItem = vi.spyOn(Storage.prototype, "setItem");
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    expect(setSessionToken).toHaveBeenCalledWith("id-1");
    expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-1");
    // Nothing else is persisted, in either storage area: the ID token is memory-only.
    expect(setItem).toHaveBeenCalledTimes(1);
    expect(JSON.stringify(localStorage)).not.toContain("id-1");
    expect(JSON.stringify(sessionStorage)).toBe("{}");
    expect(document.cookie).toBe("");
  });

  it("refreshes 60 seconds before expiry with the refresh_token grant, then adopts the new ID token and keeps the refresh token", async () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    fetchMock.mockResolvedValue(tokenResponse({ id_token: "id-2", expires_in: 3600 }));

    await vi.advanceTimersByTimeAsync(3540_000 - 1);
    expect(fetchMock).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock.mock.calls[0]?.[0]).toBe("https://auth.example.test/oauth2/token");
    expect(Object.fromEntries(lastBody())).toStrictEqual({
      grant_type: "refresh_token",
      refresh_token: "refresh-1",
      client_id: "exampleclientid",
    });
    expect(setSessionToken).toHaveBeenLastCalledWith("id-2");
    expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-1");
  });

  it("schedules the next refresh from the new token's expiry", async () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 100 });
    fetchMock.mockResolvedValue(tokenResponse({ id_token: "id-2", expires_in: 100 }));
    await vi.advanceTimersByTimeAsync(40_000);
    await vi.advanceTimersByTimeAsync(40_000);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });
});

describe("clear", () => {
  it("cancels the timer, removes the refresh token and unsets the API client's token", async () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    clear();
    expect(setSessionToken).toHaveBeenLastCalledWith(undefined);
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    await vi.advanceTimersByTimeAsync(7200_000);
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe("clear", () => {
  it("leaves an unfinished sign-in alone (the pending PKCE entry stays in sessionStorage)", () => {
    sessionStorage.setItem("techlatam.pending_sign_in", "{}");
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    clear();
    expect(sessionStorage.getItem("techlatam.pending_sign_in")).toBe("{}");
  });
});

describe("stay signed in across tabs (v0-29)", () => {
  it("moves a refresh token an older build left in sessionStorage to localStorage, once", async () => {
    sessionStorage.setItem(REFRESH_KEY, "refresh-old");
    fetchMock.mockResolvedValue(tokenResponse({ id_token: "id-9", expires_in: 3600 }));
    await restore();
    expect(lastBody().get("refresh_token")).toBe("refresh-old");
    expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-old");
    expect(sessionStorage.getItem(REFRESH_KEY)).toBeNull();
  });

  it("follows a sign-out in another tab: forgets the session here and reports it lost", async () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    const lost = vi.fn();
    setOnSessionLost(lost);
    const stop = followOtherTabs();
    localStorage.removeItem(REFRESH_KEY);
    window.dispatchEvent(new StorageEvent("storage", { key: REFRESH_KEY, oldValue: "refresh-1", newValue: null }));
    expect(lost).toHaveBeenCalledTimes(1);
    expect(setSessionToken).toHaveBeenLastCalledWith(undefined);
    await vi.advanceTimersByTimeAsync(7200_000);
    expect(fetchMock).not.toHaveBeenCalled();
    stop();
  });

  it("ignores other keys and another tab signing in", () => {
    const lost = vi.fn();
    setOnSessionLost(lost);
    const stop = followOtherTabs();
    window.dispatchEvent(new StorageEvent("storage", { key: "other", newValue: null }));
    window.dispatchEvent(new StorageEvent("storage", { key: REFRESH_KEY, newValue: "refresh-2" }));
    expect(lost).not.toHaveBeenCalled();
    stop();
  });
});

describe("restore", () => {
  it("does nothing when no refresh token is stored", async () => {
    await restore();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(setSessionToken).not.toHaveBeenCalled();
  });

  it("refreshes a stored refresh token before the first API call and adopts the result", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
    fetchMock.mockResolvedValue(tokenResponse({ id_token: "id-9", expires_in: 3600 }));
    await restore();
    expect(lastBody().get("grant_type")).toBe("refresh_token");
    expect(setSessionToken).toHaveBeenCalledWith("id-9");
  });

  it("sends no token request when a valid token with its renewal scheduled is already held (public to app page)", async () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    await restore();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("refreshes when the timer is still set but the ID token has expired (a slept laptop, a suspended tab)", async () => {
    vi.setSystemTime(new Date("2026-12-26T10:00:00Z"));
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    vi.setSystemTime(new Date("2026-12-26T12:00:00Z")); // timers not run: the renewal never fired
    fetchMock.mockResolvedValue(tokenResponse({ id_token: "id-2", expires_in: 3600 }));
    await restore();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(lastBody().get("grant_type")).toBe("refresh_token");
  });

  it("refreshes again once the session was cleared (no timer left)", async () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    clear();
    localStorage.setItem(REFRESH_KEY, "refresh-2");
    fetchMock.mockResolvedValue(tokenResponse({ id_token: "id-2", expires_in: 3600 }));
    await restore();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("runs one refresh for two calls made together", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
    fetchMock.mockResolvedValue(tokenResponse({ id_token: "id-9", expires_in: 3600 }));
    await Promise.all([restore(), restore()]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it.each([
    ["a rejected refresh token", () => fetchMock.mockResolvedValue(tokenResponse({ error: "invalid_grant" }, 400))],
    ["two network failures in a row", () => fetchMock.mockRejectedValue(new TypeError("offline"))],
    ["a response without an ID token", () => fetchMock.mockResolvedValue(tokenResponse({ expires_in: 3600 }))],
  ])("clears everything and reports the lost session after %s", async (_name, arrange) => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
    const lost = vi.fn();
    setOnSessionLost(lost);
    arrange();
    const done = restore();
    await vi.advanceTimersByTimeAsync(10_000);
    await done;
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    expect(setSessionToken).toHaveBeenLastCalledWith(undefined);
    expect(lost).toHaveBeenCalledTimes(1);
  });

  it("clears and reports when a scheduled refresh fails", async () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    const lost = vi.fn();
    setOnSessionLost(lost);
    fetchMock.mockResolvedValue(tokenResponse({}, 401));
    await vi.advanceTimersByTimeAsync(3540_000);
    expect(lost).toHaveBeenCalledTimes(1);
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
  });
});

describe("a failed refresh never deletes a newer sign-in from another tab (FR-012, SC-005)", () => {
  /** Answers by the refresh token sent: the ones in `ok` get an ID token named after them, the rest a 400. */
  function answerBy(ok: string[], beforeAnswer?: () => void): void {
    fetchMock.mockImplementation((_url, init) => {
      beforeAnswer?.();
      const sent = new URLSearchParams(init?.body as URLSearchParams).get("refresh_token") ?? "";
      return Promise.resolve(
        ok.includes(sent) ? tokenResponse({ id_token: `id-for-${sent}`, expires_in: 3600 }) : tokenResponse({}, 400),
      );
    });
  }

  it("keeps the newer token, reports nothing lost and carries on with it when the old one is refused", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-X");
    const lost = vi.fn();
    setOnSessionLost(lost);
    // Another tab signs in while this tab's refresh with X is in flight.
    answerBy(["refresh-Y"], () => {
      localStorage.setItem(REFRESH_KEY, "refresh-Y");
    });
    await restore();
    expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-Y");
    expect(lost).not.toHaveBeenCalled();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(lastBody().get("refresh_token")).toBe("refresh-Y");
    expect(setSessionToken).toHaveBeenLastCalledWith("id-for-refresh-Y");
    expect(setSessionToken).not.toHaveBeenCalledWith(undefined);
  });

  it("does the same for a scheduled refresh", async () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-X", expires_in: 3600 });
    const lost = vi.fn();
    setOnSessionLost(lost);
    answerBy(["refresh-Y"], () => {
      localStorage.setItem(REFRESH_KEY, "refresh-Y");
    });
    await vi.advanceTimersByTimeAsync(3540_000);
    expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-Y");
    expect(lost).not.toHaveBeenCalled();
    expect(setSessionToken).toHaveBeenLastCalledWith("id-for-refresh-Y");
  });

  it("does the same when the failure is a network error and the retry finds a newer token", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-X");
    const lost = vi.fn();
    setOnSessionLost(lost);
    fetchMock.mockRejectedValueOnce(new TypeError("offline"));
    fetchMock.mockImplementation((_url, init) => {
      localStorage.setItem(REFRESH_KEY, "refresh-Y");
      const sent = new URLSearchParams(init?.body as URLSearchParams).get("refresh_token");
      return Promise.resolve(
        sent === "refresh-Y" ? tokenResponse({ id_token: "id-Y", expires_in: 3600 }) : tokenResponse({}, 400),
      );
    });
    const done = restore();
    await vi.advanceTimersByTimeAsync(10_000);
    await done;
    expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-Y");
    expect(lost).not.toHaveBeenCalled();
    expect(setSessionToken).toHaveBeenLastCalledWith("id-Y");
  });

  it("removes the token and reports the session lost when the stored token is the one that failed", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-X");
    const lost = vi.fn();
    setOnSessionLost(lost);
    answerBy([]);
    await restore();
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    expect(setSessionToken).toHaveBeenLastCalledWith(undefined);
    expect(lost).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("clears the newer token too, once, when it is refused as well", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-X");
    const lost = vi.fn();
    setOnSessionLost(lost);
    answerBy([], () => {
      localStorage.setItem(REFRESH_KEY, "refresh-Y");
    });
    await restore();
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    expect(lost).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("reports the session lost when another tab signed out meanwhile (nothing stored)", async () => {
    localStorage.setItem(REFRESH_KEY, "refresh-X");
    const lost = vi.fn();
    setOnSessionLost(lost);
    answerBy([], () => {
      localStorage.removeItem(REFRESH_KEY);
    });
    await restore();
    expect(lost).toHaveBeenCalledTimes(1);
    expect(setSessionToken).toHaveBeenLastCalledWith(undefined);
  });

  it("a deliberate sign-out still clears whatever is stored, unconditionally", () => {
    adopt({ id_token: "id-1", refresh_token: "refresh-X", expires_in: 3600 });
    localStorage.setItem(REFRESH_KEY, "refresh-Y");
    clear();
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
    expect(setSessionToken).toHaveBeenLastCalledWith(undefined);
  });
});

describe("refresh after a network error (FR-014, SC-007)", () => {
  const fresh = (): Response => tokenResponse({ id_token: "id-9", expires_in: 3600 });

  async function restoreAndWait(): Promise<void> {
    const done = restore();
    await vi.advanceTimersByTimeAsync(10_000);
    await done;
  }

  beforeEach(() => {
    localStorage.setItem(REFRESH_KEY, "refresh-1");
  });

  it("waits 2 s before the one retry, and makes no third call", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("offline")).mockResolvedValue(fresh());
    const done = restore();
    await vi.advanceTimersByTimeAsync(1_999);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(60_000);
    await done;
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("retries once after a network error and stays signed in when the retry works", async () => {
    const lost = vi.fn();
    setOnSessionLost(lost);
    fetchMock.mockRejectedValueOnce(new TypeError("offline")).mockResolvedValue(fresh());
    await restoreAndWait();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(lost).not.toHaveBeenCalled();
    expect(setSessionToken).toHaveBeenLastCalledWith("id-9");
    expect(localStorage.getItem(REFRESH_KEY)).toBe("refresh-1");
  });

  it("makes exactly two token calls, then signs out, when the network keeps failing", async () => {
    const lost = vi.fn();
    setOnSessionLost(lost);
    fetchMock.mockRejectedValue(new TypeError("offline"));
    await restoreAndWait();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(lost).toHaveBeenCalledTimes(1);
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
  });

  it.each([400, 401])("signs out at once, with one token call, on a definitive %i", async (status) => {
    const lost = vi.fn();
    setOnSessionLost(lost);
    fetchMock.mockResolvedValue(tokenResponse({ error: "invalid_grant" }, status));
    await restoreAndWait();
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(lost).toHaveBeenCalledTimes(1);
    expect(localStorage.getItem(REFRESH_KEY)).toBeNull();
  });

  it("signs out without a retry when the network works on the retry but Cognito then refuses", async () => {
    const lost = vi.fn();
    setOnSessionLost(lost);
    fetchMock.mockRejectedValueOnce(new TypeError("offline")).mockResolvedValue(tokenResponse({}, 400));
    await restoreAndWait();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(lost).toHaveBeenCalledTimes(1);
  });

  it("retries a scheduled refresh once too", async () => {
    localStorage.clear();
    adopt({ id_token: "id-1", refresh_token: "refresh-1", expires_in: 3600 });
    fetchMock.mockRejectedValueOnce(new TypeError("offline")).mockResolvedValue(fresh());
    await vi.advanceTimersByTimeAsync(3540_000 + 10_000);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(setSessionToken).toHaveBeenLastCalledWith("id-9");
  });

  it("writes nothing to the console", async () => {
    const spies = (["log", "info", "warn", "error", "debug"] as const).map((m) =>
      vi.spyOn(console, m).mockImplementation(() => undefined),
    );
    fetchMock.mockRejectedValueOnce(new TypeError("offline")).mockResolvedValue(tokenResponse({}, 400));
    await restoreAndWait();
    for (const spy of spies) expect(spy).not.toHaveBeenCalled();
  });
});

describe("exchangeCode", () => {
  it("posts the authorization_code grant as form data and returns the tokens", async () => {
    fetchMock.mockResolvedValue(tokenResponse({ id_token: "id-1", refresh_token: "r-1", expires_in: 3600 }));
    const config = {
      domain: "auth.example.test",
      clientId: "exampleclientid",
      redirectUri: "https://e2e.test/auth/callback",
      logoutUri: "https://e2e.test/",
    };
    const tokens = await exchangeCode(config, { code: "the-code", codeVerifier: "the-verifier" });
    expect(tokens.id_token).toBe("id-1");
    const init = fetchMock.mock.calls[0]?.[1];
    expect((init?.headers as Record<string, string>)["Content-Type"]).toBe("application/x-www-form-urlencoded");
    expect(Object.fromEntries(lastBody())).toStrictEqual({
      grant_type: "authorization_code",
      client_id: "exampleclientid",
      code: "the-code",
      redirect_uri: "https://e2e.test/auth/callback",
      code_verifier: "the-verifier",
    });
  });

  it("never retries a network failure: an authorization code is single-use", async () => {
    fetchMock.mockRejectedValue(new TypeError("offline"));
    const config = { domain: "auth.example.test", clientId: "c", redirectUri: "r", logoutUri: "l" };
    await expect(exchangeCode(config, { code: "c1", codeVerifier: "v" })).rejects.toThrow();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("fails without echoing the response body", async () => {
    fetchMock.mockResolvedValue(tokenResponse({ error: "invalid_grant", error_description: "secret-code-1" }, 400));
    const config = { domain: "auth.example.test", clientId: "c", redirectUri: "r", logoutUri: "l" };
    await expect(exchangeCode(config, { code: "secret-code-1", codeVerifier: "v" })).rejects.toThrow(
      /^token request failed$/,
    );
  });
});

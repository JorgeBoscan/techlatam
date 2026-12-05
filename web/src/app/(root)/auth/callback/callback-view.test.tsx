import { render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type MockInstance, vi } from "vitest";

import { setSessionToken } from "@/lib/api-client";
import { savePending } from "@/lib/auth/pending";

import { CallbackView } from "./callback-view";

vi.mock("@/lib/api-client", () => ({ setSessionToken: vi.fn() }));

const fetchMock = vi.fn<typeof fetch>();
const replace = vi.fn();
const originalLocation = window.location;

const SECRETS = ["the-code", "id-token-secret", "refresh-token-secret", "the-verifier", "the-state"];

function setQuery(search: string): void {
  Object.defineProperty(window, "location", {
    configurable: true,
    value: { search, pathname: "/auth/callback", replace },
  });
}

function pending(returnPath = "/es/applications"): void {
  savePending({ verifier: "the-verifier", state: "the-state", returnPath, locale: "es" });
}

function tokensOk(): void {
  fetchMock.mockResolvedValue(
    new Response(
      JSON.stringify({ id_token: "id-token-secret", refresh_token: "refresh-token-secret", expires_in: 3600 }),
    ),
  );
}

let replaceState: MockInstance;
let consoleSpies: MockInstance[];

beforeEach(() => {
  vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", "auth.example.test");
  vi.stubEnv("NEXT_PUBLIC_COGNITO_CLIENT_ID", "exampleclientid");
  vi.stubEnv("NEXT_PUBLIC_SITE_URL", "https://e2e.test");
  vi.stubGlobal("fetch", fetchMock);
  sessionStorage.clear();
  fetchMock.mockReset();
  replace.mockReset();
  vi.mocked(setSessionToken).mockClear();
  replaceState = vi.spyOn(window.history, "replaceState");
  consoleSpies = (["log", "info", "warn", "error", "debug"] as const).map((method) => vi.spyOn(console, method));
});

afterEach(() => {
  Object.defineProperty(window, "location", { configurable: true, value: originalLocation });
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("auth callback page", () => {
  it("exchanges the code, adopts the tokens, deletes the verifier and state, strips the URL and goes to the return path", async () => {
    pending();
    setQuery("?code=the-code&state=the-state");
    tokensOk();
    render(<CallbackView />);

    await waitFor(() => {
      expect(replace).toHaveBeenCalledWith("/es/applications");
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const body = new URLSearchParams(fetchMock.mock.calls[0]?.[1]?.body as URLSearchParams);
    expect(body.get("code")).toBe("the-code");
    expect(body.get("code_verifier")).toBe("the-verifier");
    expect(body.get("redirect_uri")).toBe("https://e2e.test/auth/callback");
    expect(setSessionToken).toHaveBeenCalledWith("id-token-secret");
    // Only the refresh token and the one-time sign-in mark remain in sessionStorage: no verifier, no state.
    expect(sessionStorage).toHaveLength(2);
    expect(sessionStorage.getItem("techlatam.refresh_token")).toBe("refresh-token-secret");
    expect(sessionStorage.getItem("techlatam.just-signed-in")).toBe("1");
    expect(JSON.stringify(sessionStorage)).not.toMatch(/the-verifier|the-state/);
    expect(replaceState).toHaveBeenCalledWith(null, "", "/auth/callback");
  });

  it.each([
    ["a different state", "?code=the-code&state=another-state"],
    ["no state", "?code=the-code"],
    ["an empty state", "?code=the-code&state="],
  ])("refuses %s and never exchanges the code", async (_name, search) => {
    pending();
    setQuery(search);
    tokensOk();
    render(<CallbackView />);

    expect(await screen.findByRole("heading", { level: 1 })).not.toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(setSessionToken).not.toHaveBeenCalled();
    expect(replace).not.toHaveBeenCalled();
    expect(sessionStorage).toHaveLength(0);
  });

  it("refuses when this tab stored nothing (a reload after sign-in, or a link opened elsewhere)", async () => {
    setQuery("?code=the-code&state=the-state");
    tokensOk();
    render(<CallbackView />);
    expect(await screen.findByRole("heading", { level: 1 })).not.toBeNull();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("shows a friendly message and a way back, in the saved language, when the hosted UI returns an error", async () => {
    pending();
    setQuery("?error=access_denied&error_description=secret-detail&state=the-state");
    render(<CallbackView />);

    const link = await screen.findByRole("link", { name: "Intentar de nuevo" });
    expect(link.getAttribute("href")).toBe("/es/sign-in");
    expect(fetchMock).not.toHaveBeenCalled();
    expect(document.body.textContent).not.toContain("secret-detail");
    expect(sessionStorage).toHaveLength(0);
  });

  it("uses the default language when nothing was saved", async () => {
    setQuery("?error=access_denied");
    render(<CallbackView />);
    const link = await screen.findByRole("link", { name: "Try again" });
    expect(link.getAttribute("href")).toBe("/en/sign-in");
  });

  it("shows the message and keeps no token when the token exchange fails", async () => {
    pending();
    setQuery("?code=the-code&state=the-state");
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ error: "invalid_grant" }), { status: 400 }));
    render(<CallbackView />);

    expect(await screen.findByRole("heading", { level: 1 })).not.toBeNull();
    expect(setSessionToken).not.toHaveBeenCalled();
    expect(sessionStorage).toHaveLength(0);
    expect(replace).not.toHaveBeenCalled();
    expect(replaceState).toHaveBeenCalledWith(null, "", "/auth/callback");
  });

  it("does not follow a return path that points off the site", async () => {
    pending("https://evil.example/steal");
    setQuery("?code=the-code&state=the-state");
    tokensOk();
    render(<CallbackView />);
    await waitFor(() => {
      expect(replace).toHaveBeenCalledWith("/es/today");
    });
  });

  it("writes no token, code, verifier or state to the console on success", async () => {
    pending();
    setQuery("?code=the-code&state=the-state");
    tokensOk();
    render(<CallbackView />);
    await waitFor(() => {
      expect(replace).toHaveBeenCalled();
    });
    const logged = JSON.stringify(consoleSpies.flatMap((spy) => spy.mock.calls));
    for (const secret of SECRETS) expect(logged).not.toContain(secret);
    expect(consoleSpies.every((spy) => spy.mock.calls.length === 0)).toBe(true);
  });

  it("writes nothing to the console when the state does not match", async () => {
    pending();
    setQuery("?code=the-code&state=nope");
    tokensOk();
    render(<CallbackView />);
    await screen.findByRole("heading", { level: 1 });
    expect(consoleSpies.every((spy) => spy.mock.calls.length === 0)).toBe(true);
  });

  it("strips the code and state from the address BEFORE the token request is made", async () => {
    pending();
    setQuery("?code=the-code&state=the-state");
    tokensOk();
    render(<CallbackView />);
    await waitFor(() => {
      expect(replace).toHaveBeenCalled();
    });
    expect(replaceState).toHaveBeenCalledWith(null, "", "/auth/callback");
    const stripped = replaceState.mock.invocationCallOrder[0] ?? Infinity;
    const exchanged = fetchMock.mock.invocationCallOrder[0] ?? -Infinity;
    expect(stripped).toBeLessThan(exchanged);
  });

  it.each([
    ["a state that does not match", "?code=the-code&state=nope"],
    ["an error from the hosted sign-in", "?error=access_denied&error_description=secret-detail&state=the-state"],
    ["no code", "?state=the-state"],
  ])("strips the query from the address on %s, not only on success", async (_name, search) => {
    pending();
    setQuery(search);
    tokensOk();
    render(<CallbackView />);
    await screen.findByRole("heading", { level: 1 });
    expect(replaceState).toHaveBeenCalledWith(null, "", "/auth/callback");
  });

  it("strips the query when this tab stored nothing", async () => {
    setQuery("?code=the-code&state=the-state");
    render(<CallbackView />);
    await screen.findByRole("heading", { level: 1 });
    expect(replaceState).toHaveBeenCalledWith(null, "", "/auth/callback");
  });

  it.each([
    ["es", "Iniciando tu sesión…"],
    ["pt", "Entrando na sua conta…"],
  ] as const)(
    "says 'signing you in' in the saved language (%s) while the exchange is running",
    async (locale, text) => {
      savePending({ verifier: "the-verifier", state: "the-state", returnPath: `/${locale}/today`, locale });
      setQuery("?code=the-code&state=the-state");
      fetchMock.mockReturnValue(new Promise<Response>(() => undefined)); // never answers: the exchange stays in progress
      render(<CallbackView />);
      expect((await screen.findByRole("status")).textContent).toBe(text);
    },
  );

  it("says 'signing you in' in the default language when nothing was saved", () => {
    setQuery("?code=the-code&state=the-state");
    render(<CallbackView />);
    expect(screen.getByRole("status").textContent).toBe("Signing you in…");
  });
});

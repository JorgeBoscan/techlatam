import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { dropReturnPath, endHostedSession, peekReturnPath, resetHostedSessionEnd } from "./after-logout";

const KEY = "techlatam.return_path";
let location: { href: string; replace: (url: string) => void };

beforeEach(() => {
  sessionStorage.clear();
  resetHostedSessionEnd();
  // `replace`, not `href`: Back from the page it lands on must not return to the page that was dropped.
  location = {
    href: "http://localhost/en/today",
    replace(this: { href: string }, url: string) {
      this.href = url;
    },
  };
  vi.stubGlobal("location", location);
  vi.stubEnv("NEXT_PUBLIC_SITE_URL", "https://e2e.test");
});

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
});

function realMode(): void {
  vi.stubEnv("NEXT_PUBLIC_API_MOCK", "0");
  vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", "auth.example.test");
  vi.stubEnv("NEXT_PUBLIC_COGNITO_CLIENT_ID", "exampleclientid");
}

describe("endHostedSession", () => {
  it("real mode: goes to the hosted logout, which returns to the page asked for", () => {
    realMode();
    endHostedSession("es", "account-suspended");
    expect(location.href).toBe(
      "https://auth.example.test/logout?client_id=exampleclientid&logout_uri=https%3A%2F%2Fe2e.test%2Fes%2Faccount-suspended",
    );
  });

  it("mock mode: goes straight to the page, with no hosted sign-in address", () => {
    vi.stubEnv("NEXT_PUBLIC_API_MOCK", "1");
    endHostedSession("pt", "account-deleted");
    expect(location.href).toBe("/pt/account-deleted");
  });

  it("without sign-in settings: goes straight to the page too", () => {
    vi.stubEnv("NEXT_PUBLIC_API_MOCK", "0");
    vi.stubEnv("NEXT_PUBLIC_COGNITO_DOMAIN", "");
    endHostedSession("en", "sign-in");
    expect(location.href).toBe("/en/sign-in");
  });

  it("keeps the return path in sessionStorage, never in the logout address (it must match a registered one exactly)", () => {
    realMode();
    endHostedSession("en", "sign-in", "/en/oauth?request=abc");
    expect(sessionStorage.getItem(KEY)).toBe("/en/oauth?request=abc");
    expect(location.href).not.toContain("oauth");
    expect(new URL(location.href).searchParams.get("logout_uri")).toBe("https://e2e.test/en/sign-in");
  });

  it("stores nothing when there is no return path", () => {
    realMode();
    endHostedSession("en", "account-deleted");
    expect(sessionStorage.getItem(KEY)).toBeNull();
  });
});

describe("endHostedSession, once only", () => {
  it("a second call after the first is ignored: a refetched 401 after a delete cannot override account-deleted", () => {
    realMode();
    endHostedSession("en", "account-deleted");
    const first = location.href;
    endHostedSession("en", "sign-in", "/en/settings");
    expect(location.href).toBe(first);
    expect(first).toContain("account-deleted");
    expect(sessionStorage.getItem(KEY)).toBeNull(); // the ignored call stores nothing either
  });

  it("goes by replace, so Back does not return to the dropped page", () => {
    const replace = vi.fn<(url: string) => void>();
    vi.stubGlobal("location", { href: "x", replace });
    vi.stubEnv("NEXT_PUBLIC_API_MOCK", "1");
    endHostedSession("en", "account-suspended");
    expect(replace).toHaveBeenCalledExactlyOnceWith("/en/account-suspended");
  });
});

describe("peekReturnPath and dropReturnPath", () => {
  it("returns the stored path until it is dropped, then nothing (one-shot)", () => {
    sessionStorage.setItem(KEY, "/en/oauth?request=abc");
    expect(peekReturnPath("en")).toBe("/en/oauth?request=abc");
    expect(peekReturnPath("en")).toBe("/en/oauth?request=abc"); // a render React throws away must not lose it
    dropReturnPath();
    expect(peekReturnPath("en")).toBeNull();
    expect(sessionStorage.getItem(KEY)).toBeNull();
  });

  it("returns nothing when nothing is stored", () => {
    expect(peekReturnPath("en")).toBeNull();
  });

  it.each(["//evil.example", "https://evil.example/", "javascript:alert(1)", "/es/today", "evil"])(
    "does not follow %j: only a local path under this locale is a return path (no open redirect)",
    (stored) => {
      sessionStorage.setItem(KEY, stored);
      expect(peekReturnPath("en")).toBe("/en/today");
    },
  );
});

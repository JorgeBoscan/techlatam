process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { clearMockRouteFailure, resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";
import { keys } from "@/lib/queries/keys";

import {
  applyTheme,
  readStoredTheme,
  resolveThemePreference,
  storeTheme,
  syncStoredThemeToAccount,
  type ThemePreference,
  useAccountTheme,
} from "./theme";

// T110: all four precedence cases, named for the case they cover, so a
// swap of the `??` order (account/storage) fails at least one of these
// — each assertion's expected value disagrees with what the other
// source holds, so a value that "happened to match anyway" cannot pass.
describe("resolveThemePreference — the four precedence cases (T110)", () => {
  it("account set, storage set: the account wins", () => {
    expect(resolveThemePreference({ accountTheme: "light", storedTheme: "dark" })).toBe("light");
  });

  it("account set, storage empty: the account's value is used", () => {
    expect(resolveThemePreference({ accountTheme: "dark" })).toBe("dark");
  });

  it("account empty, storage set: the stored choice is used", () => {
    expect(resolveThemePreference({ storedTheme: "dark" })).toBe("dark");
  });

  it("account empty, storage empty: defaults to system", () => {
    expect(resolveThemePreference({})).toBe("system");
  });

  it("an account theme of 'system' is a present value, not an absent one — it still beats a stored 'dark'", () => {
    expect(resolveThemePreference({ accountTheme: "system", storedTheme: "dark" })).toBe("system");
  });
});

describe("readStoredTheme", () => {
  afterEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  it("returns undefined when nothing is stored", () => {
    expect(readStoredTheme()).toBeUndefined();
  });

  it("returns undefined for a garbage stored value", () => {
    window.localStorage.setItem("tl.theme", "nonsense");
    expect(readStoredTheme()).toBeUndefined();
  });

  it("does not throw when localStorage throws", () => {
    vi.spyOn(window.localStorage, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    expect(() => readStoredTheme()).not.toThrow();
  });
});

describe("storeTheme", () => {
  afterEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  it("does not throw when localStorage.setItem throws", () => {
    vi.spyOn(window.localStorage, "setItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    expect(() => {
      storeTheme("dark");
    }).not.toThrow();
  });
});

describe("applyTheme", () => {
  afterEach(() => {
    document.documentElement.classList.remove("light", "dark");
  });

  it("adds the dark class for an explicit dark preference", () => {
    applyTheme("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    expect(document.documentElement.classList.contains("light")).toBe(false);
  });

  it("adds the light class for an explicit light preference", () => {
    applyTheme("light");
    expect(document.documentElement.classList.contains("light")).toBe(true);
    expect(document.documentElement.classList.contains("dark")).toBe(false);
  });

  it("removes both classes for system, leaving the CSS media query in charge", () => {
    applyTheme("dark");
    applyTheme("system");
    expect(document.documentElement.classList.contains("dark")).toBe(false);
    expect(document.documentElement.classList.contains("light")).toBe(false);
  });
});

// T110: ARCHITECTURE §12's sign-in adopt rule, mirroring
// locale-env.test.ts's syncStoredLocaleToAccount suite.
describe("syncStoredThemeToAccount — the four precedence cases (T110)", () => {
  it("account set, storage set: the account already wins — does not write", () => {
    const write = vi.fn();
    syncStoredThemeToAccount("light", "dark", write);
    expect(write).not.toHaveBeenCalled();
  });

  it("account set, storage empty: nothing to adopt — does not write", () => {
    const write = vi.fn();
    syncStoredThemeToAccount("light", undefined, write);
    expect(write).not.toHaveBeenCalled();
  });

  it("account empty, storage set: adopts the stored choice — writes exactly that value", () => {
    const write = vi.fn();
    syncStoredThemeToAccount(undefined, "dark", write);
    expect(write).toHaveBeenCalledExactlyOnceWith("dark");
  });

  it("account empty, storage empty: nothing to adopt — does not write", () => {
    const write = vi.fn();
    syncStoredThemeToAccount(undefined, undefined, write);
    expect(write).not.toHaveBeenCalled();
  });

  it("an account theme of 'system' blocks adoption, same as 'light' or 'dark' would", () => {
    const write = vi.fn();
    syncStoredThemeToAccount("system", "dark", write);
    expect(write).not.toHaveBeenCalled();
  });
});

function renderAccountTheme(client: QueryClient) {
  return renderHook(() => useAccountTheme(), {
    wrapper: ({ children }) => createElement(QueryClientProvider, { client }, children),
  });
}

describe("useAccountTheme", () => {
  beforeEach(() => {
    resetMockState();
    setMockLatencyMs(0);
  });

  it("outside a QueryClientProvider (the public header), reports no account and never fetches", () => {
    const fetchSpy = vi.fn();
    vi.stubGlobal("fetch", fetchSpy);
    const { result } = renderHook(() => useAccountTheme());
    expect(result.current.accountTheme).toBeUndefined();
    expect(result.current.canAdopt).toBe(false);
    expect(fetchSpy).not.toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  it("outside a QueryClientProvider, writeAccountTheme is a safe no-op", () => {
    const { result } = renderHook(() => useAccountTheme());
    expect(() => {
      result.current.writeAccountTheme("dark");
    }).not.toThrow();
  });

  it("surfaces the account's theme from a pre-populated settings cache entry, not a default", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", locale: "en", theme: "dark" });
    const { result } = renderAccountTheme(client);
    await waitFor(() => {
      expect(result.current.accountTheme).toBe("dark");
    });
  });

  it("a present account theme, however resolved, never allows adoption (canAdopt stays false) — this is the mechanism theme-menu.tsx's useAccountThemeSync relies on to correct the visible theme instead of adopting", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", locale: "en", theme: "dark" });
    const { result } = renderAccountTheme(client);
    await waitFor(() => {
      expect(result.current.accountTheme).toBe("dark");
    });
    expect(result.current.canAdopt).toBe(false);
  });

  // Review cycle 1, finding 1: an unsupported-but-present theme is a
  // real account value, not an absent one.
  it("an unsupported account theme falls through to undefined for display", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", locale: "en", theme: "sepia" });
    const { result } = renderAccountTheme(client);
    await waitFor(() => {
      expect(client.getQueryState(keys.me.settings())?.status).toBe("success");
    });
    expect(result.current.accountTheme).toBeUndefined();
  });

  it("an unsupported account theme, despite a successful read, never allows adoption", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", locale: "en", theme: "sepia" });
    const { result } = renderAccountTheme(client);
    await waitFor(() => {
      expect(client.getQueryState(keys.me.settings())?.status).toBe("success");
    });
    expect(result.current.canAdopt).toBe(false);
  });

  // Review cycle 1, finding 1's reproduction, mirroring locale-env.test.ts.
  it("on a failed account read, the query settles to error and canAdopt stays false, never true", async () => {
    setMockRouteFailure("GET /v1/me/settings", { status: 503 });
    const client = new QueryClient();
    const { result } = renderAccountTheme(client);
    await waitFor(() => {
      expect(client.getQueryState(keys.me.settings())?.status).toBe("error");
    });
    expect(result.current.accountTheme).toBeUndefined();
    expect(result.current.canAdopt).toBe(false);
    clearMockRouteFailure("GET /v1/me/settings");
  });

  // Paired positive case: a genuinely absent theme field (unreachable
  // for a real signed-in user per the required `Session.theme`, but
  // defensively supported) on a successful read is the one case that
  // DOES allow adoption.
  it("a genuinely absent theme field on a successful read allows adoption", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", locale: "en" });
    const { result } = renderAccountTheme(client);
    await waitFor(() => {
      expect(result.current.canAdopt).toBe(true);
    });
  });

  it("writeAccountTheme PATCHes /v1/me/settings and both the settings and shared session caches reflect the new value", async () => {
    const client = new QueryClient();
    const { result } = renderAccountTheme(client);
    result.current.writeAccountTheme("dark");
    await waitFor(() => {
      expect(client.getQueryData<{ theme?: ThemePreference }>(keys.me.session())?.theme).toBe("dark");
    });
    expect(client.getQueryData<{ theme?: ThemePreference }>(keys.me.settings())?.theme).toBe("dark");
  });

  // Review cycle 1, finding 2's reproduction, mirroring locale-env.test.ts.
  it("reading the account's theme never touches the shared session cache entry", async () => {
    const client = new QueryClient();
    renderAccountTheme(client);
    await waitFor(() => {
      expect(client.getQueryState(keys.me.settings())?.status).not.toBe("pending");
    });
    expect(client.getQueryState(keys.me.session())).toBeUndefined();
  });
});

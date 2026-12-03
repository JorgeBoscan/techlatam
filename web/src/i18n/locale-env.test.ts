process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook, waitFor } from "@testing-library/react";
import { createElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { clearMockRouteFailure, resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";
import { keys } from "@/lib/queries/keys";

import {
  readBrowserLanguages,
  readStoredLocale,
  readViewerCountry,
  storeLocale,
  syncStoredLocaleToAccount,
  useAccountLocale,
} from "./locale-env";
import type { Locale } from "./locales";

describe("readStoredLocale", () => {
  afterEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  it("returns a supported stored locale", () => {
    window.localStorage.setItem("tl.locale", "es");
    expect(readStoredLocale()).toBe("es");
  });

  it("returns undefined when nothing is stored", () => {
    expect(readStoredLocale()).toBeUndefined();
  });

  it("returns undefined for an unsupported stored value", () => {
    window.localStorage.setItem("tl.locale", "fr");
    expect(readStoredLocale()).toBeUndefined();
  });

  it("does not throw when localStorage.getItem throws", () => {
    vi.spyOn(window.localStorage, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    expect(() => readStoredLocale()).not.toThrow();
    expect(readStoredLocale()).toBeUndefined();
  });
});

describe("storeLocale", () => {
  afterEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
  });

  it("does not throw when localStorage.setItem throws", () => {
    vi.spyOn(window.localStorage, "setItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    expect(() => {
      storeLocale("en");
    }).not.toThrow();
  });
});

describe("readBrowserLanguages", () => {
  it("returns navigator.languages", () => {
    vi.stubGlobal("navigator", { languages: ["es-CL", "en-US"] });
    expect(readBrowserLanguages()).toEqual(["es-CL", "en-US"]);
  });

  it("does not throw on an empty navigator.languages array", () => {
    vi.stubGlobal("navigator", { languages: [] });
    expect(readBrowserLanguages()).toEqual([]);
  });
});

describe("readViewerCountry", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("returns undefined when /geo.json 404s (the normal local case)", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: false, json: () => Promise.resolve(undefined) }));
    await expect(readViewerCountry()).resolves.toBeUndefined();
  });

  it("returns the country from a successful /geo.json response", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, json: () => Promise.resolve({ country: "CL" }) }));
    await expect(readViewerCountry()).resolves.toBe("CL");
  });

  it("returns undefined, not a rejection, when fetch itself throws", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("network down")));
    await expect(readViewerCountry()).resolves.toBeUndefined();
  });
});

// T110: ARCHITECTURE §12 — "On sign-in, a stored visitor choice is
// written to the account only if the account has none." Each of the
// four cases is its own test, named for the case, with a spy standing in
// for `writeToAccount` so "was it called, and with what" is asserted
// directly rather than inferred from an absence.
describe("syncStoredLocaleToAccount — the four precedence cases (T110)", () => {
  it("account set, storage set: the account already wins — does not write", () => {
    const write = vi.fn();
    syncStoredLocaleToAccount("en", "es", write);
    expect(write).not.toHaveBeenCalled();
  });

  it("account set, storage empty: nothing to adopt — does not write", () => {
    const write = vi.fn();
    syncStoredLocaleToAccount("en", undefined, write);
    expect(write).not.toHaveBeenCalled();
  });

  it("account empty, storage set: adopts the stored choice — writes exactly that value", () => {
    const write = vi.fn();
    syncStoredLocaleToAccount(undefined, "es", write);
    expect(write).toHaveBeenCalledExactlyOnceWith("es");
  });

  it("account empty, storage empty: nothing to adopt — does not write", () => {
    const write = vi.fn();
    syncStoredLocaleToAccount(undefined, undefined, write);
    expect(write).not.toHaveBeenCalled();
  });
});

function renderAccountLocale(client: QueryClient) {
  return renderHook(() => useAccountLocale(), {
    wrapper: ({ children }) => createElement(QueryClientProvider, { client }, children),
  });
}

describe("useAccountLocale", () => {
  beforeEach(() => {
    resetMockState();
    setMockLatencyMs(0);
  });

  it("outside a QueryClientProvider (the public header), reports no account and never fetches", () => {
    const fetchSpy = vi.fn();
    vi.stubGlobal("fetch", fetchSpy);
    const { result } = renderHook(() => useAccountLocale());
    expect(result.current.accountLocale).toBeUndefined();
    expect(result.current.canAdopt).toBe(false);
    expect(fetchSpy).not.toHaveBeenCalled();
    vi.unstubAllGlobals();
  });

  it("outside a QueryClientProvider, writeAccountLocale is a safe no-op", () => {
    const { result } = renderHook(() => useAccountLocale());
    expect(() => {
      result.current.writeAccountLocale("es");
    }).not.toThrow();
  });

  it("surfaces the account's locale from a pre-populated settings cache entry, not a default", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), {
      id: "u1",
      email: "a@b.com",
      role: "user",
      locale: "pt",
      theme: "system",
    });
    const { result } = renderAccountLocale(client);
    await waitFor(() => {
      expect(result.current.accountLocale).toBe("pt");
    });
  });

  it("a present account locale, however resolved, never allows adoption (canAdopt stays false)", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), {
      id: "u1",
      email: "a@b.com",
      role: "user",
      locale: "pt",
      theme: "system",
    });
    const { result } = renderAccountLocale(client);
    await waitFor(() => {
      expect(result.current.accountLocale).toBe("pt");
    });
    expect(result.current.canAdopt).toBe(false);
  });

  // Review cycle 1, finding 1: an unsupported-but-present value is a
  // real account value, not an absent one. `accountLocale` falls
  // through to `undefined` for display (next test), but `canAdopt`
  // must not mistake that for "the account has none" — doing so is
  // exactly the data-loss bug (it would overwrite the account's real,
  // if unreadable, value from browser storage).
  it("an unsupported account locale (older client's data) falls through to undefined for display", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), {
      id: "u1",
      email: "a@b.com",
      role: "user",
      locale: "fr",
      theme: "system",
    });
    const { result } = renderAccountLocale(client);
    await waitFor(() => {
      expect(client.getQueryState(keys.me.settings())?.status).toBe("success");
    });
    expect(result.current.accountLocale).toBeUndefined();
  });

  it("an unsupported account locale, despite a successful read, never allows adoption", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), {
      id: "u1",
      email: "a@b.com",
      role: "user",
      locale: "fr",
      theme: "system",
    });
    const { result } = renderAccountLocale(client);
    await waitFor(() => {
      expect(client.getQueryState(keys.me.settings())?.status).toBe("success");
    });
    expect(result.current.canAdopt).toBe(false);
  });

  // Review cycle 1, finding 1's reproduction: a cold render whose read
  // fails (the missing mock handler, or — as the reviewer noted — any
  // transient 503 even once that handler exists, since `retry` is off)
  // must never be treated as "the account has none."
  it("on a failed account read, the query settles to error and canAdopt stays false, never true", async () => {
    setMockRouteFailure("GET /v1/me/settings", { status: 503 });
    const client = new QueryClient();
    const { result } = renderAccountLocale(client);
    await waitFor(() => {
      expect(client.getQueryState(keys.me.settings())?.status).toBe("error");
    });
    expect(result.current.accountLocale).toBeUndefined();
    expect(result.current.canAdopt).toBe(false);
    clearMockRouteFailure("GET /v1/me/settings");
  });

  // The positive case paired with the two negatives above: a genuinely
  // absent locale field (unreachable for a real signed-in user per
  // `api/openapi.yaml`'s required `Session.locale`, but defensively
  // supported) on a successful read is the one case that DOES allow
  // adoption — proves the guard isn't vacuous in either direction.
  it("a genuinely absent locale field on a successful read allows adoption", async () => {
    const client = new QueryClient();
    client.setQueryData(keys.me.settings(), { id: "u1", email: "a@b.com", role: "user", theme: "system" });
    const { result } = renderAccountLocale(client);
    await waitFor(() => {
      expect(result.current.canAdopt).toBe(true);
    });
  });

  it("writeAccountLocale PATCHes /v1/me/settings and both the settings and shared session caches reflect the new value", async () => {
    const client = new QueryClient();
    const { result } = renderAccountLocale(client);
    result.current.writeAccountLocale("es");
    await waitFor(() => {
      expect(client.getQueryData<{ locale?: Locale }>(keys.me.session())?.locale).toBe("es");
    });
    expect(client.getQueryData<{ locale?: Locale }>(keys.me.settings())?.locale).toBe("es");
  });

  // Review cycle 1, finding 2's reproduction: a second `queryFn` bound
  // to `useSession`'s key made that key's shared query state go to
  // `error` on a cold cache, taking the whole signed-in shell's session
  // down with it. This hook must never write into `keys.me.session()`
  // as a side effect of merely reading the account's settings.
  it("reading the account's locale never touches the shared session cache entry", async () => {
    const client = new QueryClient();
    renderAccountLocale(client);
    // Settled one way or the other (today: "error", the missing mock
    // handler — see docs/DECISIONS.md; once that handler lands,
    // "success"). Either way, `keys.me.session()` — the key the
    // signed-in shell's `useSession` owns — must stay untouched by a
    // mere read of the settings endpoint.
    await waitFor(() => {
      expect(client.getQueryState(keys.me.settings())?.status).not.toBe("pending");
    });
    expect(client.getQueryState(keys.me.session())).toBeUndefined();
  });
});

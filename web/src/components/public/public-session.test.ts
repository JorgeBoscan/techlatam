import { renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModuleNs from "@/lib/api-client";
import { ApiError } from "@/lib/api-client";
import { SESSION_HINT_KEY } from "@/lib/auth/session-hint";
import { REFRESH_TOKEN_KEY } from "@/lib/auth/stored-session";

import { usePublicSession } from "./public-session";

type ApiClientModule = typeof ApiClientModuleNs;

const restore = vi.fn<() => Promise<void>>();
const request = vi.fn<() => Promise<unknown>>();
vi.mock("@/lib/auth/session-tokens", () => ({ restore: () => restore() }));
vi.mock("@/lib/api-client", async (original) => ({
  ...(await original<ApiClientModule>()),
  apiClient: { request: () => request() },
}));

const ME = {
  id: "00000000-0000-4000-8000-000000000001",
  email: "ana@example.test",
  role: "user",
  status: "active",
  locale: "en",
  theme: "system",
  onboarding: { has_profile: true, has_preferences: true },
};
const HINT = JSON.stringify({ signedIn: true, initial: "A", role: "user" });
const root = document.documentElement;

beforeEach(() => {
  restore.mockResolvedValue(undefined);
  request.mockResolvedValue(ME);
});

afterEach(() => {
  window.sessionStorage.clear();
  window.localStorage.clear();
  root.removeAttribute("data-session");
  vi.clearAllMocks();
});

// v1-27: theme-init.js marks <html> (data-session) for a browser that holds a stored session, and CSS shows the
// signed-in header while it is there. This hook takes the mark off as soon as the visitor is known to be signed out
// (the one swap), and puts it on again for a page that did not run theme-init.js (a language switch).
describe("usePublicSession and the session mark", () => {
  it("no session: no mark, and none is left", () => {
    root.setAttribute("data-session", "");
    renderHook(() => usePublicSession());
    expect(root.hasAttribute("data-session")).toBe(false);
  });

  it("a hint but no token (signed out elsewhere): the mark comes off at once", () => {
    window.localStorage.setItem(SESSION_HINT_KEY, HINT);
    root.setAttribute("data-session", "");
    renderHook(() => usePublicSession());
    expect(root.hasAttribute("data-session")).toBe(false);
  });

  it("a token the session read refuses: the mark comes off when the read ends", async () => {
    window.localStorage.setItem(REFRESH_TOKEN_KEY, "stale");
    root.setAttribute("data-session", "");
    request.mockRejectedValue(new ApiError(401, "unauthorized", "no"));
    const { result } = renderHook(() => usePublicSession());
    expect(root.hasAttribute("data-session")).toBe(true); // still being read
    await waitFor(() => {
      expect(result.current.status).toBe("out");
    });
    expect(root.hasAttribute("data-session")).toBe(false);
  });

  it("a read that throws while it settles (a malformed session): signed out, the mark comes off", async () => {
    window.localStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    root.setAttribute("data-session", "");
    request.mockResolvedValue({ status: "active", role: "user", email: 42 }); // writeSessionHint throws on a non-text email
    const { result } = renderHook(() => usePublicSession());
    await waitFor(() => {
      expect(result.current.status).toBe("out");
    });
    expect(root.hasAttribute("data-session")).toBe(false);
  });

  it("a token that is read fine: the mark stays", async () => {
    window.localStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    root.setAttribute("data-session", "");
    const { result } = renderHook(() => usePublicSession());
    await waitFor(() => {
      expect(result.current.status).toBe("in");
    });
    expect(root.hasAttribute("data-session")).toBe(true);
  });

  it("a hint alone (no stored session) never puts the mark on", () => {
    window.localStorage.setItem(SESSION_HINT_KEY, HINT);
    const seen: boolean[] = [];
    const observer = new MutationObserver(() => {
      seen.push(root.hasAttribute("data-session"));
    });
    observer.observe(root, { attributes: true, attributeFilter: ["data-session"] });
    renderHook(() => usePublicSession());
    observer.disconnect();
    expect(seen).toEqual([]);
    expect(root.hasAttribute("data-session")).toBe(false);
  });

  it("a page that did not run theme-init.js (a language switch) gets the mark before it paints", () => {
    restore.mockReturnValue(new Promise(() => undefined)); // the read never ends, so only the layout effect set it
    window.localStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    renderHook(() => usePublicSession());
    expect(root.hasAttribute("data-session")).toBe(true);
  });
});

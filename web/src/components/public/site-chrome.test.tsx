import { render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModuleNs from "@/lib/api-client";
import { ApiError } from "@/lib/api-client";
import { readSessionHint, SESSION_HINT_KEY, writeSessionHint } from "@/lib/auth/session-hint";
import { REFRESH_TOKEN_KEY } from "@/lib/auth/stored-session";

import { SiteChrome } from "./site-chrome";

vi.mock("next/navigation", () => ({
  usePathname: () => "/en/sources",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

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

beforeEach(() => {
  restore.mockResolvedValue(undefined);
  request.mockResolvedValue(ME);
});

afterEach(() => {
  window.sessionStorage.clear();
  window.localStorage.clear();
  vi.clearAllMocks();
});

const page = (): React.ReactElement => (
  <SiteChrome locale="en">
    <p>page</p>
  </SiteChrome>
);

// Signed in, every public page has the app's own header (maintainer, 2026-12-05); signed out, nothing changes.
describe("SiteChrome", () => {
  it("signed out: the public header, with Sign in, and no session is read", () => {
    render(page());
    expect(screen.getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe("/en/sign-in");
    expect(screen.queryByRole("link", { name: "Today" })).toBeNull();
    expect(screen.queryByRole("navigation", { name: "Primary" })).toBeNull();
    expect(request).not.toHaveBeenCalled();
  });

  it("signed in: the app header (Today, My applications, Profile, Connect your AI, the avatar) and the tab bar", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    render(page());
    const tabs = await screen.findByRole("navigation", { name: "Primary" });
    expect(within(tabs).getByRole("link", { name: "Today" }).getAttribute("href")).toBe("/en/today");
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(within(nav).getByRole("link", { name: "Today" }).getAttribute("href")).toBe("/en/today");
    expect(within(nav).getByRole("link", { name: "My applications" })).toBeTruthy();
    expect(within(nav).getByRole("link", { name: "Profile" })).toBeTruthy();
    expect(within(nav).queryByRole("link", { name: "Countries" })).toBeNull();
    expect(screen.getByRole("button", { name: /^A/ }).textContent).toBe("A");
    expect(screen.queryByRole("link", { name: "Sign in" })).toBeNull();
    expect(screen.getByText("page")).toBeTruthy();
  });

  it("a stored session the API refuses: the public header, signed out, and no redirect", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stale");
    request.mockRejectedValue(new ApiError(401, "unauthorized", "no"));
    render(page());
    expect(await screen.findByRole("link", { name: "Sign in" })).toBeTruthy();
    expect(screen.queryByRole("navigation", { name: "Primary" })).toBeNull();
  });
});

// The display hint (header delay fix, 2026-12-06): the signed-in header shows at once from a localStorage hint, and
// the session is verified in the background.
describe("SiteChrome display hint", () => {
  it("the hint holds the signed-in flag, the initial and the role, and no email or token", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "refresh-token-value");
    render(page());
    await screen.findByRole("navigation", { name: "Primary" });
    const stored = window.localStorage.getItem(SESSION_HINT_KEY) ?? "";
    expect(JSON.parse(stored)).toEqual({ signedIn: true, initial: "A", role: "user" });
    expect(stored).not.toContain("ana@example.test");
    expect(stored).not.toContain("example");
    expect(stored).not.toContain("refresh-token-value");
  });

  it("with a hint, the signed-in header renders before the session is verified", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    writeSessionHint({ email: "ana@example.test", role: "user" });
    restore.mockReturnValue(new Promise(() => undefined)); // the verify never finishes
    render(page());
    expect(await screen.findByRole("navigation", { name: "Primary" })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^A/ }).textContent).toBe("A");
  });

  it("a 401 on the verify removes the hint and falls back to the public header", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stale");
    writeSessionHint({ email: "ana@example.test", role: "user" });
    request.mockRejectedValue(new ApiError(401, "unauthorized", "no"));
    render(page());
    expect(await screen.findByRole("link", { name: "Sign in" })).toBeTruthy();
    expect(readSessionHint()).toBeUndefined();
    expect(window.localStorage.getItem(SESSION_HINT_KEY)).toBeNull();
  });

  it("a garbled or email-carrying hint is not used", () => {
    window.localStorage.setItem(SESSION_HINT_KEY, '{"signedIn":true,"initial":"ana@example.test","role":"user"}');
    expect(readSessionHint()).toBeUndefined();
    window.localStorage.setItem(SESSION_HINT_KEY, "not json");
    expect(readSessionHint()).toBeUndefined();
  });
});

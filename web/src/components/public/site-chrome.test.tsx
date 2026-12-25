import { render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModuleNs from "@/lib/api-client";
import { ApiError } from "@/lib/api-client";
import { readSessionHint, SESSION_HINT_KEY, writeSessionHint } from "@/lib/auth/session-hint";
import { REFRESH_TOKEN_KEY } from "@/lib/auth/stored-session";

import { SiteChrome } from "./site-chrome";

// A static import of the provider (tokens, API client, queries) anywhere in the chrome would load it with the page;
// it must load only when someone signs out (NFR-003, v1-27).
const providerLoaded = vi.hoisted(() => vi.fn<() => void>());
const signOutOf = vi.hoisted(() => vi.fn<(queryClient: unknown, locale: string) => void>());
vi.mock("@/components/providers/session-provider", () => {
  providerLoaded();
  return { signOutOf };
});

const usePathname = vi.fn<() => string>(() => "/en/sources");
vi.mock("next/navigation", () => ({
  usePathname: () => usePathname(),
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
  document.documentElement.removeAttribute("data-session");
  usePathname.mockReturnValue("/en/sources");
  window.sessionStorage.clear();
  window.localStorage.clear();
  vi.clearAllMocks();
});

const page = (): React.ReactElement => (
  <SiteChrome locale="en">
    <p>page</p>
  </SiteChrome>
);

function pick(container: HTMLElement, selector: string): HTMLElement {
  const found = container.querySelector<HTMLElement>(selector);
  if (found === null) throw new Error(`nothing matches ${selector}`);
  return found;
}
const out = (c: HTMLElement): HTMLElement => pick(c, "header.tl-when-out");
const inBar = (c: HTMLElement): HTMLElement => pick(c, "header.tl-when-in");
const avatar = (c: HTMLElement): HTMLElement => within(inBar(c)).getByRole("button", { name: /Account menu/ });

// v1-27: both headers are in the page as built; CSS (globals.css, keyed on <html data-session>) shows one. Signed in,
// every public page has the app's own header (maintainer, 2026-12-05); signed out, nothing changes. jsdom has no CSS,
// so these tests read the markup and the mark, and the e2e box test reads what is painted.
describe("SiteChrome", () => {
  it("both headers and the tab bar are in the markup, each marked for the variant CSS picks", () => {
    const { container } = render(page());
    const outBar = within(out(container));
    expect(outBar.getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe("/en/sign-in");
    expect(outBar.queryByRole("link", { name: "Today" })).toBeNull();
    const app = within(inBar(container));
    expect(app.getByRole("link", { name: "Today" }).getAttribute("href")).toBe("/en/today");
    expect(app.getByRole("link", { name: "My applications" })).toBeTruthy();
    expect(app.getByRole("link", { name: "Profile" })).toBeTruthy();
    expect(app.getByRole("link", { name: "Connect your AI" })).toBeTruthy();
    expect(app.queryByRole("link", { name: "Sign in" })).toBeNull();
    const tabs = container.querySelector(".tl-when-in nav[aria-label='Primary']");
    expect(tabs?.querySelectorAll("a")).toHaveLength(4);
    expect(container.querySelectorAll(".tl-when-out")).toHaveLength(1);
  });

  it("signed out: no session is read, the mark is not set and the provider's code is not loaded", () => {
    render(page());
    expect(request).not.toHaveBeenCalled();
    expect(document.documentElement.hasAttribute("data-session")).toBe(false);
    expect(providerLoaded).not.toHaveBeenCalled();
  });

  it("a stored session, no hint: the avatar is the profile icon, no letter (CSS draws --tl-initial when set) until verified", () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    restore.mockReturnValue(new Promise(() => undefined)); // the verify never finishes
    const { container } = render(page());
    expect(document.documentElement.hasAttribute("data-session")).toBe(true);
    expect(avatar(container).querySelector(".tl-avatar-initial")?.textContent).toBe("");
    expect(avatar(container).querySelectorAll(".tl-avatar-icon svg")).toHaveLength(1);
  });

  it("a stored session verified: the avatar shows the email's initial, and the mark stays", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    const { container } = render(page());
    await waitFor(() => {
      expect(avatar(container).querySelector(".tl-avatar-initial")?.textContent).toBe("A");
    });
    expect(document.documentElement.hasAttribute("data-session")).toBe(true);
    expect(within(out(container)).getByRole("link", { name: "Sign in" })).toBeTruthy(); // in the markup, hidden by CSS
  });

  it("a stored session with a name: two initials on the avatar, and the hint stores them", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    request.mockResolvedValue({ ...ME, display_name: "Ana María Pérez" });
    const { container } = render(page());
    await waitFor(() => {
      expect(avatar(container).querySelector(".tl-avatar-initial")?.textContent).toBe("AP");
    });
    expect(JSON.parse(window.localStorage.getItem(SESSION_HINT_KEY) ?? "{}")).toEqual({
      signedIn: true,
      initials: "AP",
      role: "user",
    });
  });

  it("signing out loads the provider's code on the click, not before", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    const { container } = render(page());
    await waitFor(() => {
      expect(avatar(container).querySelector(".tl-avatar-initial")?.textContent).toBe("A");
    });
    expect(providerLoaded).not.toHaveBeenCalled();
    await userEvent.click(avatar(container));
    await userEvent.click(within(document.body).getByRole("menuitem", { name: "Sign out" }));
    await waitFor(() => {
      expect(signOutOf).toHaveBeenCalledWith(undefined, "en");
    });
    expect(providerLoaded).toHaveBeenCalledTimes(1);
  });

  // v1-27: the landing's bar is Main.dc.html's (14 px by 24 px), so its signed-in bar adds a bare px-6 (24 px at every
  // width, over the app bar's px-4; maintainer, 2026-12-16). Every other public page keeps the app bar's 16 px on a phone.
  it.each([
    ["the landing", "/en", true],
    ["another public page", "/en/sources", false],
  ])("the signed-in bar, %s: a bare px-6 on it is %s", (_where, path, wide) => {
    usePathname.mockReturnValue(path);
    const { container } = render(page());
    const classes = (inBar(container).querySelector("div")?.className ?? "").split(" ");
    expect(classes.includes("px-6")).toBe(wide);
  });

  it("a stored session the API refuses: the mark comes off, the public header is the one left, no redirect", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stale");
    request.mockRejectedValue(new ApiError(401, "unauthorized", "no"));
    render(page());
    expect(document.documentElement.hasAttribute("data-session")).toBe(true); // set at once, from the stored token
    await waitFor(() => {
      expect(document.documentElement.hasAttribute("data-session")).toBe(false);
    });
  });
});

// The display hint (header delay fix, 2026-12-06): the signed-in header shows at once from a localStorage hint, and
// the session is verified in the background.
describe("SiteChrome display hint", () => {
  it("the hint holds the signed-in flag, the initials and the role, and no email or token", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "refresh-token-value");
    render(page());
    await waitFor(() => {
      expect(window.localStorage.getItem(SESSION_HINT_KEY)).not.toBeNull();
    });
    const stored = window.localStorage.getItem(SESSION_HINT_KEY) ?? "";
    expect(JSON.parse(stored)).toEqual({ signedIn: true, initials: "A", role: "user" });
    expect(stored).not.toContain("ana@example.test");
    expect(stored).not.toContain("example");
    expect(stored).not.toContain("refresh-token-value");
  });

  it("with a hint, the avatar shows its initial before the session is verified", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
    writeSessionHint({ email: "ana@example.test", role: "user" });
    restore.mockReturnValue(new Promise(() => undefined)); // the verify never finishes
    const { container } = render(page());
    await waitFor(() => {
      expect(avatar(container).querySelector(".tl-avatar-initial")?.textContent).toBe("A");
    });
  });

  it("a 401 on the verify removes the hint and the mark: the public header is the one that shows", async () => {
    window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stale");
    writeSessionHint({ email: "ana@example.test", role: "user" });
    request.mockRejectedValue(new ApiError(401, "unauthorized", "no"));
    render(page());
    await waitFor(() => {
      expect(document.documentElement.hasAttribute("data-session")).toBe(false);
    });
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

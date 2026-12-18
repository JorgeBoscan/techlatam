import { render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type * as ApiClientModuleNs from "@/lib/api-client";
import { REFRESH_TOKEN_KEY } from "@/lib/auth/stored-session";

// `PublicHeader` (composed into this page) calls Next's app-router
// hooks; same mock `header.test.tsx` uses, since this test renders no
// router. `usePathname` is reassigned per test below to exercise this
// file's own locale detection.
const usePathname = vi.fn<() => string>(() => "/en/bogus");
vi.mock("next/navigation", () => ({
  usePathname: () => usePathname(),
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

type ApiClientModule = typeof ApiClientModuleNs;

// The signed-in case reads the session the way site-chrome.test.tsx does.
vi.mock("@/lib/auth/session-tokens", () => ({ restore: () => Promise.resolve() }));
vi.mock("@/lib/api-client", async (original) => ({
  ...(await original<ApiClientModule>()),
  apiClient: {
    request: () =>
      Promise.resolve({
        id: "00000000-0000-4000-8000-000000000001",
        email: "ana@example.test",
        role: "user",
        status: "active",
        locale: "en",
        theme: "system",
        onboarding: { has_profile: true, has_preferences: true },
      }),
  },
}));

import NotFound from "./not-found";

/**
 * T041: the localized 404's content, detected from `usePathname` rather
 * than route params — Next's `not-found.tsx` is never given params, in
 * any rendering mode (see the file's own comment). This test proves the
 * one property that mechanism depends on: a different `usePathname`
 * value produces a genuinely different rendered locale, not the same
 * English text relabelled.
 */
function pick(container: HTMLElement, selector: string): HTMLElement {
  const found = container.querySelector<HTMLElement>(selector);
  if (found === null) throw new Error(`nothing matches ${selector}`);
  return found;
}

describe("NotFound", () => {
  it("renders the English 404 content for an /en path", () => {
    usePathname.mockReturnValue("/en/bogus");
    render(<NotFound />);
    // `getByRole` throws if no match exists — that throw is the assertion.
    screen.getByRole("heading", { name: "This page does not exist" });
    expect(screen.getByRole("link", { name: "Go home" }).getAttribute("href")).toBe("/en");
  });

  it("has NotFound.dc.html's source wording and exactly its two buttons, in every locale", () => {
    const expected = {
      en: ["The link may be old, or the job may have closed.", "Jobs by country", "/en/countries"],
      es: ["Puede que el enlace sea antiguo, o que el empleo se haya cerrado.", "Empleos por país", "/es/countries"],
      pt: ["O link pode estar antigo, ou a vaga pode ter sido encerrada.", "Vagas por país", "/pt/countries"],
    } as const;
    for (const [locale, [body, label, href]] of Object.entries(expected)) {
      usePathname.mockReturnValue(`/${locale}/bogus`);
      const { unmount } = render(<NotFound />);
      screen.getByText(body);
      expect(screen.getByRole("link", { name: label }).getAttribute("href")).toBe(href);
      // The old row of Sources / How it works / FAQ links is not in the design.
      expect(within(screen.getByRole("main")).queryByRole("navigation")).toBeNull();
      unmount();
    }
  });

  it("renders the Spanish 404 content for an /es path — not the English fallback", () => {
    usePathname.mockReturnValue("/es/bogus");
    render(<NotFound />);
    screen.getByRole("heading", { name: "Esta página no existe" });
    expect(screen.queryByRole("heading", { name: "This page does not exist" })).toBeNull();
    expect(screen.getByRole("link", { name: "Ir al inicio" }).getAttribute("href")).toBe("/es");
  });

  it("falls back to English for a path with no recognizable locale segment (e.g. an unsupported /fr/… prefix)", () => {
    usePathname.mockReturnValue("/fr/bogus");
    render(<NotFound />);
    expect(screen.getByRole("heading", { name: "This page does not exist" })).toBeTruthy();
  });

  it("carries noindex", () => {
    usePathname.mockReturnValue("/en/bogus");
    render(<NotFound />);
    // React 19 hoists a <meta> rendered anywhere in the tree into
    // <head>, which is where this reads it from, not the render container.
    expect(document.querySelector('meta[name="robots"]')?.getAttribute("content")).toBe("noindex, nofollow");
  });

  // FR-001: the 404 has the frame of every public page for the session, not a hand-built public header.
  describe("with a session", () => {
    afterEach(() => {
      window.sessionStorage.clear();
      window.localStorage.clear();
      document.documentElement.removeAttribute("data-session");
    });

    // v1-27: both headers are in the markup and CSS (keyed on <html data-session>) shows one; jsdom has no CSS.
    it("signed in: the app header and tab bar are there, marked for the signed-in variant", async () => {
      window.sessionStorage.setItem(REFRESH_TOKEN_KEY, "stored");
      usePathname.mockReturnValue("/en/bogus");
      const { container } = render(<NotFound />);
      const app = pick(container, "header.tl-when-in");
      const tabs = pick(container, ".tl-when-in nav[aria-label='Primary']");
      expect(within(tabs).getByRole("link", { name: "Today" }).getAttribute("href")).toBe("/en/today");
      await waitFor(() => {
        expect(
          within(app)
            .getByRole("button", { name: /Account menu/ })
            .querySelector(".tl-avatar-initial")?.textContent,
        ).toBe("A");
      });
      expect(document.documentElement.hasAttribute("data-session")).toBe(true);
      screen.getByRole("heading", { name: "This page does not exist" });
    });

    it("signed out: the public header with Sign in is the visible one, and the page is not marked", () => {
      usePathname.mockReturnValue("/en/bogus");
      const { container } = render(<NotFound />);
      const header = pick(container, "header.tl-when-out");
      expect(within(header).getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe("/en/sign-in");
      expect(document.documentElement.hasAttribute("data-session")).toBe(false);
    });
  });
});

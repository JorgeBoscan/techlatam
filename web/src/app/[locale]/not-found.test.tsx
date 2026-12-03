import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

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

import NotFound from "./not-found";

/**
 * T041: the localized 404's content, detected from `usePathname` rather
 * than route params — Next's `not-found.tsx` is never given params, in
 * any rendering mode (see the file's own comment). This test proves the
 * one property that mechanism depends on: a different `usePathname`
 * value produces a genuinely different rendered locale, not the same
 * English text relabelled.
 */
describe("NotFound", () => {
  it("renders the English 404 content for an /en path", () => {
    usePathname.mockReturnValue("/en/bogus");
    render(<NotFound />);
    // `getByRole` throws if no match exists — that throw is the assertion.
    screen.getByRole("heading", { name: "This page does not exist" });
    expect(screen.getByRole("link", { name: "Go home" }).getAttribute("href")).toBe("/en");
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
});

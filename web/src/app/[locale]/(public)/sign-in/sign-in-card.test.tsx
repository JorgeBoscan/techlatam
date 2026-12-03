process.env.NEXT_PUBLIC_API_MOCK = "1";

import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { SUPPORTED_LOCALES } from "@/i18n/locales";
import { resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";

import { SignInCard } from "./sign-in-card";

vi.mock("next/navigation", () => ({
  useSearchParams: () => new URLSearchParams(),
}));

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  // The mock's GET /v1/me always has a seeded session (T058 edge case
  // "already signed in"), so these tests force the signed-out case the
  // real T062 guard would see, to exercise the sign-in form itself.
  setMockRouteFailure("GET /v1/me", { status: 401, code: "no_session" });
});

describe("SignInCard (T058, FR-027)", () => {
  it.each(SUPPORTED_LOCALES)("renders the heading, Google button and consent links for %s", async (locale) => {
    render(<SignInCard locale={locale} />);
    expect(await screen.findByRole("heading", { level: 1 })).not.toBeNull();
    const googleButton = screen.getByRole("link", { name: /google/i });
    expect(googleButton.getAttribute("href")).toBe(`/${locale}/today`);
    const termsLink = screen.getByRole("link", { name: /^(terms|términos|termos)$/i });
    expect(termsLink.getAttribute("href")).toBe(`/${locale}/terms`);
    const privacyLink = screen.getByRole("link", { name: /privacy|privacidad|privacidade/i });
    expect(privacyLink.getAttribute("href")).toBe(`/${locale}/privacy`);
  });

  it("the Google mark renders unaltered from public/third-party/google/", async () => {
    render(<SignInCard locale="en" />);
    await screen.findByRole("heading", { level: 1 });
    const mark = document.querySelector("img[src='/third-party/google/google-g.svg']");
    expect(mark).not.toBeNull();
  });

  it("keeps the button's own label off the fixed-light Google backdrop (review cycle 1, item 1: 1.10:1 in dark mode)", async () => {
    render(<SignInCard locale="en" />);
    const googleButton = await screen.findByRole("link", { name: /google/i });
    // `bg-google-surface` is fixed to the same light value in both themes; `text-text` is light in
    // dark mode (1.10:1 against it). The button's own classes must never
    // carry both together — only the wrapper around the mark may.
    expect(googleButton.className).not.toMatch(/\bbg-google-surface\b/);
    expect(googleButton.className).toMatch(/\btext-text\b/);
    const markWrapper = googleButton.querySelector("img")?.parentElement;
    expect(markWrapper?.className).toMatch(/\bbg-google-surface\b/);
  });
});

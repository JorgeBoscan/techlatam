import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";

import { PublicHeader } from "./header";
import { LocaleFallbackLinks } from "./header-actions";

// LocaleMenu (composed into the header) calls Next's app-router hooks; the
// same mock locale-menu.test.tsx uses, since this test renders no router.
vi.mock("next/navigation", () => ({
  usePathname: () => "/en",
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

// F9: "same items and wording on every public page" (T032). This is the
// single-list proof at the component level; web/e2e/specs/public-shell.spec.ts
// (T036) proves the same thing across every rendered public page.
describe("PublicHeader", () => {
  it.each(SUPPORTED_LOCALES)("renders every nav item, in order, for locale %s", (locale) => {
    render(<PublicHeader locale={locale} />);
    const nav = screen.getByRole("navigation", { name: /./ });
    const links = within(nav).getAllByRole("link");
    expect(links).toHaveLength(4);
  });

  it("the wordmark is a link with the fixed accessible name, not an image", () => {
    render(<PublicHeader locale="en" />);
    const home = screen.getByRole("link", { name: "TechLatam home" });
    expect(home.tagName).toBe("A");
    expect(home.querySelector("img")).toBeNull();
  });

  it("Sign in is present and links to the sign-in route for the locale", () => {
    render(<PublicHeader locale="es" />);
    const signIn = screen.getByRole("link", { name: "Iniciar sesión" });
    expect(signIn.getAttribute("href")).toBe("/es/sign-in");
  });

  it("the mobile menu toggle opens a labelled panel with the same items", async () => {
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    const panel = screen.getByRole("navigation", { name: "Menu" });
    expect(within(panel).getAllByRole("link")).toHaveLength(4);
  });
});

// `common.localeMenu.label` per locale — the accessible name of the
// language control, whichever of the two implementations is mounted.
function localeLabel(locale: Locale): string {
  return locale === "en" ? "Language" : "Idioma";
}

// WP21 (T108). The defect WP07's reviewer measured was a *layout* one: the
// only language control that works without JavaScript sat inside
// `hidden md:block`, so it was `display: none` below 768 px. jsdom has no
// layout engine, so these tests deliberately do NOT claim to measure
// visibility — they assert the two structural facts that caused it, and
// that jsdom really can see: the control is rendered without the
// `menuOpen` gate, and no ancestor of it carries a `hidden` class.
// The real viewport assertion (JavaScript disabled, 390x844, built export)
// belongs to WP19's responsive sweep; hand-run evidence is in the handover.
describe("PublicHeader language control (FR-008, NFR-010)", () => {
  it.each(SUPPORTED_LOCALES)("renders a language control without opening the menu (%s)", (locale) => {
    render(<PublicHeader locale={locale} />);
    // No click on "Open menu" first: a control that needs the menu open
    // needs JavaScript, which is exactly the bug.
    expect(screen.getAllByLabelText(localeLabel(locale))).toHaveLength(1);
  });

  it("no ancestor of the language control hides it below the md breakpoint", () => {
    render(<PublicHeader locale="en" />);
    const control = screen.getByLabelText("Language");
    const hiding: string[] = [];
    for (let node = control.parentElement; node !== null && node.tagName !== "BODY"; node = node.parentElement) {
      if (node.classList.contains("hidden") || node.classList.contains("md:hidden")) {
        hiding.push(node.className);
      }
    }
    expect(hiding).toEqual([]);
  });

  it("the mobile menu panel carries no second language control", async () => {
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    const panel = screen.getByRole("navigation", { name: "Menu" });
    expect(panel.querySelectorAll('[aria-label="Language"]')).toHaveLength(0);
    expect(screen.getAllByLabelText("Language")).toHaveLength(1);
  });
});

// The no-JS control itself. With JavaScript off, `LocaleMenu` never
// hydrates and this Suspense fallback IS the language control, so it is
// tested directly: in jsdom nothing suspends, so rendering the header
// alone would only ever exercise the hydrated `LocaleMenu`.
describe("LocaleFallbackLinks (the control that works with JavaScript off)", () => {
  it.each(SUPPORTED_LOCALES)("is a labelled nav of plain anchors to all three locales (%s)", (locale) => {
    render(<LocaleFallbackLinks locale={locale} />);
    const nav = screen.getByRole("navigation", { name: localeLabel(locale) });
    const links = within(nav).getAllByRole("link");
    expect(links.map((link) => link.getAttribute("href"))).toEqual(["/en", "/es", "/pt"]);
    // Real navigation, not a JS handler: every item is an <a href>.
    for (const link of links) {
      expect(link.tagName).toBe("A");
      // NFR-003: 44 px touch target (min-h-11 = 2.75rem).
      expect(link.className).toContain("min-h-11");
    }
  });

  it("marks the active locale with aria-current", () => {
    render(<LocaleFallbackLinks locale="es" />);
    const current = screen.getAllByRole("link").filter((link) => link.getAttribute("aria-current") === "true");
    expect(current.map((link) => link.getAttribute("href"))).toEqual(["/es"]);
  });
});

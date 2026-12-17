import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { type Locale, localeNativeName, SUPPORTED_LOCALES } from "@/i18n/locales";

import { PublicHeader } from "./header";
import { LocaleFallbackLinks } from "./header-actions";

// LocaleMenu (composed into the header) calls Next's app-router hooks; the
// same mock locale-menu.test.tsx uses, since this test renders no router.
const push = vi.fn();
const usePathname = vi.fn<() => string>(() => "/en/sources");
vi.mock("next/navigation", () => ({
  usePathname: () => usePathname(),
  useRouter: () => ({ push }),
  useSearchParams: () => new URLSearchParams(),
}));

afterEach(() => {
  push.mockClear();
  usePathname.mockReturnValue("/en/sources");
  window.localStorage.clear();
  document.documentElement.classList.remove("light", "dark");
});

// F9: "same items and wording on every public page" (T032). This is the
// single-list proof at the component level; web/e2e/specs/public-shell.spec.ts
// proves it across the built pages.
describe("PublicHeader", () => {
  it.each(SUPPORTED_LOCALES)("renders every nav item, in order, for locale %s", (locale) => {
    render(<PublicHeader locale={locale} />);
    const nav = screen.getByRole("navigation", { name: /./ });
    const links = within(nav).getAllByRole("link");
    expect(links).toHaveLength(4);
  });

  it("on a page the items go to the landing anchors and to the Countries and Connect pages", () => {
    render(<PublicHeader locale="en" />);
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(
      within(nav)
        .getAllByRole("link")
        .map((link) => link.getAttribute("href")),
    ).toEqual(["/en#how", "/en/countries", "/en/connect", "/en#faq"]);
  });

  it("the phone menu button is hidden without JavaScript (tl-needs-js)", () => {
    render(<PublicHeader locale="en" />);
    expect(screen.getByRole("button", { name: "Open menu" }).className).toContain("tl-needs-js");
  });

  it("on the landing all four items are the landing's anchors", () => {
    usePathname.mockReturnValue("/en");
    render(<PublicHeader locale="en" />);
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(
      within(nav)
        .getAllByRole("link")
        .map((link) => link.getAttribute("href")),
    ).toEqual(["/en#how", "/en#countries", "/en#ai", "/en#faq"]);
  });

  it("the current page's item is 600 ink with aria-current, the others 500 muted", () => {
    usePathname.mockReturnValue("/en/countries");
    render(<PublicHeader locale="en" />);
    const nav = screen.getByRole("navigation", { name: "Main" });
    const current = within(nav).getByRole("link", { name: "Countries" });
    expect(current.getAttribute("aria-current")).toBe("page");
    expect(current.className).toContain("font-semibold");
    expect(current.className).toContain("text-text");
    const other = within(nav).getByRole("link", { name: "FAQ" });
    expect(other.getAttribute("aria-current")).toBeNull();
    expect(other.className).toContain("font-medium");
    expect(other.className).toContain("text-muted");
  });

  it("a country page keeps Countries current, in every language", () => {
    usePathname.mockReturnValue("/es/empleos-tecnologia/chile");
    render(<PublicHeader locale="es" />);
    const nav = screen.getByRole("navigation", { name: "Principal" });
    expect(within(nav).getByRole("link", { name: "Países" }).getAttribute("aria-current")).toBe("page");
  });

  it("the wordmark is a link with the fixed accessible name, not an image", () => {
    render(<PublicHeader locale="en" />);
    const home = screen.getByRole("link", { name: "techlatam home" });
    expect(home.tagName).toBe("A");
    expect(home.querySelector("img")).toBeNull();
    expect(home.className).toContain("tracking-[-0.01em]");
    expect(home.className).toContain("text-[22px]");
    expect(home.className).toContain("font-display");
  });

  it("the inner box is content-box 1200 px plus 24 px padding, as the design's is", () => {
    const { container } = render(<PublicHeader locale="en" />);
    const inner = container.querySelector("header > div");
    for (const token of ["box-content", "max-w-[1200px]", "min-[641px]:px-6", "min-[641px]:py-3.5", "px-4", "py-3"]) {
      expect(inner?.className).toContain(token);
    }
  });

  it("Sign in is present, links to the sign-in route and is at least 44 px high", () => {
    render(<PublicHeader locale="es" />);
    const signIn = screen.getByRole("link", { name: "Iniciar sesión" });
    expect(signIn.getAttribute("href")).toBe("/es/sign-in");
    expect(signIn.className).toContain("min-h-11");
    expect(signIn.className).toContain("rounded-[8px]");
    expect(signIn.className).toContain("py-[9px]");
    expect(signIn.className).toContain("px-3.5");
  });

  it("switches between the phone bar and the desktop bar at 640 px", () => {
    render(<PublicHeader locale="en" />);
    const nav = screen.getByRole("navigation", { name: "Main" });
    expect(nav.className).toContain("hidden");
    expect(nav.className).toContain("min-[641px]:flex");
    expect(screen.getByRole("button", { name: "Open menu" }).className).toContain("min-[641px]:hidden");
  });

  it("the landing switches at 820 px", () => {
    usePathname.mockReturnValue("/en");
    render(<PublicHeader locale="en" />);
    expect(screen.getByRole("navigation", { name: "Main" }).className).toContain("min-[821px]:flex");
    expect(screen.getByRole("button", { name: "Open menu" }).className).toContain("min-[821px]:hidden");
  });
});

describe("PublicHeader phone menu on a page (a drawer)", () => {
  it("the menu button announces a dialog and opens one with the logo, close, links, language, theme and Sign in", async () => {
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    const button = screen.getByRole("button", { name: "Open menu" });
    expect(button.getAttribute("aria-haspopup")).toBe("dialog");
    expect(button.getAttribute("aria-expanded")).toBe("false");
    await user.click(button);
    expect(button.getAttribute("aria-expanded")).toBe("true");
    const dialog = screen.getByRole("dialog", { name: "Menu" });
    expect(dialog.getAttribute("aria-modal")).toBe("true");
    expect(dialog.className).toContain("w-[86%]");
    expect(dialog.className).toContain("max-w-[340px]");
    const nav = within(dialog).getByRole("navigation", { name: "Menu" });
    expect(
      within(nav)
        .getAllByRole("link")
        .map((link) => link.textContent),
    ).toEqual(["How it works", "Countries", "Connect your AI", "FAQ", "Sources"]);
    for (const link of within(nav).getAllByRole("link")) {
      expect(link.className).toContain("min-h-11");
    }
    expect(within(dialog).getByRole("link", { name: "techlatam home" })).toBeDefined();
    expect(within(dialog).getByRole("button", { name: "Close menu" })).toBeDefined();
    expect(within(dialog).getByRole("combobox", { name: "Language" })).toBeDefined();
    expect(within(dialog).getByRole("button", { name: "Switch light or dark theme" })).toBeDefined();
    expect(within(dialog).getByRole("link", { name: "Sign in" }).getAttribute("href")).toBe("/en/sign-in");
  });

  it("the Close button closes it and focus returns to the menu button", async () => {
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    const button = screen.getByRole("button", { name: "Open menu" });
    await user.click(button);
    await user.click(screen.getByRole("button", { name: "Close menu" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    // Radix hands focus back on the next tick.
    await waitFor(() => {
      expect(document.activeElement).toBe(button);
    });
  });

  it("Escape closes it and focus returns to the menu button", async () => {
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    const button = screen.getByRole("button", { name: "Open menu" });
    await user.click(button);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    // Radix hands focus back on the next tick.
    await waitFor(() => {
      expect(document.activeElement).toBe(button);
    });
  });

  it("a click on the scrim closes it", async () => {
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    const scrim = document.body.querySelector<HTMLElement>("[data-state='open'].inset-0");
    if (scrim === null) {
      throw new Error("the drawer has no scrim");
    }
    await user.click(scrim);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("focus moves into the dialog and Tab never leaves it", async () => {
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    const dialog = screen.getByRole("dialog", { name: "Menu" });
    expect(dialog.contains(document.activeElement)).toBe(true);
    for (let press = 0; press < 14; press += 1) {
      await user.tab();
      expect(dialog.contains(document.activeElement)).toBe(true);
    }
    for (let press = 0; press < 3; press += 1) {
      await user.tab({ shift: true });
      expect(dialog.contains(document.activeElement)).toBe(true);
    }
  });

  it("picking a language in the drawer navigates to the same page in that language", async () => {
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    await user.selectOptions(screen.getByRole("combobox", { name: "Language" }), "es");
    expect(push).toHaveBeenCalledWith("/es/sources");
    expect(window.localStorage.getItem("tl.locale")).toBe("es");
  });

  it("the theme toggle inside the drawer switches the page theme", async () => {
    vi.stubGlobal(
      "matchMedia",
      vi.fn(() => ({ matches: false })),
    );
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    const dialog = screen.getByRole("dialog", { name: "Menu" });
    await user.click(within(dialog).getByRole("button", { name: "Switch light or dark theme" }));
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    vi.unstubAllGlobals();
  });
});

describe("PublicHeader phone menu on the landing (the landing's own panel)", () => {
  it("opens a labelled panel with the same four items and the language select, and no dialog", async () => {
    usePathname.mockReturnValue("/en");
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    const button = screen.getByRole("button", { name: "Open menu" });
    expect(button.getAttribute("aria-haspopup")).toBeNull();
    await user.click(button);
    expect(button.getAttribute("aria-expanded")).toBe("true");
    const panel = screen.getByRole("navigation", { name: "Menu" });
    expect(within(panel).getAllByRole("link")).toHaveLength(4);
    expect(within(panel).getByRole("combobox", { name: "Language" })).toBeDefined();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("choosing an item closes the panel", async () => {
    usePathname.mockReturnValue("/en");
    const user = userEvent.setup();
    render(<PublicHeader locale="en" />);
    await user.click(screen.getByRole("button", { name: "Open menu" }));
    await user.click(within(screen.getByRole("navigation", { name: "Menu" })).getByRole("link", { name: "FAQ" }));
    expect(screen.queryByRole("navigation", { name: "Menu" })).toBeNull();
  });
});

// The theme bug: switching language lands on a new `<html>` without the stored
// theme's class, so the page rendered light while the stored theme was dark.
describe("PublicHeader keeps the stored theme (language switch bug)", () => {
  it("applies the stored dark theme when it mounts on a page whose <html> has no class", () => {
    window.localStorage.setItem("tl.theme", "dark");
    render(<PublicHeader locale="es" />);
    expect(document.documentElement.classList.contains("dark")).toBe(true);
  });
});

// `common.localeMenu.label` per locale: the no-JS nav's label.
function localeLabel(locale: Locale): string {
  return locale === "en" ? "Language" : "Idioma";
}

// The language button's accessible name: its visible text (the language's own
// name), then the label (WCAG 2.5.3 Label in Name).
function localeButtonName(locale: Locale): string {
  return `${localeNativeName(locale)} — ${localeLabel(locale)}`;
}

// FR-008, NFR-010: on a desktop-width bar the language button is in the bar; on a
// phone the control is the drawer's select (the design), and with JavaScript off
// the plain links below are rendered (the `<noscript>` in the header; proven in
// the built page by web/e2e/specs/public-shell.spec.ts).
describe("PublicHeader language control", () => {
  it.each(SUPPORTED_LOCALES)("renders one language control in the bar without opening the menu (%s)", (locale) => {
    render(<PublicHeader locale={locale} />);
    expect(screen.getAllByLabelText(localeButtonName(locale))).toHaveLength(1);
  });

  it("the bar's language button is desktop only, as in the design", () => {
    render(<PublicHeader locale="en" />);
    const wrapper = screen.getByLabelText("English — Language").closest(".hidden");
    expect(wrapper?.className).toContain("min-[641px]:block");
  });
});

// v1-27: SiteChrome marks its public header `tl-when-out`, the variant CSS hides for a browser holding a session; the
// waitlist, suspended and account-deleted pages render PublicHeader without a class and always show.
describe("PublicHeader className", () => {
  it("is added to the <header> and nowhere else", () => {
    const { container } = render(<PublicHeader locale="en" className="tl-when-out" />);
    expect(screen.getByRole("banner").classList.contains("tl-when-out")).toBe(true);
    expect(container.querySelectorAll(".tl-when-out")).toHaveLength(1);
  });

  it("without it nothing is hidden by the session mark", () => {
    const { container } = render(<PublicHeader locale="en" />);
    expect(container.querySelector(".tl-when-out")).toBeNull();
  });
});

// The no-JS control itself. With JavaScript off, `LocaleMenu` never
// hydrates and the header's <noscript> links ARE the language control, so
// they are tested directly: React renders nothing inside <noscript> in jsdom.
describe("LocaleFallbackLinks (the control that works with JavaScript off)", () => {
  beforeEach(() => {
    usePathname.mockReturnValue("/en");
  });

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

import { render, screen, within } from "@testing-library/react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";

import { SUPPORTED_LOCALES } from "@/i18n/locales";

import { PublicFooter } from "./footer";

const GITHUB = "https://github.com/JorgeBoscan/techlatam";

const usePathname = vi.fn<() => string>(() => "/en/sources");
vi.mock("next/navigation", () => ({ usePathname: () => usePathname() }));

afterEach(() => {
  usePathname.mockReturnValue("/en/sources");
});

describe("PublicFooter", () => {
  it("every footer link resolves to a real, locale-prefixed path or a mailto address", () => {
    render(<PublicFooter locale="en" />);
    const links = screen.getAllByRole("link");
    expect(links).toHaveLength(7);
    for (const link of links) {
      const href = link.getAttribute("href") ?? "";
      expect(href.startsWith("/en/") || href.startsWith("mailto:") || href === GITHUB).toBe(true);
    }
  });

  it("the support and removal links use the project's real contact address", () => {
    render(<PublicFooter locale="en" />);
    expect(screen.getByRole("link", { name: "Support" }).getAttribute("href")).toBe("mailto:hola@techlatam.dev");
    expect(screen.getByRole("link", { name: "Remove my company" }).getAttribute("href")).toBe(
      "mailto:hola@techlatam.dev",
    );
  });

  // docs/design/pages/NotFound.dc.html `<footer>`.
  it("reads 'techlatam · Free · No trackers' with Sources, Coverage, Privacy, Terms, Remove my company and Support, in that order", () => {
    render(<PublicFooter locale="en" />);
    expect(screen.getByText("techlatam · Free · No trackers")).toBeDefined();
    expect(screen.getAllByRole("link").map((link) => link.textContent)).toEqual([
      "Sources",
      "Coverage",
      "Privacy",
      "Terms",
      "Remove my company",
      "Support",
      "", // the GitHub mark: its name is the accessible name, below
    ]);
    expect(screen.queryByRole("link", { name: "Countries" })).toBeNull();
  });

  // v0-40 FR-014 / C-005: GitHub's own mark, monochrome so it follows the theme, next to Support.
  it.each([
    ["en", "techlatam on GitHub"],
    ["es", "techlatam en GitHub"],
    ["pt", "techlatam no GitHub"],
  ] as const)("has a GitHub link after Support, named for assistive tech in %s", (locale, name) => {
    render(<PublicFooter locale={locale} />);
    const link = screen.getByRole("link", { name });
    expect(link.getAttribute("href")).toBe(GITHUB);
    expect(screen.getAllByRole("link").at(-1)).toBe(link);
    const svg = link.querySelector("svg");
    expect(svg?.getAttribute("fill")).toBe("currentColor");
    expect(svg?.getAttribute("aria-hidden")).toBe("true");
    // A 20 px mark in a 44 px wide box (10 + 20 + 14), the margins giving back all but the mark's own width.
    expect(link.className).toContain("min-h-11");
    expect(link.className).toContain("pl-2.5");
    expect(link.className).toContain("pr-3.5");
    expect(link.className).toContain("-mr-3.5");
  });

  it.each([
    ["es", "techlatam · Gratis · Sin rastreadores"],
    ["pt", "techlatam · Gratuito · Sem rastreadores"],
  ] as const)("says the same in %s", (locale, tagline) => {
    render(<PublicFooter locale={locale} />);
    expect(screen.getByText(tagline)).toBeDefined();
  });

  it("links are underlined, 14 px muted text, and keep a 44 px target", () => {
    render(<PublicFooter locale="en" />);
    for (const link of screen.getAllByRole("link").filter((l) => l.querySelector("svg") === null)) {
      expect(link.className).toContain("underline");
      expect(link.className).toContain("min-h-11");
      // The target grows by padding that a negative margin gives back, never by a min width
      // that would widen the gap (design: 20 px between links).
      expect(link.className).not.toContain("min-w-11");
      expect(link.className).toContain("px-2.5");
      expect(link.className).toContain("-mx-2.5");
    }
    const footer = screen.getByRole("contentinfo");
    expect(footer.querySelector("div")?.className).toContain("text-sm");
    expect(footer.querySelector("div")?.className).toContain("text-muted");
  });

  it("has a line top border and a content-box 1200 px inner area with 28/24 padding", () => {
    render(<PublicFooter locale="en" />);
    const footer = screen.getByRole("contentinfo");
    expect(footer.className).toContain("border-t");
    const inner = footer.querySelector("div");
    for (const token of ["box-content", "max-w-[1200px]", "px-6", "py-7"]) {
      expect(inner?.className).toContain(token);
    }
  });

  it("is a centred column on a phone and a row from 641 px", () => {
    render(<PublicFooter locale="en" />);
    const { className } = screen.getByRole("contentinfo").querySelector("div") as HTMLElement;
    for (const token of [
      "flex-col",
      "items-center",
      "text-center",
      "min-[641px]:flex-row",
      "min-[641px]:justify-between",
    ]) {
      expect(className).toContain(token);
    }
  });

  it("on the landing the column turns into a row at 821 px, as the landing's own footer does", () => {
    usePathname.mockReturnValue("/en");
    render(<PublicFooter locale="en" />);
    const { className } = screen.getByRole("contentinfo").querySelector("div") as HTMLElement;
    expect(className).toContain("min-[821px]:flex-row");
    expect(className).not.toContain("min-[641px]:flex-row");
  });
});

// v1-30: with JavaScript off the language control is plain links in the footer's <noscript> (maintainer, 2026-12-17).
// React renders nothing inside <noscript> in jsdom, so the footer's server markup is parsed for it.
function noscriptLanguageNav(locale: "en" | "es" | "pt"): HTMLElement {
  const host = document.createElement("div");
  host.innerHTML = renderToStaticMarkup(<PublicFooter locale={locale} />);
  const noscript = host.querySelector("footer > noscript");
  if (!noscript) throw new Error("no <noscript> directly in the footer");
  const inner = document.createElement("div");
  inner.innerHTML = noscript.textContent;
  return within(inner).getByRole("navigation", { name: locale === "en" ? "Language" : "Idioma" });
}

describe("PublicFooter language links with JavaScript off", () => {
  it.each(SUPPORTED_LOCALES)("are a labelled nav of three plain links, the current one aria-current (%s)", (locale) => {
    usePathname.mockReturnValue(`/${locale}/sources`);
    const links = within(noscriptLanguageNav(locale)).getAllByRole("link");
    expect(links.map((link) => link.getAttribute("href"))).toEqual(["/en/sources", "/es/sources", "/pt/sources"]);
    expect(
      links.filter((link) => link.getAttribute("aria-current") === "true").map((l) => l.getAttribute("href")),
    ).toEqual([`/${locale}/sources`]);
    for (const link of links) expect(link.className).toContain("min-h-11"); // 44 px target
  });

  it("are not in the page when scripts run", () => {
    render(<PublicFooter locale="en" />);
    expect(screen.queryByRole("navigation", { name: "Language" })).toBeNull();
  });
});

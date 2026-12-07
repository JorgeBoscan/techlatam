import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { PublicFooter } from "./footer";

const usePathname = vi.fn<() => string>(() => "/en/sources");
vi.mock("next/navigation", () => ({ usePathname: () => usePathname() }));

afterEach(() => {
  usePathname.mockReturnValue("/en/sources");
});

describe("PublicFooter", () => {
  it("every footer link resolves to a real, locale-prefixed path or a mailto address", () => {
    render(<PublicFooter locale="en" />);
    const links = screen.getAllByRole("link");
    expect(links).toHaveLength(6);
    for (const link of links) {
      const href = link.getAttribute("href") ?? "";
      expect(href.startsWith("/en/") || href.startsWith("mailto:")).toBe(true);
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
    ]);
    expect(screen.queryByRole("link", { name: "Countries" })).toBeNull();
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
    for (const link of screen.getAllByRole("link")) {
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

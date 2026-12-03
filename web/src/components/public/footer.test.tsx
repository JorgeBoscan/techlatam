import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { PublicFooter } from "./footer";

describe("PublicFooter", () => {
  it("every footer link resolves to a real, locale-prefixed path or a mailto address", () => {
    render(<PublicFooter locale="en" />);
    const links = screen.getAllByRole("link");
    expect(links.length).toBeGreaterThanOrEqual(6);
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
});

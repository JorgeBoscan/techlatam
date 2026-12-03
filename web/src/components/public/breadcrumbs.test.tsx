import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { Breadcrumbs } from "./breadcrumbs";

describe("Breadcrumbs", () => {
  it("renders nothing on a top-level page (a one-item trail is not a trail)", () => {
    const { container } = render(<Breadcrumbs locale="en" trail={[{ label: "Home", href: "/en" }]} />);
    expect(container.firstChild).toBeNull();
  });

  it("renders nothing with an empty trail", () => {
    const { container } = render(<Breadcrumbs locale="en" trail={[]} />);
    expect(container.firstChild).toBeNull();
  });

  it("links every level but the last, and marks the current page with aria-current", () => {
    render(
      <Breadcrumbs
        locale="en"
        trail={[{ label: "Home", href: "/en" }, { label: "Countries", href: "/en/countries" }, { label: "Chile" }]}
      />,
    );
    expect(screen.getByRole("link", { name: "Home" }).getAttribute("href")).toBe("/en");
    expect(screen.getByRole("link", { name: "Countries" }).getAttribute("href")).toBe("/en/countries");
    const current = screen.getByText("Chile");
    expect(current.getAttribute("aria-current")).toBe("page");
    expect(current.tagName).not.toBe("A");
  });
});

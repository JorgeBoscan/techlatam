import { render, screen } from "@testing-library/react";
import { renderToString } from "react-dom/server";
import { afterEach, describe, expect, it } from "vitest";

import { ConnectLoading } from "@/components/app/shell/page-loading";

import { DocsNav } from "./docs-nav";

afterEach(() => {
  window.location.hash = "";
});

/** The names of the links marked current. */
function current(): string[] {
  return screen
    .getAllByRole("link")
    .filter((link) => link.getAttribute("aria-current") !== null)
    .map((link) => link.textContent);
}

describe("DocsNav (v1-29 FR-004)", () => {
  it("marks no section on the first render and the one named by the hash after effects", () => {
    window.location.hash = "#limits";
    // The first render, as the static page and the hydrating browser draw it: no effects have run.
    expect(renderToString(<DocsNav locale="en" />)).not.toContain("aria-current");
    render(<DocsNav locale="en" />);
    expect(current()).toEqual(["Limits"]);
  });

  it("the loading variant marks no section on its first render", () => {
    window.location.hash = "#limits";
    expect(renderToString(<ConnectLoading locale="en" title="Connect your AI" />)).not.toContain("aria-current");
  });

  it("with no hash, Quick start becomes current once the hash is read", () => {
    render(<DocsNav locale="en" />);
    expect(current()).toEqual(["Quick start"]);
  });

  it("a hash that names no section marks none", () => {
    window.location.hash = "#nowhere";
    render(<DocsNav locale="en" />);
    expect(current()).toEqual([]);
  });
});

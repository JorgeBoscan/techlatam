import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { LimitsSection, SourceSection, ToolsSection } from "./docs-sections";

// T087 — the page's prose sections. Each assertion below pairs an
// absence check with a positive control so a near-empty section cannot
// pass vacuously (coordinator note: "a test that finds no admin
// capability passes on an empty component").

describe("ToolsSection (T087, PRD §12.1)", () => {
  it("lists exactly v0's four tools by name, and none of F8's later ones", () => {
    render(<ToolsSection locale="en" />);
    const codeEls = screen.getAllByRole("listitem").map((item) => item.querySelector("code")?.textContent);
    expect(codeEls).toStrictEqual(["set_profile", "list_new_jobs", "get_job", "update_job_status"]);

    // The absence check that would pass vacuously on its own: it only
    // means something paired with the four-item list just asserted above.
    const bodyText = document.body.textContent.toLowerCase();
    for (const unbuilt of ["search", "apply_kit", "report", "preferences"]) {
      expect(bodyText).not.toContain(unbuilt);
    }
  });
});

describe("SourceSection (T087, ARCHITECTURE §11)", () => {
  it("has a heading and a copyable example of the source object's shape", () => {
    render(<SourceSection locale="en" />);
    screen.getByRole("heading", { name: "The source object" });
    const example = screen.getByTestId("source-example");
    const parsed = JSON.parse(example.textContent) as { source?: { url?: unknown; name?: unknown } };
    expect(parsed.source?.name).toBeTruthy();
    expect(parsed.source?.url).toBeTruthy();
  });
});

describe("LimitsSection (T087, ARCHITECTURE §16, C-010)", () => {
  it("states the no-admin property explicitly, next to real heading and body text", () => {
    render(<LimitsSection locale="en" />);
    screen.getByRole("heading", { name: "Limits" });
    const noAdmin = screen.getByTestId("limits-no-admin").textContent;
    expect(noAdmin.toLowerCase()).toContain("never grants admin");
  });

  it("never hardcodes a specific rate-limit number in the copy", () => {
    render(<LimitsSection locale="en" />);
    const body = screen.getByText(/rate limit/i).textContent;
    // A positive control proving this section has real prose at all,
    // paired with the absence check that matters: no digit anywhere in
    // it — a specific limit number would always be one.
    expect(body.length).toBeGreaterThan(20);
    expect(/\d/.test(body)).toBe(false);
  });
});

import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";

import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { AgentSection, LimitsSection, SourceSection, ToolsSection } from "./docs-sections";

// T087 — the page's prose sections. Each assertion below pairs an
// absence check with a positive control so a near-empty section cannot
// pass vacuously (coordinator note: "a test that finds no admin
// capability passes on an empty component").

describe("ToolsSection (T087, PRD §12.1)", () => {
  it("lists every tool the MCP server offers, found in schemas/mcp, with its Read or Write badge", () => {
    // The tool set is read from the contract, not listed a second time here: a new schema without a page row (or a
    // row without a schema) fails this test (v0-33, DECISIONS 2026-12-09).
    const dir = resolve(__dirname, "../../../../../../schemas/mcp");
    // The admin-only tools (AdminToolNames in internal/mcpserver/tools_admin.go) have a schema but are never
    // shown on this public page (v1-02).
    const adminOnly = ["list_unknown_terms"];
    const offered = readdirSync(dir)
      .filter((file) => file.endsWith(".input.json"))
      .map((file) => file.replace(".input.json", ""))
      .filter((name) => !adminOnly.includes(name))
      .sort((a, b) => a.localeCompare(b));
    expect(offered.length, "schemas/mcp has tools").toBeGreaterThan(0);

    render(<ToolsSection locale="en" />);
    const rows = screen
      .getAllByRole("row")
      .slice(1)
      .map((row) =>
        within(row)
          .getAllByRole("cell")
          .map((cell) => cell.textContent),
      );
    const toolRows = rows.filter(([kind]) => kind !== "Prompt");
    expect(toolRows.map((cells) => cells[1]).sort((a, b) => (a ?? "").localeCompare(b ?? ""))).toStrictEqual(offered);
    // The first row is the screen-reader-only header.
    expect(screen.getAllByRole("columnheader")).toHaveLength(3);
    // The WRITE / READ badge of ConnectAI.dc.html comes first in each row; the writers are the tools without
    // readOnlyHint in internal/mcpserver/tools.go.
    const writers = ["add_job", "report_job", "set_preferences", "set_profile", "update_job_status"];
    for (const [kind, name] of toolRows) expect(kind, name).toBe(writers.includes(name ?? "") ? "Write" : "Read");
  });

  it("lists every prompt the MCP server registers, found in internal/mcpserver/prompts.go, with a Prompt badge", () => {
    // No schema file exists for prompts, so the registered names are read from the Go source: the `Prompt… = "name"`
    // constants that `RegisterPrompts` uses as `Name: Prompt…` (maintainer Q9, v0-33).
    const source = readFileSync(resolve(__dirname, "../../../../../../internal/mcpserver/prompts.go"), "utf8");
    const values = new Map([...source.matchAll(/(Prompt\w+)\s*=\s*"([^"]+)"/g)].map((m) => [m[1], m[2]]));
    const registered = [...source.matchAll(/Name:\s+(Prompt\w+)/g)]
      .map((m) => values.get(m[1] ?? ""))
      .sort((a, b) => (a ?? "").localeCompare(b ?? ""));
    expect(registered.length, "prompts.go registers prompts").toBeGreaterThan(0);

    render(<ToolsSection locale="en" />);
    const prompts = screen
      .getAllByRole("row")
      .slice(1)
      .map((row) =>
        within(row)
          .getAllByRole("cell")
          .map((cell) => cell.textContent),
      )
      .filter(([kind]) => kind === "Prompt");
    expect(prompts.map((cells) => cells[1]).sort((a, b) => (a ?? "").localeCompare(b ?? ""))).toStrictEqual(registered);
  });

  it("describes each tool in the words of ConnectAI.dc.html (en), word for word", () => {
    const design = readFileSync(resolve(__dirname, "../../../../../../docs/design/pages/ConnectAI.dc.html"), "utf8");
    const words = [
      "Send your profile (from your CV, built by your AI)",
      "Country, work modes, salary, exclusions",
      "Your profile and next allowed CV update",
      "Today's ranked jobs, with sources",
      "Search by role, skills, country, salary",
      "One job with its breakdown",
      "Saved, applied, interview, offer, discarded",
      "Questions, requirements met and missing",
      "Report wrong location, salary or a closed job",
      "Add a job you found elsewhere (private to you)",
      "Turn your CV into a profile, on your side",
    ];
    for (const sentence of words) expect(design, sentence).toContain(`>${sentence}<`);
    render(<ToolsSection locale="en" />);
    const what = screen
      .getAllByRole("row")
      .slice(1)
      .map((row) => within(row).getAllByRole("cell")[2]?.textContent);
    // The prompt rows follow the tools; the design's tailor_cv row is replaced by the server's draft_application.
    expect(what.slice(0, words.length)).toStrictEqual(words);
  });
});

describe("SourceSection (T087, ARCHITECTURE §11)", () => {
  it("has a heading and an example of the source object's shape", () => {
    render(<SourceSection locale="en" />);
    screen.getByRole("heading", { name: "The source object" });
    const example = screen.getByTestId("source-example");
    // The design shows a fragment (`"source": { ... }`), which parses once wrapped in braces.
    const parsed = JSON.parse(`{${example.textContent}}`) as { source?: { url?: unknown; name?: unknown } };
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

// v0-40 T010: the section for people who would rather run their own agent. Every claim in it is one the reference
// agent's README makes (runs on your computer; a free local model or any OpenAI-compatible or Anthropic model; reads
// the CV locally and never sends it to the job server; reviews today's jobs against the CV; never applies).
describe("AgentSection (v0-40)", () => {
  it.each([
    ["en", "Run your own agent", "Never applies for you"],
    ["es", "Ejecuta tu propio agente", "Nunca postula por ti"],
    ["pt", "Rode seu próprio agente", "Nunca se candidata por você"],
  ] as const)("has its heading, the claims and the repo link in %s", (locale, heading, neverApplies) => {
    render(<AgentSection locale={locale} />);
    screen.getByRole("heading", { level: 2, name: heading });
    expect(screen.getByText(neverApplies, { exact: false })).toBeTruthy();
    const link = screen.getByRole("link", { name: /techlatam-agent/ });
    expect(link.getAttribute("href")).toBe("https://github.com/JorgeBoscan/techlatam-agent");
    expect(link.getAttribute("rel")).toContain("noopener");
  });

  it("shows the install line as a code block, framed as an example to follow or fork", () => {
    render(<AgentSection locale="en" />);
    expect(screen.getByTestId("agent-install").textContent).toBe(
      "uv tool install git+https://github.com/JorgeBoscan/techlatam-agent",
    );
    expect(screen.getByText("Install it, as an example to follow or fork:")).toBeTruthy();
  });
});

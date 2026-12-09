import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { MCP_SERVER_URL, TOKEN_PLACEHOLDER } from "./mcp-config";
import { SetupSteps } from "./setup-steps";

// T088 — one component, two variants. The placeholder variant must carry
// `YOUR_TOKEN` and no real value; the filled-in variant must carry the
// real value. The only difference between the two is the `token` prop.

const REAL_TOKEN = "tl_mock_abc123";

describe("SetupSteps (T088)", () => {
  it("renders the five tabs of SetupSteps.dc.html, in its order", () => {
    render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} className="gap-3" />);
    const tabs = screen
      .getAllByRole("tab")
      .map((tab) => tab.getAttribute("data-testid"))
      .filter((id) => id?.startsWith("setup-tab-"));
    expect(tabs).toStrictEqual([
      "setup-tab-claudeDesktop",
      "setup-tab-claudeCode",
      "setup-tab-codex",
      "setup-tab-cursor",
      "setup-tab-other",
    ]);
  });

  it("the placeholder variant contains YOUR_TOKEN and never a real token", async () => {
    const user = userEvent.setup();
    render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} className="gap-3" />);
    await user.click(screen.getByTestId("setup-mode-token-claudeDesktop"));
    expect(screen.getByTestId("setup-code-claudeDesktop").textContent).toContain(TOKEN_PLACEHOLDER);
    expect(screen.getByTestId("setup-code-claudeDesktop").textContent).not.toContain(REAL_TOKEN);
  });

  it("the filled-in variant carries the real value in every tab's code block", async () => {
    const user = userEvent.setup();
    render(<SetupSteps locale="en" token={REAL_TOKEN} className="gap-3" />);

    for (const id of ["claudeDesktop", "claudeCode", "codex", "cursor", "other"]) {
      await user.click(screen.getByTestId(`setup-tab-${id}`));
      const codeBlock = screen.getByTestId(`setup-code-${id}`);
      const envBlock = screen.queryByTestId(`setup-env-${id}`);
      const text = codeBlock.textContent + (envBlock?.textContent ?? "");
      expect(text).toContain(REAL_TOKEN);
      expect(text).not.toContain(TOKEN_PLACEHOLDER);
    }
  });

  it("writes the commands the way the design shows them (double quotes, one-line headers)", async () => {
    const user = userEvent.setup();
    render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} className="gap-3" />);

    await user.click(screen.getByTestId("setup-tab-claudeCode"));
    expect(screen.getByTestId("setup-code-claudeCode").textContent).toContain(
      '--header "Authorization: Bearer YOUR_TOKEN"',
    );
    await user.click(screen.getByTestId("setup-tab-codex"));
    await user.click(screen.getByTestId("setup-mode-token-codex"));
    expect(screen.getByTestId("setup-env-codex").textContent).toBe('export TECHLATAM_TOKEN="YOUR_TOKEN"');
    await user.click(screen.getByTestId("setup-tab-cursor"));
    expect(screen.getByTestId("setup-code-cursor").textContent).toContain(
      '"headers": { "Authorization": "Bearer ${env:TECHLATAM_TOKEN}" }',
    );
  });

  it("a token containing a quote survives shell-quoting in claudeCode's header and the shared env line", async () => {
    const user = userEvent.setup();
    const tricky = `tl_mock_o'brien$x`;
    render(<SetupSteps locale="en" token={tricky} className="gap-3" />);

    await user.click(screen.getByTestId("setup-tab-claudeCode"));
    // `shellQuote` wraps the whole header value, escaping the embedded `'`
    // to `'\''` (mcp-config.ts): the quote must not end the shell word, and
    // the `$` must not be expanded (so no double-quoted form for this value).
    expect(screen.getByTestId("setup-code-claudeCode").textContent).toContain(
      `--header 'Authorization: Bearer tl_mock_o'\\''brien$x'`,
    );

    await user.click(screen.getByTestId("setup-tab-cursor"));
    expect(screen.getByTestId("setup-env-cursor").textContent).toContain(`'tl_mock_o'\\''brien$x'`);
  });

  it.each([
    ["en", TOKEN_PLACEHOLDER],
    ["es", TOKEN_PLACEHOLDER],
    ["pt", TOKEN_PLACEHOLDER],
    ["en", REAL_TOKEN],
  ] as const)(
    "Claude Desktop (%s) points to claude.ai/customize/connectors as a link, in both modes (v0-29)",
    (locale, token) => {
      render(<SetupSteps locale={locale} token={token} className="gap-3" />);
      const link = screen.getByRole("link", { name: "claude.ai/customize/connectors" });
      expect(link.getAttribute("href")).toBe("https://claude.ai/customize/connectors");
      const text = link.closest("p")?.textContent ?? "";
      expect(text).toContain("techlatam");
      expect(text).not.toMatch(/^In Claude Desktop: Customize/);
    },
  );

  it("opens on Sign in for the placeholder variant and on Use a token for a real token (FR-016)", () => {
    const { unmount } = render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} className="gap-3" />);
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Sign in (URL only)" }).checked).toBe(true);
    expect(screen.getByTestId("setup-url-claudeDesktop").textContent).toBe(MCP_SERVER_URL);
    expect(screen.queryByTestId("setup-code-claudeDesktop")).toBeNull();
    unmount();

    render(<SetupSteps locale="en" token={REAL_TOKEN} className="gap-3" />);
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Use a token" }).checked).toBe(true);
    expect(screen.queryByTestId("setup-url-claudeDesktop")).toBeNull();
  });

  it("Sign in shows the URL and never a token, in the three tabs that offer it; the choice follows the tab", async () => {
    const user = userEvent.setup();
    const { container } = render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} className="gap-3" />);
    for (const id of ["claudeDesktop", "codex", "other"]) {
      await user.click(screen.getByTestId(`setup-tab-${id}`));
      expect(screen.getByTestId(`setup-url-${id}`).textContent).toBe(MCP_SERVER_URL);
      expect(container.textContent).not.toContain(TOKEN_PLACEHOLDER);
    }
    await user.click(screen.getByTestId("setup-mode-token-other"));
    await user.click(screen.getByTestId("setup-tab-claudeDesktop"));
    expect(screen.getByRole<HTMLInputElement>("radio", { name: "Use a token" }).checked).toBe(true);
  });

  it("Claude Code and Cursor stay token-only: no Sign in option, same blocks in both variants", async () => {
    const user = userEvent.setup();
    render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} className="gap-3" />);
    for (const id of ["claudeCode", "cursor"]) {
      await user.click(screen.getByTestId(`setup-tab-${id}`));
      expect(screen.queryByRole("radio")).toBeNull();
      expect(screen.getByTestId(`setup-code-${id}`).textContent).toContain("techlatam");
    }
  });

  it("the token option's blocks are exactly what they were before the Sign in option", async () => {
    const user = userEvent.setup();
    render(<SetupSteps locale="en" token={REAL_TOKEN} className="gap-3" />);
    const text = (id: string): string | null => screen.getByTestId(id).textContent;
    expect(text("setup-code-claudeDesktop")).toBe(
      `URL: ${MCP_SERVER_URL}\nAuthentication: No sign in\nRequest header: Authorization = Bearer ${REAL_TOKEN}`,
    );
    await user.click(screen.getByTestId("setup-tab-codex"));
    await user.click(screen.getByTestId("setup-mode-token-codex"));
    expect(text("setup-code-codex")).toBe(
      `[mcp_servers.techlatam]\nurl = "${MCP_SERVER_URL}"\nbearer_token_env_var = "TECHLATAM_TOKEN"`,
    );
    expect(text("setup-env-codex")).toBe(`export TECHLATAM_TOKEN="${REAL_TOKEN}"`);
    await user.click(screen.getByTestId("setup-tab-other"));
    expect(text("setup-code-other")).toBe(
      `URL: ${MCP_SERVER_URL}\nTransport: Streamable HTTP\nHeader: Authorization: Bearer ${REAL_TOKEN}`,
    );
  });

  it("has no per-block copy button: the design draws none, and the token's own button is in the dialog", () => {
    render(<SetupSteps locale="en" token={REAL_TOKEN} className="gap-3" />);
    expect(screen.queryByRole("button")).toBeNull();
  });
});

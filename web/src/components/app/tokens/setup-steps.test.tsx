import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";

import { TOKEN_PLACEHOLDER } from "./mcp-config";
import { SetupSteps } from "./setup-steps";

// T088 — one component, two variants. The placeholder variant must carry
// `YOUR_TOKEN` and no real value; the filled-in variant must carry the
// real value. The only difference between the two is the `token` prop.

const REAL_TOKEN = "tl_mock_abc123";

describe("SetupSteps (T088)", () => {
  it("renders the five tabs of SetupSteps.dc.html, in its order", () => {
    render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} className="gap-3" />);
    const tabs = screen.getAllByRole("tab").map((tab) => tab.getAttribute("data-testid"));
    expect(tabs).toStrictEqual([
      "setup-tab-claudeDesktop",
      "setup-tab-claudeCode",
      "setup-tab-codex",
      "setup-tab-cursor",
      "setup-tab-other",
    ]);
  });

  it("the placeholder variant contains YOUR_TOKEN and never a real token", () => {
    render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} className="gap-3" />);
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

  it("has no per-block copy button: the design draws none, and the token's own button is in the dialog", () => {
    render(<SetupSteps locale="en" token={REAL_TOKEN} className="gap-3" />);
    expect(screen.queryByRole("button")).toBeNull();
  });
});

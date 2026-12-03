import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { stubClipboard } from "./clipboard-test-helper";
import { TOKEN_PLACEHOLDER } from "./mcp-config";
import { SetupSteps } from "./setup-steps";

// T088 — one component, two variants. The placeholder variant must carry
// `YOUR_TOKEN` and no real value; the filled-in variant must carry the
// real value. The only difference between the two is the `token` prop.

const REAL_TOKEN = "tl_mock_abc123";

describe("SetupSteps (T088)", () => {
  it("renders six tabs, in PRD F9's order", () => {
    render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} />);
    const tabs = screen.getAllByRole("tab").map((tab) => tab.getAttribute("data-testid"));
    expect(tabs).toStrictEqual([
      "setup-tab-claudeDesktop",
      "setup-tab-claudeCode",
      "setup-tab-chatgpt",
      "setup-tab-codex",
      "setup-tab-cursor",
      "setup-tab-other",
    ]);
  });

  it("the placeholder variant contains YOUR_TOKEN and never a real token", () => {
    render(<SetupSteps locale="en" token={TOKEN_PLACEHOLDER} />);
    expect(screen.getByTestId("setup-code-claudeDesktop").textContent).toContain(TOKEN_PLACEHOLDER);
    expect(screen.getByTestId("setup-code-claudeDesktop").textContent).not.toContain(REAL_TOKEN);
  });

  it("the filled-in variant carries the real value in every tab's code block", async () => {
    const user = userEvent.setup();
    render(<SetupSteps locale="en" token={REAL_TOKEN} />);

    for (const id of ["claudeDesktop", "claudeCode", "chatgpt", "codex", "cursor", "other"]) {
      await user.click(screen.getByTestId(`setup-tab-${id}`));
      const codeBlock = screen.getByTestId(`setup-code-${id}`);
      const envBlock = screen.queryByTestId(`setup-env-${id}`);
      const text = codeBlock.textContent + (envBlock?.textContent ?? "");
      expect(text).toContain(REAL_TOKEN);
      expect(text).not.toContain(TOKEN_PLACEHOLDER);
    }
  });

  it("a token containing a single quote survives shell-quoting in claudeCode's header and the shared env line", async () => {
    const user = userEvent.setup();
    const tricky = `tl_mock_o'brien`;
    render(<SetupSteps locale="en" token={tricky} />);

    await user.click(screen.getByTestId("setup-tab-claudeCode"));
    // `shellQuote` wraps the whole header value, escaping the embedded `'`
    // to `'\''` (mcp-config.ts) — the quote must not end the shell word.
    expect(screen.getByTestId("setup-code-claudeCode").textContent).toContain(
      `--header 'Authorization: Bearer tl_mock_o'\\''brien'`,
    );

    await user.click(screen.getByTestId("setup-tab-cursor"));
    // `envCode` wraps just the token, so here the escaped quote sits
    // directly next to the surrounding quote marks.
    expect(screen.getByTestId("setup-env-cursor").textContent).toContain(`'tl_mock_o'\\''brien'`);
  });

  it("the copy button copies the exact block and confirms", async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    const unstub = stubClipboard(writeText);

    render(<SetupSteps locale="en" token={REAL_TOKEN} />);
    const code = screen.getByTestId("setup-code-claudeDesktop").textContent;
    await user.click(screen.getByTestId("setup-code-claudeDesktop-copy"));

    expect(writeText).toHaveBeenCalledWith(code);
    screen.getByText("Copied");
    unstub();
  });

  it("degrades to a visible, selectable fallback when the clipboard is denied", async () => {
    const user = userEvent.setup();
    const unstub = stubClipboard(() => Promise.reject(new Error("denied")));

    render(<SetupSteps locale="en" token={REAL_TOKEN} />);
    await user.click(screen.getByTestId("setup-code-claudeDesktop-copy"));

    await screen.findByTestId("setup-code-claudeDesktop-status");
    expect(screen.getByTestId("setup-code-claudeDesktop-status").textContent).not.toBe("");
    unstub();
  });
});

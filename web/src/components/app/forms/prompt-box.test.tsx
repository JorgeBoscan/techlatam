import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { stubClipboard } from "@/components/app/tokens/clipboard-test-helper";
import { SUPPORTED_LOCALES } from "@/i18n/locales";
import prompts from "@/lib/mcp-prompt.json";

import { PromptBox } from "./prompt-box";

// The MCP profile_from_cv prompt's shared body with an ending, per language, read from the files the Go server embeds.
const part = (name: string, locale: string): string =>
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- fixed file names in internal/mcpserver, never input
  readFileSync(
    resolve(__dirname, "../../../../../internal/mcpserver", `profile_prompt_${name}.${locale}.txt`),
    "utf8",
  ).trim();
const pasteFor = (locale: string): string => `${part("body", locale)} ${part("paste_end", locale)}`;
const mcpFor = (locale: string): string => `${part("body", locale)} ${part("mcp_end", locale)}`;
const MCP_PROMPT = pasteFor("en");

describe("PromptBox", () => {
  let restore: (() => void) | undefined;
  afterEach(() => {
    restore?.();
    restore = undefined;
    vi.useRealTimers();
  });

  it("asks for the JSON document only and names no tool: a plain AI chat has no set_profile tool", () => {
    render(<PromptBox locale="en" />);
    const text = screen.getByTestId("prompt-box-text").textContent;
    expect(text).toContain("Reply with only that JSON document");
    expect(text).not.toMatch(/set_profile|tool/);
  });

  it("the MCP variant ends with the set_profile call, shows a numbered h3 heading and copies that text", async () => {
    const writeText = vi.fn(() => Promise.resolve());
    restore = stubClipboard(writeText);
    const mcp = mcpFor("en");
    render(<PromptBox locale="en" variant="mcp" heading="3. Copy the prompt" intro="Paste it into your assistant." />);
    expect(screen.getByRole("heading", { level: 3, name: "3. Copy the prompt" })).not.toBeNull();
    expect(screen.getByTestId("prompt-box-text").textContent).toBe(mcp);
    expect(mcp).toContain("set_profile");
    await userEvent.click(screen.getByRole("button", { name: "Copy prompt" }));
    expect(writeText).toHaveBeenCalledWith(mcp);
  });

  it("shows the profile prompt in the page's language, paste and MCP variants, and the three differ", () => {
    const seen = new Set<string>();
    for (const locale of SUPPORTED_LOCALES) {
      for (const [variant, want] of [
        ["paste", pasteFor(locale)],
        ["mcp", mcpFor(locale)],
      ] as const) {
        const { unmount } = render(<PromptBox locale={locale} variant={variant} />);
        expect(screen.getByTestId("prompt-box-text").textContent).toBe(want);
        if (variant === "paste") seen.add(want);
        unmount();
      }
    }
    expect(seen.size).toBe(SUPPORTED_LOCALES.length);
  });

  it("copies the shown language's text, not the English one", async () => {
    for (const locale of ["es", "pt"] as const) {
      const writeText = vi.fn(() => Promise.resolve());
      const undo = stubClipboard(writeText);
      const { unmount } = render(<PromptBox locale={locale} variant="mcp" />);
      await userEvent.click(screen.getByRole("button", { name: /./u }));
      expect(writeText).toHaveBeenCalledWith(mcpFor(locale));
      expect(writeText).not.toHaveBeenCalledWith(mcpFor("en"));
      unmount();
      undo();
    }
  });

  it("the generated file holds exactly the supported locales", () => {
    expect(Object.keys(prompts).sort((a, b) => a.localeCompare(b))).toEqual(
      [...SUPPORTED_LOCALES].sort((a, b) => a.localeCompare(b)),
    );
  });

  it("copies the prompt and says Copied for 2 seconds", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const writeText = vi.fn(() => Promise.resolve());
    const user = userEvent.setup({ advanceTimers: (ms) => vi.advanceTimersByTime(ms) });
    restore = stubClipboard(writeText);
    render(<PromptBox locale="en" />);

    await user.click(screen.getByRole("button", { name: "Copy prompt" }));

    expect(writeText).toHaveBeenCalledWith(MCP_PROMPT);
    expect(screen.getByRole("button", { name: "Copied" })).toBeTruthy();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2000);
    });
    expect(screen.getByRole("button", { name: "Copy prompt" })).toBeTruthy();
  });

  it("selects the prompt and says to copy it by hand when the browser blocks copying", async () => {
    const user = userEvent.setup();
    restore = stubClipboard(() => Promise.reject(new Error("denied")));
    render(<PromptBox locale="en" />);

    await user.click(screen.getByRole("button", { name: "Copy prompt" }));

    expect(screen.getByRole("status").textContent).toMatch(/select and copy/i);
    expect(window.getSelection()?.toString()).toBe(MCP_PROMPT);
  });
});

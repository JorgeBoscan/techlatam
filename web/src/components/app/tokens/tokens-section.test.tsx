process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";

import { TOKEN_PLACEHOLDER } from "./mcp-config";
import { TokensSection } from "./tokens-section";

// FR-045 — the Connect page's standalone "Setup steps" dialog (reachable
// at any time, independently of token creation) must pass the literal
// placeholder, never a real token, into the shared SetupSteps component.

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

function renderSection() {
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <TokensSection locale="en" />
    </QueryClientProvider>,
  );
}

describe("TokensSection's standalone setup-steps dialog (FR-045)", () => {
  it("shows the YOUR_TOKEN placeholder, reachable without creating a token first", async () => {
    const user = userEvent.setup();
    renderSection();

    await user.click(screen.getByTestId("setup-steps-trigger"));
    // The dialog opens on "Sign in" (FR-016); the placeholder, and its intro line, live under "Use a token".
    expect(screen.queryByText(/Replace YOUR_TOKEN/)).toBeNull();
    await user.click(await screen.findByTestId("setup-mode-token-claudeDesktop"));
    expect(screen.getByText(/Replace YOUR_TOKEN/)).toBeTruthy();
    const code = await screen.findByTestId("setup-code-claudeDesktop");
    // Positive control: the block really does render real content, so an
    // empty/unmounted dialog could not pass the absence check below.
    expect(code.textContent).toContain(TOKEN_PLACEHOLDER);
    expect(code.textContent).not.toMatch(/tl_mock_/);
  });
});

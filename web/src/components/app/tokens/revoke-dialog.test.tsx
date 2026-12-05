process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";

import { clearAllMockRouteFailures, resetMockState, setMockLatencyMs, setMockRouteFailure } from "@/lib/api-mock";
import { USER_TOKENS } from "@/lib/api-mock/fixtures/users";

import { TokenList } from "./token-list";

// T091 — revocation with confirmation. Rendered through TokenList (not a
// bare RevokeTokenDialog) so the trigger is the real row button Radix
// restores focus to, same composition as the live page.

const [NEVER_USED, USED] = USER_TOKENS;

async function renderList() {
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <TokenList locale="en" />
    </QueryClientProvider>,
  );
  await screen.findByTestId("token-list");
}

async function openRevokeFor(user: ReturnType<typeof userEvent.setup>, tokenId: string) {
  await user.click(screen.getByTestId(`token-revoke-${tokenId}`));
  screen.getByRole("dialog");
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  clearAllMockRouteFailures();
});

describe("RevokeTokenDialog (T091)", () => {
  it("names the specific token being revoked, not a bare confirmation", async () => {
    if (!NEVER_USED || !USED) throw new Error("fixture must seed at least two tokens");
    const user = userEvent.setup();
    await renderList();

    await openRevokeFor(user, NEVER_USED.id);
    const firstDialog = screen.getByRole("dialog").textContent;
    expect(firstDialog).toContain(NEVER_USED.name);
    expect(firstDialog).not.toContain(USED.name);
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    await openRevokeFor(user, USED.id);
    const secondDialog = screen.getByRole("dialog").textContent;
    expect(secondDialog).toContain(USED.name);
    expect(secondDialog).not.toContain(NEVER_USED.name);
  });

  it("reads like the design: name, then created and last used (or never used), a close button, a danger confirm", async () => {
    if (!NEVER_USED || !USED) throw new Error("fixture must seed at least two tokens");
    const user = userEvent.setup();
    await renderList();

    await openRevokeFor(user, NEVER_USED.id);
    expect(screen.getByRole("dialog").textContent).toMatch(/· created .+ · never used/);
    screen.getByRole("button", { name: "Close" });
    await user.keyboard("{Escape}");

    await openRevokeFor(user, USED.id);
    expect(screen.getByRole("dialog").textContent).toMatch(/· created .+ · last used .+/);
  });

  it("confirming removes the row without a page reload", async () => {
    if (!NEVER_USED) throw new Error("fixture must seed a token");
    const user = userEvent.setup();
    await renderList();

    screen.getByTestId(`token-row-${NEVER_USED.id}`);
    await openRevokeFor(user, NEVER_USED.id);
    await user.click(screen.getByTestId(`token-revoke-confirm-${NEVER_USED.id}`));

    await waitFor(() => {
      expect(screen.queryByTestId(`token-row-${NEVER_USED.id}`)).toBeNull();
    });
  });

  it("cancelling revokes nothing and returns focus to the row's revoke button", async () => {
    if (!NEVER_USED) throw new Error("fixture must seed a token");
    const user = userEvent.setup();
    await renderList();

    const trigger = screen.getByTestId(`token-revoke-${NEVER_USED.id}`);
    await user.click(trigger);
    screen.getByRole("dialog");

    await user.click(screen.getByText("Cancel"));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });

    // Still present — nothing was revoked.
    screen.getByTestId(`token-row-${NEVER_USED.id}`);
    expect(document.activeElement).toBe(trigger);
  });

  it("a failed revocation shows an explicit error and keeps the row", async () => {
    if (!NEVER_USED) throw new Error("fixture must seed a token");
    setMockRouteFailure("DELETE /v1/me/tokens/{id}", { status: 500, message: "boom" });
    const user = userEvent.setup();
    await renderList();

    await openRevokeFor(user, NEVER_USED.id);
    await user.click(screen.getByTestId(`token-revoke-confirm-${NEVER_USED.id}`));

    await waitFor(() => {
      expect(screen.getByTestId("token-revoke-error")).toBeTruthy();
    });
    // The row must still be there: a "removed" row alongside a silent
    // failure would be the security misconception T091 exists to prevent.
    expect(screen.getByTestId(`token-row-${NEVER_USED.id}`)).toBeTruthy();
  });

  it("revoking the last token leaves the empty, creation-inviting state", async () => {
    const user = userEvent.setup();
    await renderList();

    for (const token of USER_TOKENS) {
      await openRevokeFor(user, token.id);
      await user.click(screen.getByTestId(`token-revoke-confirm-${token.id}`));
      await waitFor(() => {
        expect(screen.queryByTestId(`token-row-${token.id}`)).toBeNull();
      });
    }

    await waitFor(() => {
      screen.getByTestId("tokens-empty");
    });
  });
});

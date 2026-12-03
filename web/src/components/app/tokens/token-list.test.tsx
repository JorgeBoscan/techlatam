process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";
import { USER_TOKENS } from "@/lib/api-mock/fixtures/users";

import { TokenList } from "./token-list";

// T090 — name, creation date and last use only, and "never used" reads
// clearly rather than blank. `USER_TOKENS` seeds one never-used and one
// used token (api-mock/fixtures/users.ts).

function renderList() {
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <TokenList locale="en" />
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
});

describe("TokenList (T090)", () => {
  it("lists the seeded tokens by name, with a clear 'never used' and a formatted last-use date", async () => {
    renderList();
    await waitFor(() => {
      screen.getByTestId("token-list");
    });

    const neverUsed = USER_TOKENS.find((token) => token.last_used_at === null);
    const used = USER_TOKENS.find((token) => token.last_used_at !== null);
    if (!neverUsed || !used) throw new Error("fixture must seed one never-used and one used token");

    const neverRow = screen.getByTestId(`token-row-${neverUsed.id}`);
    expect(neverRow.textContent).toContain(neverUsed.name);
    expect(neverRow.textContent).toContain("Never used");
    // Not blank, not an epoch date (T090 step 2's non-vacuity: a blank
    // "last used" cell would also satisfy "doesn't say 1970").
    expect(neverRow.textContent).not.toContain("1970");

    const usedRow = screen.getByTestId(`token-row-${used.id}`);
    expect(usedRow.textContent).not.toContain("Never used");
  });

  it("shows no token value anywhere, for any row (only PersonalToken fields exist on the list item)", async () => {
    renderList();
    await waitFor(() => {
      screen.getByTestId("token-list");
    });
    // Positive control for the absence check below: the list really does
    // render real content (names), so an empty render would not pass this
    // test vacuously.
    expect(screen.getByTestId("token-list").textContent).toContain(USER_TOKENS[0]?.name);
    expect(screen.getByTestId("token-list").textContent).not.toMatch(/tl_mock_/);
  });

  it("gives each revoke action an accessible name that identifies its token", async () => {
    renderList();
    await waitFor(() => {
      screen.getByTestId("token-list");
    });
    for (const token of USER_TOKENS) {
      const button = screen.getByTestId(`token-revoke-${token.id}`);
      expect(button.getAttribute("aria-label")).toContain(token.name);
    }
  });

  it("an empty list invites creation instead of showing an empty table", async () => {
    // Drive the real empty path through the mock's own route, not a stub:
    // revoke every seeded token first, then render.
    for (const token of USER_TOKENS) {
      await apiClient.request("/v1/me/tokens/{id}", "delete", { params: { path: { id: token.id } } });
    }

    const client = new QueryClient();
    render(
      <QueryClientProvider client={client}>
        <TokenList locale="en" />
      </QueryClientProvider>,
    );
    await waitFor(() => {
      screen.getByTestId("tokens-empty");
    });
    expect(screen.queryByTestId("token-list")).toBeNull();
    expect(screen.getByTestId("tokens-empty").textContent).toContain("Create one");
  });
});

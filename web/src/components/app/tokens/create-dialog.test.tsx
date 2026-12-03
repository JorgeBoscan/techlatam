process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs } from "@/lib/api-mock";

import { stubClipboard } from "./clipboard-test-helper";
import { CreateTokenDialog } from "./create-dialog";

// T092 — the deliverable: the token value must never leave the dialog's
// local state. Five absence assertions (cache, storage, DOM after
// confirmation, URL, console) PLUS the positive control proving the
// value really is visible while it should be — an absence check against
// a dialog that showed nothing would pass every one of the five
// trivially (T092 edge case, Risks & Mitigations).

/** Recursively scans a value for a string equal to `needle` (same shape as me.test.tsx's scan, inlined here since this is a component test rather than a hook test). */
function containsValue(value: unknown, needle: string, seen = new Set<unknown>()): boolean {
  if (value === needle) return true;
  if (!value || typeof value !== "object" || seen.has(value)) return false;
  seen.add(value);
  return Object.values(value).some((entry) => containsValue(entry, needle, seen));
}

function cacheContainsValue(client: QueryClient, needle: string): boolean {
  const inQueries = client
    .getQueryCache()
    .getAll()
    .some((query) => containsValue(query.state.data, needle));
  const inMutations = client
    .getMutationCache()
    .getAll()
    .some((mutation) => containsValue(mutation.state.data, needle));
  return inQueries || inMutations;
}

function storageContainsValue(storage: Storage, needle: string): boolean {
  for (let i = 0; i < storage.length; i += 1) {
    const key = storage.key(i);
    if (key && (key.includes(needle) || storage.getItem(key)?.includes(needle))) return true;
  }
  return false;
}

function renderDialog() {
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <CreateTokenDialog locale="en" />
    </QueryClientProvider>,
  );
  return client;
}

async function createToken(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByTestId("token-create-trigger"));
  await user.type(screen.getByTestId("token-name"), "Claude Desktop on my laptop");
  await user.click(screen.getByTestId("token-submit"));
  await waitFor(() => {
    screen.getByTestId("token-value");
  });
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  localStorage.clear();
  sessionStorage.clear();
});

afterEach(() => {
  localStorage.clear();
  sessionStorage.clear();
});

describe("CreateTokenDialog — the token value never leaks (T092, data-model.md)", () => {
  it("positive control: the value IS visible in the Created state and IS what the copy button copies", async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    const unstub = stubClipboard(writeText);

    renderDialog();
    await createToken(user);

    const shown = screen.getByTestId("token-value").textContent;
    expect(shown).toMatch(/^tl_mock_[0-9a-f]+$/);

    await user.click(screen.getByTestId("token-value-copy"));
    expect(writeText).toHaveBeenCalledWith(shown);

    // The real value is also inside the filled-in setup steps (T089 step 3).
    // Only the active tab's panel is mounted, so switch to one first.
    await user.click(screen.getByTestId("setup-tab-claudeCode"));
    expect(screen.getByTestId("setup-code-claudeCode").textContent).toContain(shown);

    unstub();
  });

  it("after confirmation: absent from the DOM, the query/mutation cache, storage, the URL, and the console", async () => {
    const user = userEvent.setup();
    const consoleSpy = {
      log: vi.spyOn(console, "log").mockImplementation(() => undefined),
      warn: vi.spyOn(console, "warn").mockImplementation(() => undefined),
      error: vi.spyOn(console, "error").mockImplementation(() => undefined),
      info: vi.spyOn(console, "info").mockImplementation(() => undefined),
      debug: vi.spyOn(console, "debug").mockImplementation(() => undefined),
    };

    const client = renderDialog();
    await createToken(user);
    const token = screen.getByTestId("token-value").textContent;
    expect(token).toBeTruthy();

    await user.click(screen.getByTestId("token-confirm"));
    await waitFor(() => {
      expect(screen.queryByTestId("token-value")).toBeNull();
    });

    expect(document.body.textContent).not.toContain(token);
    expect(document.documentElement.innerHTML).not.toContain(token);
    expect(cacheContainsValue(client, token)).toBe(false);
    expect(storageContainsValue(localStorage, token)).toBe(false);
    expect(storageContainsValue(sessionStorage, token)).toBe(false);
    expect(window.location.href).not.toContain(token);

    for (const spy of Object.values(consoleSpy)) {
      for (const call of spy.mock.calls) {
        expect(containsValue(call, token)).toBe(false);
      }
      spy.mockRestore();
    }
  });

  it("escaping the Created state also discards the value (dismissible + Escape, data-model.md invariant 2)", async () => {
    const user = userEvent.setup();
    renderDialog();
    await createToken(user);
    const token = screen.getByTestId("token-value").textContent;

    // An outside click is ignored while the value is shown: `dismissible`
    // is only false in the Created step.
    fireEvent.pointerDown(document.body);
    fireEvent.click(document.body);
    screen.getByTestId("token-value");

    // The warning that escaping costs the value is shown before it happens.
    screen.getByTestId("token-once-warning");

    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByTestId("token-value")).toBeNull();
    });
    expect(document.body.textContent).not.toContain(token);
  });

  it("a failed creation leaves no dialog state implying a token exists", async () => {
    const user = userEvent.setup();
    renderDialog();

    await user.click(screen.getByTestId("token-create-trigger"));
    await user.click(screen.getByTestId("token-submit"));

    // Empty name: rejected client-side, no request sent, no Created state.
    screen.getByTestId("token-name");
    expect(screen.queryByTestId("token-value")).toBeNull();
  });
});

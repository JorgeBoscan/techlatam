process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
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

/** The open state is the caller's (the Setup steps dialog hands over to this one), so the test owns it too. */
function Harness() {
  const [open, setOpen] = useState(false);
  return <CreateTokenDialog locale="en" open={open} onOpenChange={setOpen} />;
}

function renderDialog() {
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <Harness />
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

  it("while the token is shown there is one way out: no close button, Escape and an outside click do nothing", async () => {
    const user = userEvent.setup();
    renderDialog();
    await createToken(user);

    // TokenShown.dc.html has no close button; "Done, I copied it" is the only control that closes it.
    expect(screen.queryByRole("button", { name: "Close" })).toBeNull();

    await user.keyboard("{Escape}");
    fireEvent.pointerDown(document.body);
    fireEvent.click(document.body);
    screen.getByTestId("token-value");
    // A generated id, never a fixed one: the panel on onboarding holds the same warning (v0-36).
    expect(screen.getByRole("dialog").getAttribute("aria-describedby")).toBe(
      screen.getByTestId("token-once-warning").id,
    );

    await user.click(screen.getByTestId("token-confirm"));
    await waitFor(() => {
      expect(screen.queryByTestId("token-value")).toBeNull();
    });
  });

  it("opening the dialog again after Done starts a new creation, never showing the old token", async () => {
    const user = userEvent.setup();
    renderDialog();
    await createToken(user);
    const token = screen.getByTestId("token-value").textContent;
    await user.click(screen.getByTestId("token-confirm"));
    await waitFor(() => {
      expect(screen.queryByTestId("token-value")).toBeNull();
    });

    await user.click(screen.getByTestId("token-create-trigger"));
    screen.getByTestId("token-name");
    expect(screen.queryByTestId("token-value")).toBeNull();
    expect(document.body.textContent).not.toContain(token);
  });

  it("while the request runs the button is aria-disabled (it keeps the focus) and a second press creates nothing", async () => {
    // The request is held on a gate the test opens itself, so the pending state is there to see however loaded the run is.
    let release: () => void = () => undefined;
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const real = apiClient.request.bind(apiClient);
    const request = vi.spyOn(apiClient, "request").mockImplementation(async (...args: Parameters<typeof real>) => {
      await gate;
      return real(...args);
    });
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByTestId("token-create-trigger"));
    await user.type(screen.getByTestId("token-name"), "only one");
    const submit = screen.getByTestId("token-submit");
    submit.focus();
    await user.keyboard("{Enter}");

    await waitFor(() => {
      expect(submit.getAttribute("aria-disabled")).toBe("true");
    });
    expect(submit.hasAttribute("disabled")).toBe(false);
    expect(document.activeElement).toBe(submit);
    await user.click(submit);
    await user.click(submit);
    expect(screen.queryByTestId("token-value")).toBeNull();
    release();
    await waitFor(() => {
      screen.getByTestId("token-value");
    });
    // One request, one token.
    expect(request.mock.calls.filter(([path, method]) => path === "/v1/me/tokens" && method === "post")).toHaveLength(
      1,
    );
    request.mockRestore();
  });

  it("every way out of the naming step drops what was typed: Cancel, the close button, Escape", async () => {
    const user = userEvent.setup();
    renderDialog();
    for (const close of [
      () => user.click(screen.getByRole("button", { name: "Cancel" })),
      () => user.click(screen.getByRole("button", { name: "Close" })),
      () => user.keyboard("{Escape}"),
    ]) {
      await user.click(screen.getByTestId("token-create-trigger"));
      await user.type(screen.getByTestId("token-name"), "typed");
      await close();
      await waitFor(() => {
        expect(screen.queryByTestId("token-name")).toBeNull();
      });
    }
    await user.click(screen.getByTestId("token-create-trigger"));
    expect(screen.getByTestId<HTMLInputElement>("token-name").value).toBe("");
  });

  it("the Copy token button becomes Copied and keeps the keyboard focus", async () => {
    const user = userEvent.setup();
    const unstub = stubClipboard(vi.fn().mockResolvedValue(undefined));
    renderDialog();
    await createToken(user);

    const copy = screen.getByRole("button", { name: "Copy token" });
    await user.click(copy);
    const copied = await screen.findByRole("button", { name: "Copied" });
    expect(copied).toBe(copy);
    expect(document.activeElement).toBe(copy);
    expect(screen.getByRole("status").textContent).toBe("Copied");
    unstub();
  });

  it("a denied clipboard selects the token and says how to copy it", async () => {
    const user = userEvent.setup();
    const unstub = stubClipboard(() => Promise.reject(new Error("denied")));
    renderDialog();
    await createToken(user);

    await user.click(screen.getByTestId("token-value-copy"));
    await waitFor(() => {
      expect(screen.getByTestId("token-value-status").textContent).not.toBe("");
    });
    expect(window.getSelection()?.toString()).toBe(screen.getByTestId("token-value").textContent);
    unstub();
  });

  it("the naming step ties its help text to the input and names the close button", async () => {
    const user = userEvent.setup();
    renderDialog();
    await user.click(screen.getByTestId("token-create-trigger"));

    const input = screen.getByTestId("token-name");
    const help = document.getElementById(input.getAttribute("aria-describedby") ?? "");
    expect(help?.textContent).toContain("never gives admin access");
    screen.getByRole("button", { name: "Close" });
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

process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type * as NextNavigation from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { AdminUsers } from "./admin-users";

vi.mock("next/navigation", async (importOriginal) => ({
  ...(await importOriginal<typeof NextNavigation>()),
  useRouter: () => ({ replace: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

const WITH_PROFILE = "valentina.rojas@example.test";
const NO_PROFILE = "ana.sample@example.test";
const OPEN = "Open profile (reason required)";
const PROFILE_PATH = "/v1/admin/users/{id}/profile";
/** The client before any spy, so a test can answer one route itself and pass the rest through. */
const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;

let client: QueryClient;

function renderUsers() {
  client = new QueryClient();
  return render(
    <QueryClientProvider client={client}>
      <AdminUsers locale="en" />
    </QueryClientProvider>,
  );
}

function profileCalls(sent: { mock: { calls: unknown[][] } }): unknown[][] {
  return sent.mock.calls.filter(([path]) => path === PROFILE_PATH);
}

/** Picks the user, presses Open profile and returns the dialog. */
async function askFor(user: ReturnType<typeof userEvent.setup>, email: string, picked = false): Promise<HTMLElement> {
  if (!picked) await user.click(await screen.findByRole("button", { name: `Actions for ${email}` }));
  await user.click(screen.getByRole("button", { name: OPEN }));
  return screen.findByRole("dialog");
}

async function openWith(user: ReturnType<typeof userEvent.setup>, email: string, reason: string): Promise<void> {
  const dialog = await askFor(user, email);
  await user.type(within(dialog).getByRole("textbox"), reason);
  await user.click(within(dialog).getByRole("button", { name: "Open profile" }));
  await waitFor(() => {
    expect(screen.queryByRole("dialog")).toBeNull();
  });
}

beforeEach(() => {
  vi.restoreAllMocks();
  Element.prototype.scrollIntoView = vi.fn();
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      observe = vi.fn();
      disconnect = vi.fn();
    },
  );
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

describe("Open profile", () => {
  it("is a secondary button in the User actions card, after Grant and before Reset", async () => {
    const user = userEvent.setup();
    renderUsers();
    await user.click(await screen.findByRole("button", { name: `Actions for ${WITH_PROFILE}` }));
    const card = screen.getByRole("region", { name: "User actions" });
    const labels = within(card)
      .getAllByRole("button")
      .map((b) => b.textContent);
    expect(labels).toStrictEqual(["Ban", "Grant AI access", OPEN, "Reset account"]);
  });

  it("opens the reason dialog, and a blank reason shows the error and sends nothing", async () => {
    const user = userEvent.setup();
    const sent = vi.spyOn(apiClient, "request");
    renderUsers();
    const dialog = await askFor(user, WITH_PROFILE);
    expect(within(dialog).getByText("Open this profile?")).toBeTruthy();
    await user.type(within(dialog).getByRole("textbox"), "   ");
    await user.click(within(dialog).getByRole("button", { name: "Open profile" }));
    expect(within(dialog).getByText("Enter a reason")).toBeTruthy();
    expect(profileCalls(sent)).toHaveLength(0);
    expect(screen.queryByRole("region", { name: /^Profile:/ })).toBeNull();
  });

  it("sends the trimmed reason once and shows the profile card, with no inputs", async () => {
    const user = userEvent.setup();
    const sent = vi.spyOn(apiClient, "request");
    renderUsers();
    await openWith(user, WITH_PROFILE, "  wrong work modes ");
    expect(profileCalls(sent)).toHaveLength(1);
    expect(profileCalls(sent)[0]?.[2]).toStrictEqual({
      params: { path: { id: expect.any(String) as unknown } },
      body: { reason: "wrong work modes" },
    });
    const card = await screen.findByRole("region", { name: `Profile: ${WITH_PROFILE}` });
    expect(within(card).getByText("Opened for support. This view is recorded in the audit log.")).toBeTruthy();
    for (const text of [
      "From your CV",
      "Preferences",
      "Backend engineer, Platform engineer",
      "Santiago",
      "crypto, gambling",
    ]) {
      expect(within(card).getByText(text)).toBeTruthy();
    }
    expect(within(card).queryAllByRole("textbox")).toHaveLength(0);
    expect(card.querySelector("a, input, textarea, select")).toBeNull();
  });

  it("says a user with no profile has none", async () => {
    const user = userEvent.setup();
    renderUsers();
    await openWith(user, NO_PROFILE, "why");
    const card = await screen.findByRole("region", { name: `Profile: ${NO_PROFILE}` });
    expect(within(card).getByText("This user has no profile yet.")).toBeTruthy();
  });

  it("Close profile removes the card and returns focus to the button", async () => {
    const user = userEvent.setup();
    renderUsers();
    await openWith(user, WITH_PROFILE, "why");
    await user.click(await screen.findByRole("button", { name: "Close profile" }));
    expect(screen.queryByRole("region", { name: /^Profile:/ })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole("button", { name: OPEN }));
  });

  it("picking another user removes it", async () => {
    const user = userEvent.setup();
    renderUsers();
    await openWith(user, WITH_PROFILE, "why");
    await screen.findByRole("region", { name: /^Profile:/ });
    await user.click(screen.getByRole("button", { name: `Actions for ${NO_PROFILE}` }));
    expect(screen.queryByRole("region", { name: /^Profile:/ })).toBeNull();
  });

  it("switching tab removes it", async () => {
    const user = userEvent.setup();
    renderUsers();
    await openWith(user, WITH_PROFILE, "why");
    await screen.findByRole("region", { name: /^Profile:/ });
    await user.click(screen.getByRole("button", { name: /^Active/ }));
    expect(screen.queryByRole("region", { name: /^Profile:/ })).toBeNull();
  });

  it("a pagehide event removes it", async () => {
    const user = userEvent.setup();
    renderUsers();
    await openWith(user, WITH_PROFILE, "why");
    await screen.findByRole("region", { name: /^Profile:/ });
    // No act, no waiting: the page may be frozen into the bfcache the moment pagehide returns.
    window.dispatchEvent(new Event("pagehide"));
    expect(screen.queryByRole("region", { name: /^Profile:/ })).toBeNull();
  });

  it("closing after a failed request leaves no mutation holding the reason or the error", async () => {
    const user = userEvent.setup();
    vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) =>
      path === PROFILE_PATH ? Promise.reject(new Error("boom")) : real(path, ...rest),
    );
    renderUsers();
    const dialog = await askFor(user, WITH_PROFILE);
    await user.type(within(dialog).getByRole("textbox"), "private reason");
    await user.click(within(dialog).getByRole("button", { name: "Open profile" }));
    await waitFor(() => {
      expect(
        client
          .getMutationCache()
          .getAll()
          .some((m) => m.state.error !== null),
      ).toBe(true);
    });
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(client.getMutationCache().getAll()).toHaveLength(0);
  });

  it("keeps neither the profile nor the reason in any cache, and a reopen needs a new reason and a second request", async () => {
    const user = userEvent.setup();
    const sent = vi.spyOn(apiClient, "request");
    renderUsers();
    await openWith(user, WITH_PROFILE, "first reason");
    await screen.findByRole("region", { name: /^Profile:/ });
    const held = (): string =>
      JSON.stringify([
        ...client
          .getMutationCache()
          .getAll()
          .map((m) => [m.state.data, m.state.variables]),
        client
          .getQueryCache()
          .getAll()
          .map((q) => q.state.data),
      ]);
    expect(held()).not.toContain("Backend engineer");
    expect(held()).not.toContain("first reason");
    await user.click(screen.getByRole("button", { name: "Close profile" }));
    expect(
      client
        .getMutationCache()
        .getAll()
        .filter((m) => m.state.data !== undefined),
    ).toHaveLength(0);
    const dialog = await askFor(user, WITH_PROFILE, true);
    expect(within(dialog).getByRole<HTMLTextAreaElement>("textbox").value).toBe("");
    await user.type(within(dialog).getByRole("textbox"), "second reason");
    await user.click(within(dialog).getByRole("button", { name: "Open profile" }));
    await screen.findByRole("region", { name: /^Profile:/ });
    expect(profileCalls(sent)).toHaveLength(2);
  });

  it("renders free text from the profile as plain text", async () => {
    const user = userEvent.setup();
    const hostile = "<img src=x onerror=alert(1)>";
    vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) =>
      path === PROFILE_PATH
        ? Promise.resolve({
            profile: { schema: "profile.v1", target_titles: [hostile], location: { city: "<b>Lima</b>" } },
          })
        : real(path, ...rest),
    );
    renderUsers();
    await openWith(user, WITH_PROFILE, "why");
    const card = await screen.findByRole("region", { name: /^Profile:/ });
    expect(within(card).getByText(hostile)).toBeTruthy();
    expect(within(card).getByText("<b>Lima</b>")).toBeTruthy();
    expect(card.querySelector("img, b, a")).toBeNull();
  });
});

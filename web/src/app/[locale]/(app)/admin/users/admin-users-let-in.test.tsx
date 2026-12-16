process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type * as NextNavigation from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { AdminUsers } from "./admin-users";

vi.mock("next/navigation", async (importOriginal) => ({
  ...(await importOriginal<typeof NextNavigation>()),
  useRouter: () => ({ replace: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

const WAITING = "diego.martinez@example.test"; // a waitlisted account of the mock
const ACTIVE = "valentina.rojas@example.test";
const LET_IN = "/v1/admin/users/{id}/let-in";
/** The client before any spy, so a test can refuse one route and pass the rest through. */
const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;

function renderUsers() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminUsers locale="en" />
    </QueryClientProvider>,
  );
}

async function loaded(): Promise<void> {
  await screen.findByRole("table", { name: "Users" });
}

function letInCalls(sent: { mock: { calls: unknown[][] } }): unknown[][] {
  return sent.mock.calls.filter(([path]) => path === LET_IN);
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

describe("Let in", () => {
  it("is a button on each waitlisted row, in place of Actions, and on no other row", async () => {
    renderUsers();
    await loaded();
    // The first page holds 8 rows: two of the three waitlisted accounts are on it.
    expect(screen.getAllByRole("button", { name: /^Let in / })).toHaveLength(2);
    const waiting = screen.getByRole("cell", { name: WAITING, hidden: true }).closest("tr") as HTMLElement;
    expect(within(waiting).getByRole("button", { name: `Let in ${WAITING}` }).textContent).toBe("Let in");
    expect(within(waiting).queryByRole("button", { name: /^Actions for/ })).toBeNull();
    const active = screen.getByRole("cell", { name: ACTIVE, hidden: true }).closest("tr") as HTMLElement;
    expect(within(active).queryByRole("button", { name: /^Let in/ })).toBeNull();
    expect(within(active).getByRole("button", { name: `Actions for ${ACTIVE}` })).toBeTruthy();
  });

  it("opens a confirm dialog naming the email, and Cancel sends nothing", async () => {
    const user = userEvent.setup();
    const sent = vi.spyOn(apiClient, "request");
    renderUsers();
    await loaded();
    await user.click(screen.getByRole("button", { name: `Let in ${WAITING}` }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(`Let ${WAITING} in?`)).toBeTruthy();
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(letInCalls(sent)).toHaveLength(0);
    expect(screen.getByRole("button", { name: `Let in ${WAITING}` })).toBeTruthy();
  });

  it("sends exactly one request on confirm, then the row reads Active and the Waitlist count drops by one", async () => {
    const user = userEvent.setup();
    const sent = vi.spyOn(apiClient, "request");
    renderUsers();
    await loaded();
    expect(screen.getByRole("button", { name: /^Waitlist \(3\)$/ })).toBeTruthy();
    await user.click(screen.getByRole("button", { name: `Let in ${WAITING}` }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Let in" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(letInCalls(sent)).toHaveLength(1);
    expect(letInCalls(sent)[0]?.[2]).toStrictEqual({ params: { path: { id: expect.any(String) as unknown } } });
    expect(await screen.findByRole("button", { name: /^Waitlist \(2\)$/ })).toBeTruthy();
    const row = screen.getByRole("cell", { name: WAITING, hidden: true }).closest("tr") as HTMLElement;
    expect(within(row).getByText("Active")).toBeTruthy();
    expect(within(row).getByRole("button", { name: `Actions for ${WAITING}` })).toBeTruthy();
    expect(screen.getAllByRole("status").map((el) => el.textContent)).toContain(`${WAITING} can now sign in.`);
  });

  it("sends the note when one is typed", async () => {
    const user = userEvent.setup();
    const sent = vi.spyOn(apiClient, "request");
    renderUsers();
    await loaded();
    await user.click(screen.getByRole("button", { name: `Let in ${WAITING}` }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByRole("textbox"), "  invited by Ana ");
    await user.click(within(dialog).getByRole("button", { name: "Let in" }));
    await waitFor(() => {
      expect(letInCalls(sent)).toHaveLength(1);
    });
    expect(letInCalls(sent)[0]?.[2]).toStrictEqual({
      params: { path: { id: expect.any(String) as unknown } },
      body: { note: "invited by Ana" },
    });
  });

  it("shows the conflict line when the account is no longer waitlisted, and keeps the dialog open", async () => {
    const user = userEvent.setup();
    vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) =>
      path === LET_IN ? Promise.reject(new ApiError(409, "conflict", "no")) : real(path, ...rest),
    );
    renderUsers();
    await loaded();
    await user.click(screen.getByRole("button", { name: `Let in ${WAITING}` }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Let in" }));
    expect((await within(dialog).findByRole("alert")).textContent).toMatch(/./);
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
});

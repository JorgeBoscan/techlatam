process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type * as NextNavigation from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";

import { AdminUsers } from "./admin-users";

let searchParams = new URLSearchParams();
vi.mock("next/navigation", async (importOriginal) => ({
  ...(await importOriginal<typeof NextNavigation>()),
  useRouter: () => ({ replace: vi.fn() }),
  useSearchParams: () => searchParams,
}));

const GRANTED = "andres.perez@example.test"; // the mock's one account that holds a grant
const PLAIN = "valentina.rojas@example.test";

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

function row(email: string): HTMLElement {
  const tr = screen.getByRole("cell", { name: email, hidden: true }).closest("tr");
  if (!tr) throw new Error(`no row for ${email}`);
  return tr;
}

async function pick(user: ReturnType<typeof userEvent.setup>, email: string): Promise<HTMLElement> {
  await user.click(screen.getByRole("button", { name: `Actions for ${email}` }));
  return screen.findByRole("region", { name: "User actions" });
}

beforeEach(() => {
  searchParams = new URLSearchParams();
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

describe("the AI granted marker", () => {
  it("is on the row of an account with a grant and on no other", async () => {
    renderUsers();
    await loaded();
    expect(within(row(GRANTED)).getByText("AI granted")).toBeTruthy();
    expect(within(row(PLAIN)).queryByText("AI granted")).toBeNull();
    expect(screen.getAllByText("AI granted")).toHaveLength(1);
  });
});

describe("the created-today filter", () => {
  it("is off by default, narrows the list to today's sign-ups when pressed and comes off again", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const filter = within(screen.getByRole("group", { name: "Other filters" })).getByRole("button", {
      name: "Created today",
    });
    expect(filter.getAttribute("aria-pressed")).toBe("false");
    expect(screen.getAllByRole("row").length).toBeGreaterThan(3);

    await user.click(filter);
    await waitFor(() => {
      expect(screen.getAllByRole("row")).toHaveLength(3); // the header and the two accounts created today
    });
    expect(filter.getAttribute("aria-pressed")).toBe("true");
    expect(screen.queryByRole("cell", { name: PLAIN, hidden: true })).toBeNull();

    await user.click(filter);
    await waitFor(() => {
      expect(screen.getAllByRole("row").length).toBeGreaterThan(3);
    });
  });

  it("starts on when the page is opened from the burst link (?created=today) and asks the server for it", async () => {
    searchParams = new URLSearchParams("created=today");
    const sent = vi.spyOn(apiClient, "request");
    renderUsers();
    await loaded();
    expect(screen.getByRole("button", { name: "Created today" }).getAttribute("aria-pressed")).toBe("true");
    expect(sent).toHaveBeenCalledWith(
      "/v1/admin/users",
      "get",
      expect.objectContaining({ params: { query: expect.objectContaining({ created: "today" }) as unknown } }),
    );
    expect(screen.queryByRole("cell", { name: PLAIN, hidden: true })).toBeNull();
  });

  it("sends no created parameter while it is off", async () => {
    const sent = vi.spyOn(apiClient, "request");
    renderUsers();
    await loaded();
    const query = (sent.mock.calls.find(([path]) => path === "/v1/admin/users")?.[2] as { params: { query: object } })
      .params.query;
    expect(query).not.toHaveProperty("created");
  });
});

describe("Grant and Revoke AI access", () => {
  it("offers Grant on a plain account and Revoke on a granted one", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    expect(within(await pick(user, PLAIN)).getByRole("button", { name: "Grant AI access" })).toBeTruthy();
    const card = await pick(user, GRANTED);
    expect(within(card).getByRole("button", { name: "Revoke AI access" })).toBeTruthy();
    expect(within(card).queryByRole("button", { name: "Grant AI access" })).toBeNull();
  });

  it("grants with an optional note: the request carries it, the marker appears and the page says so", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const sent = vi.spyOn(apiClient, "request");
    await user.click(within(await pick(user, PLAIN)).getByRole("button", { name: "Grant AI access" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("heading", { name: `Grant AI access to ${PLAIN}?` })).toBeTruthy();
    const note = within(dialog).getByRole("textbox");
    expect(note.getAttribute("maxlength")).toBe("200");
    await user.type(note, "  vouched for by a partner  ");
    await user.click(within(dialog).getByRole("button", { name: "Grant" }));
    await waitFor(() => {
      expect(within(row(PLAIN)).getByText("AI granted")).toBeTruthy();
    });
    const call = sent.mock.calls.find(([path]) => path === "/v1/admin/users/{id}/ai-grant");
    expect(call?.[1]).toBe("put");
    expect(call?.[2]).toMatchObject({ body: { note: "vouched for by a partner" } });
    expect(screen.getByText(`${PLAIN} can now run the AI ranking.`).getAttribute("role")).toBe("status");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("grants with no note and sends no body", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const sent = vi.spyOn(apiClient, "request");
    await user.click(within(await pick(user, PLAIN)).getByRole("button", { name: "Grant AI access" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Grant" }));
    await waitFor(() => {
      expect(within(row(PLAIN)).getByText("AI granted")).toBeTruthy();
    });
    const call = sent.mock.calls.find(([path]) => path === "/v1/admin/users/{id}/ai-grant");
    expect(call?.[2]).not.toHaveProperty("body");
  });

  it("revokes: a DELETE, the marker goes and the card offers Grant again", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const sent = vi.spyOn(apiClient, "request");
    await user.click(within(await pick(user, GRANTED)).getByRole("button", { name: "Revoke AI access" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByRole("heading", { name: `Revoke AI access from ${GRANTED}?` })).toBeTruthy();
    await user.click(within(dialog).getByRole("button", { name: "Revoke" }));
    await waitFor(() => {
      expect(within(row(GRANTED)).queryByText("AI granted")).toBeNull();
    });
    expect(sent.mock.calls.find(([path]) => path === "/v1/admin/users/{id}/ai-grant")?.[1]).toBe("delete");
    expect(screen.getByText(`${GRANTED} no longer has AI access granted.`).getAttribute("role")).toBe("status");
    expect(
      within(screen.getByRole("region", { name: "User actions" })).getByRole("button", { name: "Grant AI access" }),
    ).toBeTruthy();
  });

  it("Cancel sends nothing and returns focus to the card button", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const sent = vi.spyOn(apiClient, "request");
    await user.click(within(await pick(user, PLAIN)).getByRole("button", { name: "Grant AI access" }));
    await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Cancel" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(sent.mock.calls.some(([path]) => path === "/v1/admin/users/{id}/ai-grant")).toBe(false);
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "Grant AI access" }));
  });
});

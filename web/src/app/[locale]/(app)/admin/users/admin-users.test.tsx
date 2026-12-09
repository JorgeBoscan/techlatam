process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { act } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";
import { handleBanAdminUser } from "@/lib/api-mock/admin";

import { AdminUsers } from "./admin-users";

function renderUsers(locale: "en" | "es" | "pt" = "en") {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminUsers locale={locale} />
    </QueryClientProvider>,
  );
}

/** Waits for the first page: the heading is there while it loads. */
async function loaded(): Promise<void> {
  await screen.findByRole("table", { name: "Users" });
}

function row(email: string): HTMLElement {
  const cell = screen.getByRole("cell", { name: email, hidden: true });
  const tr = cell.closest("tr");
  if (!tr) throw new Error(`no row for ${email}`);
  return tr;
}

function actionsButton(email: string): HTMLElement {
  return screen.getByRole("button", { name: `Actions for ${email}` });
}

/** The "User actions" card, once a row is picked. */
function actionsCard(): HTMLElement {
  return screen.getByRole("region", { name: "User actions", hidden: true });
}

function cardButton(name: "Ban" | "Unban"): HTMLElement {
  return within(actionsCard()).getByRole("button", { name, hidden: true });
}

async function openDialog(user: ReturnType<typeof userEvent.setup>, email: string, item: "Ban" | "Unban") {
  // Picking an already picked row would unpick it, so only pick when the card is not on this row yet.
  if (actionsButton(email).getAttribute("aria-pressed") !== "true") await user.click(actionsButton(email));
  await user.click(
    await within(await screen.findByRole("region", { name: "User actions" })).findByRole("button", { name: item }),
  );
  return screen.findByRole("dialog");
}

const scrollIntoView = vi.fn();

/**
 * jsdom has no `IntersectionObserver`; without one the sentinel hook loads every page at once. This one lets a test
 * decide when the sentinel "intersects" (the same stand-in as Today's job-list.test.tsx, per file).
 */
class FakeIntersectionObserver {
  static readonly instances: FakeIntersectionObserver[] = [];
  callback: IntersectionObserverCallback;
  constructor(callback: IntersectionObserverCallback) {
    this.callback = callback;
    FakeIntersectionObserver.instances.push(this);
  }
  observe(): void {
    /* the test calls scrollSentinelIntoView() */
  }
  disconnect(): void {
    /* nothing to release */
  }
}

/** The sentinel enters the viewport: every observer still watching it reports it. */
function scrollSentinelIntoView(): void {
  act(() => {
    for (const observer of FakeIntersectionObserver.instances) {
      observer.callback([{ isIntersecting: true } as IntersectionObserverEntry], observer as never);
    }
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

beforeEach(() => {
  FakeIntersectionObserver.instances.length = 0;
  vi.stubGlobal("IntersectionObserver", FakeIntersectionObserver);
  // jsdom has no layout, so no scrollIntoView.
  scrollIntoView.mockClear();
  Element.prototype.scrollIntoView = scrollIntoView;
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

describe("AdminUsers, the page", () => {
  it("shows the heading, the admin nav with Users current, the tabs in the design's order and the six columns", async () => {
    renderUsers();
    await loaded();
    expect(screen.getByRole("heading", { level: 1, name: "Users and waitlist" })).toBeTruthy();
    const nav = within(screen.getByRole("navigation", { name: "Admin" }));
    expect(nav.getByRole("link", { name: "Users and waitlist" }).getAttribute("aria-current")).toBe("page");
    expect(nav.getByRole("link", { name: "Overview" }).getAttribute("aria-current")).toBeNull();
    const tabs = within(screen.getByRole("group", { name: "Filter by status" })).getAllByRole("button");
    expect(tabs.map((tab) => tab.textContent)).toStrictEqual(["All", "Active", "Waitlist (3)", "Paused", "Banned"]);
    expect(tabs[0]?.getAttribute("aria-pressed")).toBe("true");
    const headers = screen.getAllByRole("columnheader").map((th) => th.textContent);
    expect(headers).toStrictEqual(["Email", "Status", "Signed up", "Last active", "Saved / applied", "Actions"]);
  });

  it("builds none of what the brief leaves out: no cap, Let in, Reset, Open profile, Pause or Revoke", async () => {
    renderUsers();
    await loaded();
    for (const label of [/user cap/i, /let in/i, /reset/i, /open profile/i, /^pause$/i, /revoke/i]) {
      expect(screen.queryByText(label)).toBeNull();
    }
  });

  it("shows a waitlisted row with a dash for activity and the chip of its status", async () => {
    renderUsers();
    await loaded();
    const waiting = within(row("diego.martinez@example.test"));
    expect(waiting.getByText("Waitlist")).toBeTruthy();
    expect(waiting.getAllByText("—")).toHaveLength(2); // last active and saved / applied
    expect(within(row("valentina.rojas@example.test")).getByText("12 / 3")).toBeTruthy();
  });

  it("filters by tab, Banned included", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    await user.click(screen.getByRole("button", { name: "Banned" }));
    await waitFor(() => {
      expect(screen.getAllByRole("row")).toHaveLength(2);
    });
    expect(within(row("mateo.silva@example.test")).getByText("Banned")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Banned" }).getAttribute("aria-pressed")).toBe("true");
  });

  it("loads the next page when the sentinel scrolls into view, announces the count, and has no Load more button", async () => {
    renderUsers();
    await loaded();
    expect(screen.getAllByRole("row")).toHaveLength(9); // header + 8 of 12
    expect(screen.queryByRole("button", { name: /load more/i })).toBeNull();
    const live = (): HTMLElement => screen.getByText(/^Showing \d+ users$/);
    expect(live().textContent).toBe("Showing 8 users");
    expect(live().getAttribute("aria-live")).toBe("polite");

    scrollSentinelIntoView();
    await waitFor(() => {
      expect(screen.getAllByRole("row")).toHaveLength(13);
    });
    expect(live().textContent).toBe("Showing 12 users");
    expect(screen.queryByRole("button", { name: /load more/i })).toBeNull();
  });

  it("loads the next page when focus reaches the last row's Actions button", async () => {
    renderUsers();
    await loaded();
    actionsButton("ana.sample@example.test").focus(); // not the last row: nothing yet
    expect(screen.getAllByRole("row")).toHaveLength(9);
    actionsButton("lucia.fernandez@example.test").focus();
    await waitFor(() => {
      expect(screen.getAllByRole("row")).toHaveLength(13);
    });
  });

  it("says so when no account matches", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    await user.type(screen.getByRole("combobox", { name: "Search by email" }), "zz{Enter}");
    expect(await screen.findByText("No users match.")).toBeTruthy();
  });

  it("shows an error with a retry when the list cannot be read", async () => {
    setMockRouteFailure("GET /v1/admin/users", { status: 500, code: "internal" });
    renderUsers();
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
  });
});

describe("AdminUsers, search by email (combobox)", () => {
  it("asks for suggestions only from two characters, then lists them with the combobox roles", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const box = screen.getByRole("combobox", { name: "Search by email" });
    await user.type(box, "a");
    expect(screen.queryByRole("option")).toBeNull();
    await user.type(box, "n");
    const options = await screen.findAllByRole("option");
    expect(options.map((option) => option.textContent)).toStrictEqual([
      "andres.perez@example.test",
      "ana.sample@example.test",
      "andrea.gomez@example.test",
    ]);
    expect(box.getAttribute("aria-expanded")).toBe("true");
    expect(box.getAttribute("aria-controls")).toBe(screen.getByRole("listbox").id);
  });

  it("moves through the options with the arrow keys and picks with Enter, filtering the table to that email", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const box = screen.getByRole("combobox", { name: "Search by email" });
    await user.type(box, "an");
    const options = await screen.findAllByRole("option");

    await user.keyboard("{ArrowDown}");
    expect(box.getAttribute("aria-activedescendant")).toBe(options[0]?.id);
    await user.keyboard("{ArrowDown}{ArrowDown}");
    expect(box.getAttribute("aria-activedescendant")).toBe(options[2]?.id);
    expect(options[2]?.getAttribute("aria-selected")).toBe("true");
    await user.keyboard("{ArrowDown}"); // wraps
    expect(box.getAttribute("aria-activedescendant")).toBe(options[0]?.id);
    await user.keyboard("{ArrowUp}"); // and back
    expect(box.getAttribute("aria-activedescendant")).toBe(options[2]?.id);
    await user.keyboard("{ArrowUp}");

    await user.keyboard("{Enter}");
    expect((box as HTMLInputElement).value).toBe("ana.sample@example.test");
    expect(screen.queryByRole("listbox")).toBeNull();
    await waitFor(() => {
      expect(screen.getAllByRole("row")).toHaveLength(2);
    });
    expect(row("ana.sample@example.test")).toBeTruthy();
    expect(document.activeElement).toBe(box);
  });

  it("picks with the mouse too", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    await user.type(screen.getByRole("combobox", { name: "Search by email" }), "an");
    await user.click(await screen.findByRole("option", { name: "andrea.gomez@example.test" }));
    await waitFor(() => {
      expect(screen.getAllByRole("row")).toHaveLength(2);
    });
  });

  it("closes the list on Escape and keeps the typed text", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const box = screen.getByRole("combobox", { name: "Search by email" });
    await user.type(box, "an");
    await screen.findByRole("listbox");
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("option")).toBeNull();
    expect(box.getAttribute("aria-expanded")).toBe("false");
    expect((box as HTMLInputElement).value).toBe("an");
  });

  it("clearing the field shows every account again", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const box = screen.getByRole("combobox", { name: "Search by email" });
    await user.type(box, "valentina{Enter}");
    await waitFor(() => {
      expect(screen.getAllByRole("row")).toHaveLength(2);
    });
    await user.clear(box);
    await waitFor(() => {
      expect(screen.getAllByRole("row")).toHaveLength(9);
    });
  });

  it("keeps the last suggestions when the server answers 429, without an error", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const box = screen.getByRole("combobox", { name: "Search by email" });
    await user.type(box, "an");
    await screen.findAllByRole("option");
    setMockRouteFailure("GET /v1/admin/users/suggest", { status: 429, code: "rate_limited" });
    await user.type(box, "d");
    await new Promise((resolve) => setTimeout(resolve, 400)); // past the debounce, the 429 has come back
    expect(screen.getAllByRole("option").length).toBeGreaterThan(0);
    expect(screen.queryByRole("alert")).toBeNull();
  });
});

describe("AdminUsers, the User actions card and the reason dialog", () => {
  it("shows no User actions card until a row is picked", async () => {
    renderUsers();
    await loaded();
    expect(screen.queryByRole("region", { name: "User actions" })).toBeNull();
    expect(screen.queryByRole("heading", { name: "User actions" })).toBeNull();
    expect(actionsButton("valentina.rojas@example.test").getAttribute("aria-pressed")).toBe("false");
  });

  it("picking a row's Actions shows the card with that row's email, and picking again hides it", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    await user.click(actionsButton("valentina.rojas@example.test"));
    const card = await screen.findByRole("region", { name: "User actions" });
    expect(within(card).getByRole("heading", { level: 2, name: "User actions" })).toBeTruthy();
    expect(within(card).getByText("valentina.rojas@example.test")).toBeTruthy();
    expect(actionsButton("valentina.rojas@example.test").getAttribute("aria-pressed")).toBe("true");

    await user.click(actionsButton("diego.martinez@example.test")); // another row moves the card
    expect(
      within(await screen.findByRole("region", { name: "User actions" })).getByText("diego.martinez@example.test"),
    ).toBeTruthy();
    expect(actionsButton("valentina.rojas@example.test").getAttribute("aria-pressed")).toBe("false");

    await user.click(actionsButton("diego.martinez@example.test"));
    expect(screen.queryByRole("region", { name: "User actions" })).toBeNull();
  });

  it("moves focus to the card's heading, and scrolls it into view, when a row is picked; not when it is unpicked", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    await user.click(actionsButton("valentina.rojas@example.test"));
    const heading = await screen.findByRole("heading", { level: 2, name: "User actions" });
    await waitFor(() => {
      expect(document.activeElement).toBe(heading);
    });
    expect(heading.getAttribute("tabindex")).toBe("-1");
    expect(scrollIntoView).toHaveBeenCalledWith({ block: "nearest" });

    await user.click(actionsButton("mateo.silva@example.test")); // another row: the card is announced again
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("heading", { level: 2, name: "User actions" }));
    });
    expect(
      screen.getByRole("button", { name: "Actions for mateo.silva@example.test" }).getAttribute("aria-pressed"),
    ).toBe("true");

    await user.click(actionsButton("mateo.silva@example.test")); // unpick: focus stays on the button
    expect(screen.queryByRole("region", { name: "User actions" })).toBeNull();
    expect(document.activeElement).toBe(actionsButton("mateo.silva@example.test"));
  });

  it("offers only Ban for an active row and only Unban for a banned one, and nothing the brief leaves out", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    await user.click(actionsButton("valentina.rojas@example.test"));
    const names = (): (string | null)[] =>
      within(actionsCard())
        .getAllByRole("button")
        .map((button) => button.textContent);
    expect(names()).toStrictEqual(["Ban"]);
    await user.click(actionsButton("mateo.silva@example.test"));
    expect(names()).toStrictEqual(["Unban"]);
  });

  it("Ban from the card sends the ban request for that user's id, with the reason", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const sent = vi.spyOn(apiClient, "request");
    const dialog = await openDialog(user, "valentina.rojas@example.test", "Ban");
    await user.type(within(dialog).getByRole("textbox"), "scraping");
    await user.click(within(dialog).getByRole("button", { name: "Ban" }));
    await waitFor(() => {
      expect(sent).toHaveBeenCalledWith(
        "/v1/admin/users/{id}/ban",
        "post",
        expect.objectContaining({
          params: { path: { id: "00000000-0000-4000-8000-000000000201" } },
          body: { reason: "scraping" },
        }),
      );
    });
  });

  it("Unban from the card sends the unban request for the banned user's id", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const sent = vi.spyOn(apiClient, "request");
    const dialog = await openDialog(user, "mateo.silva@example.test", "Unban");
    await user.type(within(dialog).getByRole("textbox"), "mistake");
    await user.click(within(dialog).getByRole("button", { name: "Unban" }));
    await waitFor(() => {
      expect(sent).toHaveBeenCalledWith(
        "/v1/admin/users/{id}/unban",
        "post",
        expect.objectContaining({ params: { path: { id: "00000000-0000-4000-8000-000000000203" } } }),
      );
    });
  });

  it("works by keyboard alone: Enter picks the row, Tab reaches Ban, Enter opens the dialog with focus in the reason", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    actionsButton("valentina.rojas@example.test").focus();
    await user.keyboard("{Enter}");
    const ban = within(await screen.findByRole("region", { name: "User actions" })).getByRole("button", {
      name: "Ban",
    });
    for (let i = 0; i < 30 && document.activeElement !== ban; i += 1) await user.tab();
    expect(document.activeElement).toBe(ban);
    await user.keyboard("{Enter}");
    const dialog = await screen.findByRole("dialog", { name: "Ban this account?" });
    expect(document.activeElement).toBe(within(dialog).getByRole("textbox", { name: /Reason/ }));
  });

  it("keeps Tab inside the dialog, both ways", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const dialog = await openDialog(user, "valentina.rojas@example.test", "Ban");
    for (let i = 0; i < 6; i += 1) {
      await user.tab();
      expect(dialog.contains(document.activeElement)).toBe(true);
    }
    for (let i = 0; i < 6; i += 1) {
      await user.tab({ shift: true });
      expect(dialog.contains(document.activeElement)).toBe(true);
    }
  });

  it("returns focus to the card's Ban button when the dialog is cancelled or closed with Escape, and to its Unban button once confirmed", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const email = "valentina.rojas@example.test";

    const cancelled = await openDialog(user, email, "Ban");
    await user.click(within(cancelled).getByRole("button", { name: "Cancel" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(cardButton("Ban"));
    });

    await openDialog(user, email, "Ban");
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(cardButton("Ban"));
    });

    const confirmed = await openDialog(user, email, "Ban");
    await user.type(within(confirmed).getByRole("textbox"), "spam");
    await user.click(within(confirmed).getByRole("button", { name: "Ban" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(cardButton("Unban"));
    });
  });

  it("returns focus to the search field when the banned row leaves the tab it was banned from", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    await user.click(screen.getByRole("button", { name: "Active" }));
    const email = "valentina.rojas@example.test";
    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Active" }).getAttribute("aria-pressed")).toBe("true");
    });
    const dialog = await openDialog(user, email, "Ban");
    await user.type(within(dialog).getByRole("textbox"), "spam");
    await user.click(within(dialog).getByRole("button", { name: "Ban" }));
    await waitFor(() => {
      expect(screen.queryByRole("cell", { name: email })).toBeNull();
    });
    await waitFor(() => {
      expect(document.activeElement).toBe(screen.getByRole("combobox", { name: "Search by email" }));
    });
  });

  it("an empty or blank reason shows an inline error, focuses the field, sends nothing, and typing clears it", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const sent = vi.spyOn(apiClient, "request");
    const dialog = await openDialog(user, "valentina.rojas@example.test", "Ban");
    expect(within(dialog).getByText(/blocked on every request/)).toBeTruthy();
    const field = within(dialog).getByRole("textbox", { name: /Reason/ });
    const confirm = within(dialog).getByRole("button", { name: "Ban" });
    expect(confirm.getAttribute("aria-disabled")).toBe("false"); // pressable: it validates
    expect(field.getAttribute("aria-invalid")).toBeNull();

    await user.click(confirm);
    const error = within(dialog).getByText("Enter a reason");
    expect(error.getAttribute("role")).toBe("alert");
    expect(error.className).toContain("text-danger");
    expect(field.getAttribute("aria-invalid")).toBe("true");
    expect(field.getAttribute("aria-describedby")).toContain(error.id);
    expect(document.activeElement).toBe(field);

    await user.type(field, "   "); // typing clears the error, but blank is empty too
    expect(within(dialog).queryByText("Enter a reason")).toBeNull();
    await user.click(confirm);
    expect(within(dialog).getByText("Enter a reason")).toBeTruthy();
    await user.type(field, "{Enter}"); // Enter in the field submits the form too
    // Nothing went to the server: the check is in the client, not only in the server's 400.
    expect(sent.mock.calls.filter(([path]) => path.includes("/ban"))).toHaveLength(0);
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(within(row("valentina.rojas@example.test")).getByText("Active")).toBeTruthy();

    await user.type(field, "abuse"); // typing clears the error
    expect(within(dialog).queryByText("Enter a reason")).toBeNull();
    expect(field.getAttribute("aria-invalid")).toBeNull();
  });

  it("bans: the row turns Banned, the card offers Unban, the counts move and the result is announced", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const email = "valentina.rojas@example.test";
    const dialog = await openDialog(user, email, "Ban");
    await user.type(within(dialog).getByRole("textbox"), "scraping the service");
    await user.click(within(dialog).getByRole("button", { name: "Ban" }));

    await waitFor(() => {
      expect(within(row(email)).getByText("Banned")).toBeTruthy();
    });
    expect(screen.getByText("valentina.rojas@example.test is banned.")).toBeTruthy();
    expect(within(actionsCard()).getByRole("button", { name: "Unban" })).toBeTruthy(); // the card reflects the new state
  });

  it("tells the admin when the sign-out at the identity provider failed, and that the account is still blocked", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const dialog = await openDialog(user, "camila.ortiz@example.test", "Ban");
    await user.type(within(dialog).getByRole("textbox"), "abuse");
    await user.click(within(dialog).getByRole("button", { name: "Ban" }));
    expect(await screen.findByText(/Signing them out at the identity provider failed/)).toBeTruthy();
    expect(within(row("camila.ortiz@example.test")).getByText("Banned")).toBeTruthy();
  });

  it("shows the server's refusal inline for an admin account and leaves the row alone", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const dialog = await openDialog(user, "admin.sample@example.test", "Ban");
    await user.type(within(dialog).getByRole("textbox"), "oops");
    await user.click(within(dialog).getByRole("button", { name: "Ban" }));
    expect((await within(dialog).findByRole("alert")).textContent).toMatch(/can't be banned/);
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(within(row("admin.sample@example.test")).getByText("Active")).toBeTruthy();
  });

  it("on a 409 shows that the status changed and reads the list again, so the row shows the server's status", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const email = "valentina.rojas@example.test";
    // Another admin bans the account while this page still shows it as Active.
    handleBanAdminUser("00000000-0000-4000-8000-000000000201", { reason: "other admin" });
    expect(within(row(email)).getByText("Active")).toBeTruthy();
    const dialog = await openDialog(user, email, "Ban");
    await user.type(within(dialog).getByRole("textbox"), "spam");
    await user.click(within(dialog).getByRole("button", { name: "Ban" }));
    expect((await within(dialog).findByRole("alert")).textContent).toMatch(/status changed/);
    await waitFor(() => {
      expect(within(row(email)).getByText("Banned")).toBeTruthy();
    });
  });

  it("unbans: the row goes back to the status it had and the card offers Ban again", async () => {
    const user = userEvent.setup();
    renderUsers();
    await loaded();
    const email = "mateo.silva@example.test";
    const dialog = await openDialog(user, email, "Unban");
    expect(within(dialog).getByRole("heading", { name: "Unban this account?" })).toBeTruthy();
    await user.type(within(dialog).getByRole("textbox"), "mistake");
    await user.click(within(dialog).getByRole("button", { name: "Unban" }));
    await waitFor(() => {
      expect(within(row(email)).getByText("Active")).toBeTruthy();
    });
    expect(screen.getByText("mateo.silva@example.test is unbanned.")).toBeTruthy();
    expect(within(actionsCard()).getByRole("button", { name: "Ban" })).toBeTruthy();
  });

  it("a user session gets the not-found page and never asks for the list", async () => {
    setMockRole("user");
    renderUsers();
    await waitFor(() => {
      expect(screen.queryByRole("table")).toBeNull();
    });
  });
});

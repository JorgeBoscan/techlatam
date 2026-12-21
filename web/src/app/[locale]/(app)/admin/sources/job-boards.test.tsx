process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { MOCK_ADMIN_SOURCES_KEY } from "@/lib/api-mock/admin";
import type { AdminSources } from "@/lib/queries/admin";

import { AdminCompanies } from "./admin-companies";

const RERUN = "/v1/admin/sources/{source}/rerun";
const LIST = "/v1/admin/sources";
/** The client before any spy, so a test can refuse one route and pass the rest through. */
const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;

function renderPage() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminCompanies locale="en" />
    </QueryClientProvider>,
  );
}

async function table(): Promise<HTMLElement> {
  return screen.findByRole("table", { name: "Job boards" });
}

/** The table row of a source, by the name in its first cell. */
async function rowOf(name: string): Promise<HTMLElement> {
  const row = within(await table())
    .getAllByRole("row")
    .find((r) => r.querySelector("td")?.textContent === name);
  if (!row) throw new Error(`no row for ${name}`);
  return row;
}

/** Refuses the re-run POST with `failure` and passes every other route through. */
function refuseRerun(failure: ApiError) {
  return vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) => {
    if (path === RERUN) return Promise.reject(failure);
    return real(path, ...rest);
  });
}

function conflict(reason: string, next: string | null = null): ApiError {
  return new ApiError(409, "http_409", "Conflict", { error: "conflict", reason, next_rerun_at: next });
}

async function openDialogFor(name: string): Promise<HTMLElement> {
  renderPage();
  const user = userEvent.setup();
  await user.click(within(await table()).getByRole("button", { name: `Re-run ${name}` }));
  return screen.getByRole("dialog");
}

beforeEach(() => {
  vi.restoreAllMocks();
  window.sessionStorage.clear();
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

describe("Job boards card, list", () => {
  it("shows one row per configured source, in key order, with the Overview's chips", async () => {
    renderPage();
    const rows = within(await table()).getAllByRole("row");
    expect(rows).toHaveLength(5); // header + four sources
    expect(rows.map((row) => within(row).queryAllByRole("cell")[0]?.textContent).slice(1)).toEqual([
      "Ashby",
      "Get on Board",
      "Greenhouse",
      "Lever",
    ]);
    expect(within(await rowOf("Get on Board")).getByText("Failed")).toBeTruthy();
    expect(within(await rowOf("Greenhouse")).getByText("OK")).toBeTruthy();
  });

  it("disables the cooling-down row's button and says how long is left", async () => {
    renderPage();
    const button = within(await table()).getByRole("button", { name: /Ashby: Available in 4 h/ });
    expect(button.getAttribute("aria-disabled")).toBe("true");
    expect(button.textContent).toBe("Available in 4 h");
  });

  it("shows Never and no chip or wait for a source that never ran", async () => {
    renderPage();
    const lever = await rowOf("Lever");
    expect(within(lever).getByText("Never")).toBeTruthy();
    expect(within(lever).getByRole("button", { name: "Re-run Lever" })).toBeTruthy();
    expect(within(lever).queryByText("OK")).toBeNull();
  });

  it("says the rule under the list", async () => {
    renderPage();
    await table();
    expect(screen.getByText("Manual re-runs: one per source every 6 h.")).toBeTruthy();
  });

  it("shows no button on a disabled source, a disabled Running button while one runs, and no wait when the cooldown is 0", async () => {
    const list = (await real(LIST, "get")) as AdminSources;
    const edited: AdminSources = {
      ...list,
      cooldown_hours: 0,
      sources: list.sources.map((s, i) => {
        if (i === 0) return { ...s, enabled: false };
        return i === 1 && s.run ? { ...s, run: { ...s.run, finished_at: null } } : s;
      }),
    };
    vi.spyOn(apiClient, "request").mockImplementation((path: string, ...args: unknown[]) =>
      path === LIST ? Promise.resolve(edited) : real(path, ...args),
    );
    renderPage();
    await table();
    const ashby = await rowOf("Ashby");
    expect(within(ashby).getByText("Disabled")).toBeTruthy();
    expect(within(ashby).queryByRole("button")).toBeNull();
    expect(
      within(await rowOf("Get on Board"))
        .getByRole("button", { name: /Running/ })
        .getAttribute("aria-disabled"),
    ).toBe("true");
    expect(screen.getByText("Manual re-runs have no wait.")).toBeTruthy();
  });

  it("marks Companies and sources as the current page, fourth in the admin menu (Usage is second)", async () => {
    renderPage();
    await table();
    const nav = screen.getByRole("navigation", { name: "Admin" });
    const links = within(nav).getAllByRole("link");
    expect(links[3]?.textContent).toBe("Companies and sources");
    expect(links[3]?.getAttribute("aria-current")).toBe("page");
  });
});

describe("Job boards card, Re-run", () => {
  it("asks first, names the source and the wait, and sends nothing on Cancel", async () => {
    const request = vi.spyOn(apiClient, "request");
    const dialog = await openDialogFor("Get on Board");
    expect(within(dialog).getByText("Re-run Get on Board?")).toBeTruthy();
    expect(
      within(dialog).getByText("Collection for Get on Board starts within the hour. You can re-run it again in 6 h."),
    ).toBeTruthy();
    await userEvent.setup().click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(request.mock.calls.filter(([path]) => path === RERUN)).toHaveLength(0);
  });

  it("confirming sends the source key, closes the dialog and shows the wait from the refreshed list", async () => {
    const request = vi.spyOn(apiClient, "request");
    const dialog = await openDialogFor("Get on Board");
    await userEvent.setup().click(within(dialog).getByRole("button", { name: "Re-run" }));
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    const sent = request.mock.calls.filter(([path]) => path === RERUN);
    expect(sent).toHaveLength(1);
    expect(sent[0]?.[2]).toMatchObject({ params: { path: { source: "getonbrd" } } });
    await waitFor(() => {
      expect(
        within(screen.getByRole("table", { name: "Job boards" })).getByRole("button", {
          name: /Get on Board: Available in 6 h/,
        }),
      ).toBeTruthy();
    });
  });

  it.each([
    ["cooldown", "Already re-run. Available in 3 h."],
    ["running", "Get on Board is collecting right now."],
    ["disabled", "Get on Board is turned off in the settings."],
  ])("a 409 for %s keeps the dialog open with its message", async (reason, message) => {
    refuseRerun(conflict(reason, new Date(Date.now() + 3 * 3_600_000).toISOString()));
    const dialog = await openDialogFor("Get on Board");
    await userEvent.setup().click(within(dialog).getByRole("button", { name: "Re-run" }));
    expect((await screen.findByRole("alert")).textContent).toBe(message);
    expect(screen.getByRole("dialog")).toBeTruthy();
  });

  it.each([
    ["a past", new Date(Date.now() - 3_600_000).toISOString()],
    ["a missing", null],
  ])("a 409 for cooldown with %s next_rerun_at says to try again later, not that it failed", async (_name, next) => {
    refuseRerun(conflict("cooldown", next));
    const dialog = await openDialogFor("Get on Board");
    await userEvent.setup().click(within(dialog).getByRole("button", { name: "Re-run" }));
    expect((await screen.findByRole("alert")).textContent).toBe("Already re-run; try again later.");
  });

  it("the confirm button shows the pending look (aria-disabled) while the request is in flight, and a second click sends nothing", async () => {
    const request = vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) => {
      if (path === RERUN) return new Promise<never>(() => undefined);
      return real(path, ...rest);
    });
    const dialog = await openDialogFor("Get on Board");
    const confirm = within(dialog).getByRole("button", { name: "Re-run" });
    const user = userEvent.setup();
    await user.click(confirm);
    await waitFor(() => {
      expect(confirm.getAttribute("aria-disabled")).toBe("true");
    });
    await user.click(confirm);
    expect(request.mock.calls.filter(([path]) => path === RERUN)).toHaveLength(1);
  });

  it("a 503 says the re-run could not start", async () => {
    refuseRerun(new ApiError(503, "unavailable", "Down"));
    const dialog = await openDialogFor("Get on Board");
    await userEvent.setup().click(within(dialog).getByRole("button", { name: "Re-run" }));
    expect((await screen.findByRole("alert")).textContent).toBe(
      "The re-run could not start. Try again in a few minutes.",
    );
  });
});

/** Opens the tab in one of the mock's states (`MOCK_ADMIN_SOURCES_KEY`). */
function scenario(name: string): void {
  window.sessionStorage.setItem(MOCK_ADMIN_SOURCES_KEY, name);
}

describe("Job boards card, re-run state (FR-001, FR-003)", () => {
  it("shows Starting from the server's own answer, with the wait and no Re-run button", async () => {
    scenario("starting");
    renderPage();
    const ashby = await rowOf("Ashby");
    expect(within(ashby).getByText("Starting")).toBeTruthy();
    expect(within(ashby).queryByText("OK")).toBeNull();
    expect(
      within(ashby)
        .getByRole("button", { name: /Available in 4 h/ })
        .getAttribute("aria-disabled"),
    ).toBe("true");
  });

  it("shows Running while the source's run is unfinished", async () => {
    scenario("running");
    renderPage();
    const ashby = await rowOf("Ashby");
    expect(within(ashby).getByText("Running", { selector: "span" })).toBeTruthy();
    expect(
      within(ashby)
        .getByRole("button", { name: /Running/ })
        .getAttribute("aria-disabled"),
    ).toBe("true");
  });

  it("shows Dropped with its line, and no live state", async () => {
    scenario("dropped");
    renderPage();
    const ashby = await rowOf("Ashby");
    expect(within(ashby).getByText("Dropped")).toBeTruthy();
    expect(within(ashby).getByText("The queued run was not picked up in time. Try again.")).toBeTruthy();
    expect(within(ashby).queryByText("Starting")).toBeNull();
  });

  it("a re-run the server accepts reads Starting at once, then Running, then the new last run (SC-001)", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime.bind(vi) });
      renderPage();
      await user.click(within(await table()).getByRole("button", { name: "Re-run Get on Board" }));
      await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Re-run" }));
      await waitFor(() => {
        expect(within(screen.getByRole("table", { name: "Job boards" })).getByText("Starting")).toBeTruthy();
      });
      await vi.advanceTimersByTimeAsync(200); // the list read that follows the 202
      await vi.advanceTimersByTimeAsync(3500); // the first poll, past the mock's Starting
      await waitFor(() => {
        expect(
          within(screen.getByRole("table", { name: "Job boards" })).getByText("Running", { selector: "span" }),
        ).toBeTruthy();
      });
      await vi.advanceTimersByTimeAsync(10_000); // the next polls, past the mock's Running
      await waitFor(() => {
        expect(
          within(screen.getByRole("table", { name: "Job boards" })).queryByText("Running", { selector: "span" }),
        ).toBeNull();
      });
      expect(within(await rowOf("Get on Board")).getByText("OK")).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("Job boards card, disabled sources (FR-007)", () => {
  it("shows Disabled and the note instead of the run status, and no Re-run button", async () => {
    scenario("disabled");
    renderPage();
    const lever = await rowOf("Lever");
    expect(within(lever).getByText("Disabled")).toBeTruthy();
    expect(within(lever).getByText("Paused while the tenants' terms are reviewed.")).toBeTruthy();
    expect(within(lever).queryByRole("button")).toBeNull();
    // Get on Board is disabled with no note and an old failed run: Disabled, never Failed.
    const getonbrd = await rowOf("Get on Board");
    expect(within(getonbrd).getByText("Disabled")).toBeTruthy();
    expect(within(getonbrd).queryByText("Failed")).toBeNull();
    expect(within(getonbrd).queryByRole("button")).toBeNull();
    expect(getonbrd.textContent).not.toContain("Paused");
  });
});

describe("Job boards card, failure dialog (FR-006)", () => {
  it("makes Partial and Failed chips buttons and leaves OK and Running as plain chips", async () => {
    scenario("failures");
    renderPage();
    const getonbrd = await rowOf("Get on Board");
    expect(within(getonbrd).getByRole("button", { name: "Failed: see the failures of Get on Board" })).toBeTruthy();
    const greenhouse = await rowOf("Greenhouse");
    expect(
      within(greenhouse)
        .getByRole("button", { name: /Partial/ })
        .getAttribute("aria-haspopup"),
    ).toBe("dialog");
  });

  it("opens the dialog from the chip, lists the failures and gives focus back to the chip on Escape", async () => {
    scenario("failures");
    renderPage();
    const chip = within(await rowOf("Greenhouse")).getByRole("button", { name: /Partial/ });
    const user = userEvent.setup();
    await user.click(chip);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Failures in the last run — Greenhouse")).toBeTruthy();
    expect(await within(dialog).findByText("initech-consulting")).toBeTruthy();
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(chip);
  });

  it("a Partial run with no failed target names the jobs it lost and the tasks it never started", async () => {
    scenario("failures");
    renderPage();
    const user = userEvent.setup();
    await user.click(within(await rowOf("Lever")).getByRole("button", { name: /Partial/ }));
    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByText("Jobs that could not be saved: 7")).toBeTruthy();
    expect(within(dialog).getByText("Tasks that never started: 3")).toBeTruthy();
    expect(within(dialog).queryByText("No failed board or company was listed for this run.")).toBeNull();
  });

  it("an OK chip is not a button", async () => {
    renderPage();
    const ashby = await rowOf("Ashby");
    expect(within(ashby).getByText("OK")).toBeTruthy();
    expect(within(ashby).queryByRole("button", { name: /OK/ })).toBeNull();
  });
});

describe("Job boards card, focus (FR-011)", () => {
  it("moves focus to the card heading when a poll replaces the row that held it", async () => {
    const client = new QueryClient();
    render(
      <QueryClientProvider client={client}>
        <AdminCompanies locale="en" />
      </QueryClientProvider>,
    );
    const rerun = within(await table()).getByRole("button", { name: "Re-run Lever" });
    rerun.focus();
    expect(document.activeElement).toBe(rerun);

    const data = client.getQueryData<AdminSources>(["admin", "sources"]);
    if (!data) throw new Error("the list was not loaded");
    // The same list under another key for that one source: React drops its row and builds a new one.
    act(() => {
      client.setQueryData(["admin", "sources"], {
        ...data,
        sources: data.sources.map((s) => (s.source === "lever" ? { ...s, source: "lever-eu" } : s)),
      });
    });

    await waitFor(() => {
      expect(rerun.isConnected).toBe(false);
    });
    const heading = screen.getByRole("heading", { name: "Job boards" });
    expect(document.activeElement).toBe(heading);
  });

  it("leaves focus alone when the focused row is still there after a poll", async () => {
    const client = new QueryClient();
    render(
      <QueryClientProvider client={client}>
        <AdminCompanies locale="en" />
      </QueryClientProvider>,
    );
    const rerun = within(await table()).getByRole("button", { name: "Re-run Lever" });
    rerun.focus();
    const data = client.getQueryData<AdminSources>(["admin", "sources"]);
    if (!data) throw new Error("the list was not loaded");
    act(() => {
      client.setQueryData(["admin", "sources"], { ...data, generated_at: new Date().toISOString() });
    });
    expect(document.activeElement).toBe(rerun);
  });
});

describe("Job boards card, switches", () => {
  const ENABLED = "/v1/admin/sources/{source}/enabled";

  it("every source has a real switch, on when the source is on, named for what it would do", async () => {
    renderPage();
    const switches = within(await table()).getAllByRole("switch");
    expect(switches.map((s) => s.getAttribute("aria-label"))).toEqual([
      "Turn Ashby off",
      "Turn Get on Board off",
      "Turn Greenhouse off",
      "Turn Lever off",
    ]);
    expect(switches.every((s) => s.getAttribute("aria-checked") === "true")).toBe(true);
  });

  it("switching one off sends PUT …/enabled, reads both lists again, hides its Re-run and shows it Disabled", async () => {
    const request = vi.spyOn(apiClient, "request");
    renderPage();
    const user = userEvent.setup();
    await user.click(within(await table()).getByRole("switch", { name: "Turn Lever off" }));
    const sent = request.mock.calls.find(([path]) => path === ENABLED);
    expect(sent?.[1]).toBe("put");
    expect(sent?.[2]).toEqual({ params: { path: { source: "lever" } }, body: { enabled: false } });
    await waitFor(() => {
      expect(
        within(screen.getByRole("table", { name: "Job boards" })).getByRole("switch", { name: "Turn Lever on" }),
      ).toBeTruthy();
    });
    const lever = await rowOf("Lever");
    expect(within(lever).getByText("Disabled")).toBeTruthy();
    expect(within(lever).queryByRole("button", { name: /Re-run/ })).toBeNull();
    expect(request.mock.calls.filter(([path]) => path === "/v1/admin/companies").length).toBeGreaterThan(1);
  });

  it("a switch can be turned back on", async () => {
    renderPage();
    const user = userEvent.setup();
    await user.click(within(await table()).getByRole("switch", { name: "Turn Lever off" }));
    await user.click(await within(await table()).findByRole("switch", { name: "Turn Lever on" }));
    expect(await within(await table()).findByRole("switch", { name: "Turn Lever off" })).toBeTruthy();
  });

  it("a 422 host_site is said under the switch, and the switch stays where it was", async () => {
    vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) =>
      path === ENABLED
        ? Promise.reject(new ApiError(422, "host_site", "x", { error: { code: "host_site", message: "x" } }))
        : real(path, ...rest),
    );
    renderPage();
    await userEvent.setup().click(within(await table()).getByRole("switch", { name: "Turn Lever off" }));
    const alert = await within(await rowOf("Lever")).findByRole("alert");
    expect(alert.textContent).toBe(
      "Lever is switched off in the data and its company ids are hosts, so it can only be switched on in the data repo.",
    );
    expect(within(await table()).getByRole("switch", { name: "Turn Lever off" })).toBeTruthy();
  });

  it("any other failure says the switch could not be changed", async () => {
    vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) =>
      path === ENABLED ? Promise.reject(new ApiError(503, "unavailable", "x")) : real(path, ...rest),
    );
    renderPage();
    await userEvent.setup().click(within(await table()).getByRole("switch", { name: "Turn Lever off" }));
    expect((await within(await rowOf("Lever")).findByRole("alert")).textContent).toBe(
      "The switch could not be changed. Try again in a few minutes.",
    );
  });

  it("the intro line, the heading and a source disabled in the data with its note", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_SOURCES_KEY, "disabled");
    renderPage();
    await table();
    expect(screen.getByRole("heading", { name: "Job boards" })).toBeTruthy();
    expect(screen.getByText("Switch each source on or off and see its last run.")).toBeTruthy();
    const lever = await rowOf("Lever");
    expect(within(lever).getByText("Paused while the tenants' terms are reviewed.")).toBeTruthy();
    expect(within(lever).getByRole("switch").getAttribute("aria-checked")).toBe("false");
  });
});

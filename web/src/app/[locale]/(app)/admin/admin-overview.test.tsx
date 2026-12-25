process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Component, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";
import { MOCK_ADMIN_VARIANT_KEY } from "@/lib/api-mock/admin";

import loadedMetrics from "../../../../../fixtures/admin-metrics.json";
import { AdminOverview } from "./admin-overview";

function renderOverview() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminOverview locale="en" />
    </QueryClientProvider>,
  );
}

/** Waits for the figures (the heading is there while they load). */
async function loaded(): Promise<void> {
  await screen.findByText(/jobs open/);
}

function tile(label: string): HTMLElement {
  const eyebrow = screen.getByText(label);
  const card = eyebrow.closest("[data-tile]");
  if (!(card instanceof HTMLElement)) throw new Error(`no tile for ${label}`);
  return card;
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
  window.sessionStorage.clear();
});

afterEach(() => {
  window.sessionStorage.clear();
  vi.restoreAllMocks();
});

/** The item at `i`, failing the test when it is missing (the lint rules allow neither `!` nor a cast). */
function nth<T>(items: readonly T[], i: number): T {
  const item = items.at(i);
  if (item === undefined) throw new Error(`no item at ${String(i)}`);
  return item;
}

describe("AdminOverview, loaded", () => {
  it("shows the heading, the status line, the header line and every tile with its figures", async () => {
    renderOverview();
    await loaded();
    expect(screen.getByRole("heading", { level: 1, name: "Overview" })).toBeTruthy();
    expect(screen.getByText("Service status: running · kill switch at US$10")).toBeTruthy();
    expect(screen.getByText(/18,420 jobs open · 312 closed today/)).toBeTruthy();

    expect(tile("Active users").textContent).toContain("187");
    expect(tile("Active users").textContent).toContain("cap 500 · waitlist 42");
    // The headline is `weekly_active.total` (distinct people, 120), never web + mcp (96 + 61 = 157).
    expect(within(tile("Weekly active")).getByTestId("tile-value").textContent).toBe("120");
    expect(tile("Weekly active").textContent).not.toContain("157");
    expect(tile("Weekly active").textContent).toContain("web 96 · MCP 61");
    expect(tile("AI budget").textContent).toContain("US$1.37");
    expect(tile("AI budget").textContent).toContain("of US$3 this month");
    expect(tile("AWS spend this month").textContent).toContain("US$2.84");
    expect(tile("AWS spend this month").textContent).toContain("of US$10 ceiling · alert at US$5");
    expect(tile("Service rating").textContent).toContain("4.6 / 5");
    expect(tile("Service rating").textContent).toContain("from 23 reviews");
    expect(tile("Open job reports").textContent).toContain("7");
    expect(tile("Open job reports").textContent).toContain("oldest 12 days");
    expect(tile("Parse unknowns").textContent).toContain("8.4%");
    expect(tile("Unresolved locations").textContent).toContain("31");
    expect(tile("Unresolved locations").textContent).toContain("waiting in the review queue");
  });

  it("lists the last ingestion run per source with its status", async () => {
    renderOverview();
    const table = await screen.findByRole("table");
    const rows = within(table).getAllByRole("row");
    expect(rows).toHaveLength(7); // header + six sources
    expect(within(table).getByRole("columnheader", { name: "Jobs" })).toBeTruthy();
    const [, greenhouse, lever, ashby, getonbrd, jobicy, remoteok] = rows.map((row) => within(row));
    expect(greenhouse?.getByText("Greenhouse")).toBeTruthy();
    expect(greenhouse?.getByText("OK")).toBeTruthy();
    expect(getonbrd?.getByText("Partial")).toBeTruthy();
    // The Jobs column is each source's `jobs`, in the row of that source.
    expect(greenhouse?.getAllByRole("cell").at(-1)?.textContent).toBe("9,120");
    expect(getonbrd?.getAllByRole("cell").at(-1)?.textContent).toBe("2,100");
    expect(getonbrd?.getByText("Get on Board")).toBeTruthy(); // the id `getonbrd`, shown by its public name
    // v0-40: a source finished earlier today shows only its own finish and a skipped one says so; an unfinished one is
    // "Running", never OK; a source the run never reached says so, never "OK".
    expect(greenhouse?.queryByText("Skipped, done earlier today")).toBeNull();
    expect(lever?.getByText("Skipped, done earlier today")).toBeTruthy();
    expect(ashby?.getByText("Running")).toBeTruthy();
    expect(ashby?.queryByText("OK")).toBeNull();
    expect(jobicy?.getByText("Not reached")).toBeTruthy();
    // An unfinished source past the run's time limit reads "Interrupted" (the API says so), never "Running" or "OK".
    expect(remoteok?.getByText("Interrupted")).toBeTruthy();
    expect(remoteok?.queryByText("Running")).toBeNull();
    expect(remoteok?.queryByText("OK")).toBeNull();
    expect(jobicy?.queryByText("OK")).toBeNull();
    // v1-28: "Last run" may wrap between a date and its time at 390 px (the render's cell has no `nowrap`), so Status
    // fits the card; admin-tables-390.spec.ts measures it. The time itself is not split (no breaking space in it).
    expect(greenhouse?.getAllByRole("cell")[1]?.className).not.toContain("whitespace-nowrap");
  });

  it("makes Partial a button that opens the failures of that source, and leaves OK and Running as plain chips (FR-006)", async () => {
    renderOverview();
    const table = await screen.findByRole("table");
    const rows = within(table).getAllByRole("row");
    const getonbrd = within(nth(rows, 4));
    const chip = getonbrd.getByRole("button", { name: "Partial: see the failures of Get on Board" });
    expect(chip.getAttribute("aria-haspopup")).toBe("dialog");
    expect(within(nth(rows, 1)).queryByRole("button")).toBeNull(); // OK
    expect(within(nth(rows, 3)).queryByRole("button")).toBeNull(); // Running
    const user = userEvent.setup();
    await user.click(chip);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Failures in the last run — Get on Board")).toBeTruthy();
    expect(await within(dialog).findByText("And 10 more.")).toBeTruthy();
    await user.keyboard("{Escape}");
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(document.activeElement).toBe(chip);
  });

  it("shows Disabled and the data's note for a source switched off, never its old Failed status (FR-007)", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_VARIANT_KEY, "disabled");
    renderOverview();
    const table = await screen.findByRole("table");
    const [, , lever, ashby] = within(table)
      .getAllByRole("row")
      .map((row) => within(row));
    expect(lever?.getByText("Disabled")).toBeTruthy();
    expect(lever?.getByText("Paused while the tenants' terms are reviewed.")).toBeTruthy();
    expect(lever?.queryByText("Failed")).toBeNull();
    expect(lever?.queryByRole("button")).toBeNull();
    expect(ashby?.getByText("Disabled")).toBeTruthy(); // no note: the chip alone
    expect(ashby?.queryByText("Failed")).toBeNull();
    expect(ashby?.queryByRole("button")).toBeNull();
  });

  it("draws the two charts with their series, and tailorings at 0", async () => {
    renderOverview();
    const cost = await screen.findByRole("img", { name: /AI cost per day/ });
    expect(cost.getAttribute("aria-label")).toMatch(/Total US\$/);
    const usage = screen.getByRole("img", { name: /Calls and runs per day/ });
    expect(usage.getAttribute("aria-label")).toContain("tailorings 0");
    expect(screen.getByRole("heading", { level: 2, name: "Cost by day" })).toBeTruthy();
    expect(screen.getByRole("heading", { level: 2, name: "Usage" })).toBeTruthy();
  });

  it("links only to pages that exist (Overview, Usage second, Users and waitlist, Companies and sources, Job reports, Service reviews), with Overview as the current one", async () => {
    renderOverview();
    await loaded();
    const nav = screen.getByRole("navigation", { name: "Admin" });
    const links = within(nav).getAllByRole("link");
    expect(links.map((link) => link.getAttribute("href"))).toStrictEqual([
      "/en/admin",
      "/en/admin/usage",
      "/en/admin/users",
      "/en/admin/sources",
      "/en/admin/reports",
      "/en/admin/reviews",
    ]);
    expect(links.map((link) => link.getAttribute("aria-current"))).toStrictEqual([
      "page",
      null,
      null,
      null,
      null,
      null,
    ]);
    expect(within(nav).getAllByRole("link")[1]?.textContent).toBe("Usage");
    for (const link of screen.getAllByRole("link")) {
      expect(link.getAttribute("href")).not.toMatch(/\/admin\/(companies|review|audit)\b/);
    }
    expect(screen.queryByRole("link", { name: /audit/i })).toBeNull();
    expect(within(nav).getByRole("link", { name: "Companies and sources" }).getAttribute("href")).toBe(
      "/en/admin/sources",
    );
  });
});

describe("AdminOverview, other states", () => {
  it("shows a loading note first", async () => {
    renderOverview();
    expect((await screen.findByRole("status")).textContent).toContain("Loading the overview");
  });

  it("empty: zeros and 'none yet' instead of failing", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_VARIANT_KEY, "empty");
    renderOverview();
    await loaded();
    expect(tile("Active users").textContent).toContain("0");
    expect(tile("Active users").textContent).toContain("no cap · waitlist 0");
    expect(tile("Service rating").textContent).toContain("None yet");
    expect(tile("Service rating").textContent).toContain("from 0 reviews");
    expect(tile("Open job reports").textContent).toContain("none yet");
    expect(screen.getByText("No ingestion runs yet")).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
  });

  it("AWS spend not available: no figure for the spend, only the ceiling and the alert level", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_VARIANT_KEY, "no-aws");
    renderOverview();
    await loaded();
    const aws = tile("AWS spend this month");
    expect(aws.textContent).toContain("Not available");
    // the value line itself holds no amount (null must never read as US$0)
    expect(within(aws).getByTestId("tile-value").textContent).toBe("—");
    expect(aws.textContent).not.toContain("US$0");
    // the Cost by day caption says so too, and no US$0 appears anywhere on the page
    const caption = screen.getByRole("heading", { level: 2, name: "Cost by day" }).parentElement?.querySelector("p");
    expect(caption?.textContent).toContain("not available");
    expect(document.body.textContent).not.toContain("US$0");
  });

  it("paused: the status line says so", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_VARIANT_KEY, "paused");
    renderOverview();
    expect(await screen.findByText("Service status: paused · kill switch at US$10")).toBeTruthy();
  });

  describe("the pause cause and Resume service (F21)", () => {
    beforeEach(() => {
      vi.stubEnv("NEXT_PUBLIC_E2E_MOCK_BUILD", "1");
    });
    afterEach(() => {
      vi.unstubAllEnvs();
      window.localStorage.clear();
    });

    it("a ceiling trip says where it tripped and offers Resume service, which ends it", async () => {
      window.localStorage.setItem("tl.e2eCeilingTrip", "1");
      const user = userEvent.setup();
      const spy = vi.spyOn(apiClient, "request");
      renderOverview();
      const cause = await screen.findByTestId("pause-cause");
      expect(cause.textContent).toContain("Paused at the cost ceiling: US$10.40 of US$10, Dec 6, 2026, 09:30 UTC");
      await user.click(within(cause).getByRole("button", { name: "Resume service" }));
      await waitFor(() => {
        expect(screen.queryByTestId("pause-cause")).toBeNull();
      });
      expect(screen.getByText("Service status: running · kill switch at US$10")).toBeTruthy();
      expect(spy.mock.calls.filter(([path]) => path === "/v1/admin/service/resume")).toHaveLength(1);
    });

    it("both causes: the ceiling line with Resume service, and a line saying it is also paused by configuration", async () => {
      window.localStorage.setItem("tl.e2eCeilingTrip", "both");
      const user = userEvent.setup();
      renderOverview();
      const cause = await screen.findByTestId("pause-cause");
      expect(cause.textContent).toContain("Paused at the cost ceiling: US$10.40 of US$10, Dec 6, 2026, 09:30 UTC");
      expect(cause.textContent).toContain(
        "Also paused by configuration: resuming the trip alone will not restart the service.",
      );
      await user.click(within(cause).getByRole("button", { name: "Resume service" }));
      // The trip ends, the manual pause stays: the service is still paused, by configuration, with no button.
      await waitFor(() => {
        expect(screen.getByTestId("pause-cause").textContent).toBe(
          "Paused by configuration. Refresh configuration clears it once the data repository says paused: false.",
        );
      });
      expect(screen.queryByRole("button", { name: "Resume service" })).toBeNull();
      expect(screen.getByText("Service status: paused · kill switch at US$10")).toBeTruthy();
    });

    it("a manual pause says so and has no button", async () => {
      window.sessionStorage.setItem(MOCK_ADMIN_VARIANT_KEY, "paused");
      renderOverview();
      expect((await screen.findByTestId("pause-cause")).textContent).toBe(
        "Paused by configuration. Refresh configuration clears it once the data repository says paused: false.",
      );
      expect(screen.queryByRole("button", { name: "Resume service" })).toBeNull();
    });

    it("the Refresh configuration button sits in the header row, after the status chip", async () => {
      renderOverview();
      await loaded();
      const chip = screen.getByText("Service status: running · kill switch at US$10");
      const button = screen.getByRole("button", { name: "Refresh configuration" });
      expect(chip.parentElement).toBe(button.parentElement);
      expect(chip.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
      expect(chip.parentElement?.parentElement?.className).toContain("justify-between");
      expect(chip.parentElement?.parentElement?.contains(screen.getByRole("heading", { level: 1 }))).toBe(true);
    });

    it("a manual pause: refreshing activates the settings, the notice goes and the status line reads running", async () => {
      window.sessionStorage.setItem(MOCK_ADMIN_VARIANT_KEY, "paused");
      const user = userEvent.setup();
      renderOverview();
      expect((await screen.findByTestId("pause-cause")).textContent).toContain("Refresh configuration clears it");
      await user.click(screen.getByRole("button", { name: "Refresh configuration" }));
      await user.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Refresh" }));
      await waitFor(() => {
        expect(screen.queryByTestId("pause-cause")).toBeNull();
      });
      expect(screen.getByText("Service status: running · kill switch at US$10")).toBeTruthy();
      expect(screen.getByText(/Settings activated: 3f9c2b1, 14 files/)).toBeTruthy();
    });

    it("a running service shows neither", async () => {
      renderOverview();
      await loaded();
      expect(screen.queryByTestId("pause-cause")).toBeNull();
      expect(screen.queryByRole("button", { name: "Resume service" })).toBeNull();
    });

    it("a refused resume (403) says so inline and keeps the button", async () => {
      window.localStorage.setItem("tl.e2eCeilingTrip", "1");
      setMockRouteFailure("POST /v1/admin/service/resume", { status: 403, code: "forbidden", message: "no" });
      renderOverview();
      await userEvent.setup().click(await screen.findByRole("button", { name: "Resume service" }));
      expect((await screen.findByRole("alert")).textContent).toBe("We couldn’t resume the service. Try again.");
      expect(screen.getByRole("button", { name: "Resume service" })).toBeTruthy();
    });
  });

  it("error: says so and a retry loads the page", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_VARIANT_KEY, "error");
    renderOverview();
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByText("We couldn't load the overview")).toBeTruthy();
    window.sessionStorage.clear();
    await userEvent.setup().click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("heading", { level: 1, name: "Overview" })).toBeTruthy();
  });
});

/** Next's `notFound()` throws; a boundary lets the test see what was thrown. */
class Caught extends Component<{ children: ReactNode }, { error: Error | undefined }> {
  override state = { error: undefined as Error | undefined };
  static getDerivedStateFromError(error: Error): { error: Error } {
    return { error };
  }
  override render(): ReactNode {
    return this.state.error ? <p>caught: {this.state.error.message}</p> : this.props.children;
  }
}

function renderBoundary() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <Caught>
        <AdminOverview locale="en" />
      </Caught>
    </QueryClientProvider>,
  );
}

const NOT_FOUND = /caught: .*(NEXT_HTTP_ERROR_FALLBACK;404|NEXT_NOT_FOUND)/;

describe("AdminOverview, who may see it", () => {
  beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
  });

  it("an admin session sees the page, not the not-found page (positive control)", async () => {
    const request = vi.spyOn(apiClient, "request");
    renderBoundary();
    await loaded();
    expect(screen.queryByText(NOT_FOUND)).toBeNull();
    // the spy sees the metrics request, so its absence for a user session means something
    expect(request.mock.calls.some(([call]) => JSON.stringify(call).includes("/v1/admin/metrics"))).toBe(true);
  });

  it("a user session gets the not-found page and never asks the API for the figures", async () => {
    setMockRole("user");
    const request = vi.spyOn(apiClient, "request");
    renderBoundary();
    expect(await screen.findByText(NOT_FOUND)).toBeTruthy();
    expect(screen.queryByText(/jobs open/)).toBeNull();
    expect(request.mock.calls.filter(([call]) => JSON.stringify(call).includes("/v1/admin/metrics"))).toEqual([]);
  });

  it("the API refusing with 403 gets the not-found page too", async () => {
    setMockRouteFailure("GET /v1/admin/metrics", { status: 403, code: "forbidden" });
    renderBoundary();
    expect(await screen.findByText(NOT_FOUND)).toBeTruthy();
  });
});

/** The overview with today's sign-ups and the burst threshold set to the given figures. */
async function overviewWith(signupsToday: number | { lt: number }, threshold: number, burst?: boolean) {
  const real = apiClient.request.bind(apiClient) as unknown as (...a: unknown[]) => Promise<unknown>;
  // The server decides the flag from the exact count; a hidden count has no number to compare, so a test sets it.
  const exact = typeof signupsToday === "number" ? signupsToday : 0;
  vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) =>
    path === "/v1/admin/metrics"
      ? Promise.resolve({
          ...loadedMetrics,
          signups_today: signupsToday,
          signup_burst_threshold: threshold,
          signup_burst: burst ?? (threshold > 0 && exact > threshold),
        })
      : real(path, ...rest),
  );
  renderOverview();
  await loaded();
}

describe("AdminOverview, sign-up burst warning", () => {
  it.each([
    [24, 25, false],
    [25, 25, false],
    [26, 25, true],
  ])("with %i sign-ups today and a threshold of %i the warning shows: %s", async (today, threshold, shows) => {
    await overviewWith(today, threshold);
    expect(screen.queryByTestId("signup-burst") !== null).toBe(shows);
  });

  it("names the count and the threshold and links to the accounts created today", async () => {
    await overviewWith(31, 25);
    const notice = within(screen.getByTestId("signup-burst"));
    expect(notice.getByText(/31 accounts were created today/).textContent).toContain("alert level of 25");
    expect(notice.getByRole("link", { name: "See today's new accounts" }).getAttribute("href")).toBe(
      "/en/admin/users?created=today",
    );
  });

  it("shows a hidden count as <k, and warns when the server says the exact count is above the threshold", async () => {
    await overviewWith({ lt: 5 }, 2, true);
    expect(within(screen.getByTestId("signup-burst")).getByText(/<5 accounts were created today/)).toBeTruthy();
  });

  it("is off when the threshold is 0, however many sign-ups there are", async () => {
    await overviewWith(500, 0);
    expect(screen.queryByTestId("signup-burst")).toBeNull();
  });
});

describe("AdminOverview, weekly active people under k", () => {
  it("draws the chip for a hidden total and for both channel counts under it, never a number", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_VARIANT_KEY, "hidden-weekly");
    renderOverview();
    await loaded();
    const card = tile("Weekly active");
    const chips = within(card).getAllByTitle("Hidden to protect privacy: fewer than 5 people");
    expect(chips).toHaveLength(3); // an any-channel count under k hides the channel counts under it
    for (const chip of chips) expect(chip.textContent).toBe("fewer than 5");
    expect(card.textContent).not.toContain("MCP 61");
    expect(card.textContent).not.toMatch(/<5/);
    // The headline (the number's place) is the chip, not a number.
    expect(within(within(card).getByTestId("tile-value")).getByText("fewer than 5")).toBeTruthy();
    // "· MCP N" is one unbreakable run, so the dot never ends a line.
    expect(within(card).getByText(/MCP/).closest("span")?.className).toContain("whitespace-nowrap");
    // Q10: the legend line repeats under the tile row that shows a chip, and is absent when nothing is hidden.
    expect(
      screen.getByText("Any figure about fewer than 5 people is hidden, so no one can be singled out."),
    ).toBeTruthy();
  });

  it("keeps the numbers when nothing is hidden", async () => {
    renderOverview();
    await loaded();
    const card = tile("Weekly active");
    expect(within(card).queryByTitle(/Hidden to protect privacy/)).toBeNull();
    expect(within(card).getByTestId("tile-value").textContent).toBe("120");
    expect(card.textContent).toContain("web 96 · MCP 61");
    expect(screen.queryByText(/Any figure about fewer than/)).toBeNull();
  });
});

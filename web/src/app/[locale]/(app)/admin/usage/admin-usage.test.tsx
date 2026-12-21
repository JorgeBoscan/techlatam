process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Component, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { MOCK_ADMIN_USAGE_KEY } from "@/lib/api-mock/admin-usage";

import { AdminUsage } from "./admin-usage";

function renderUsage() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminUsage locale="en" />
    </QueryClientProvider>,
  );
}

/** Waits for the Operations figures (the sources card is the first thing drawn). */
const loaded = async (): Promise<void> => {
  await screen.findByText("Sources in the last collection run");
};

function cardOf(el: HTMLElement): HTMLElement {
  const card = el.closest("[class*='rounded-[18px]']");
  if (!(card instanceof HTMLElement)) throw new Error("no card around the element");
  return card;
}

function nth<T>(items: readonly T[], i: number): T {
  const item = items.at(i);
  if (item === undefined) throw new Error(`no item at ${String(i)}`);
  return item;
}

const setVariant = (name: string): void => {
  window.sessionStorage.setItem(MOCK_ADMIN_USAGE_KEY, name);
};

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

describe("Usage, the shell", () => {
  it("opens on Operations at 7 days, with Usage second in the admin menu and current", async () => {
    renderUsage();
    await loaded();
    const nav = screen.getByRole("navigation", { name: "Admin" });
    const links = within(nav).getAllByRole("link");
    expect(links[1]?.textContent).toBe("Usage");
    expect(links[1]?.getAttribute("aria-current")).toBe("page");
    expect(screen.getByRole("heading", { level: 1, name: "Usage" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Operations" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByRole("button", { name: "7 days" }).getAttribute("aria-pressed")).toBe("true");
    expect(screen.getByRole("button", { name: "30 days" }).getAttribute("aria-pressed")).toBe("false");
    const panel = screen.getByRole("tabpanel");
    expect(panel.getAttribute("aria-labelledby")).toBe("tu-tab-ops");
    expect(screen.getByRole("tab", { name: "Operations" }).getAttribute("aria-controls")).toBe(panel.id);
    expect(
      screen.getByText(/Generated at \d\d:\d\d UTC · last 7 days · changes compare with the previous 7 days$/),
    ).toBeTruthy();
  });

  it("asks only for the shown tab, and again for a new range", async () => {
    setMockLatencyMs(40);
    const request = vi.spyOn(apiClient, "request");
    const user = userEvent.setup();
    renderUsage();
    await loaded();
    const asked = (): string[] =>
      request.mock.calls
        .map(([path, , init]) => `${path as string} ${JSON.stringify(init)}`)
        .filter((c) => c.includes("usage"));
    expect(asked()).toHaveLength(1);
    expect(asked()[0]).toContain('"days":7');
    await user.click(screen.getByRole("button", { name: "90 days" }));
    expect(screen.getByRole("button", { name: "90 days" }).getAttribute("aria-pressed")).toBe("true");
    // a new range shows the loading state again, like a first visit
    expect(screen.getByRole("status").textContent).toBe("Loading figures…");
    await screen.findByText(/last 90 days/);
    expect(asked().some((c) => c.includes('"days":90'))).toBe(true);
    expect(screen.getByRole("tabpanel").getAttribute("aria-busy")).toBeNull();
  });

  it("keeps the range when the tab changes, and lists the Traffic and Product figures", async () => {
    const user = userEvent.setup();
    renderUsage();
    await loaded();
    await user.click(screen.getByRole("button", { name: "30 days" }));
    await screen.findByText(/last 30 days/);
    await user.click(screen.getByRole("tab", { name: "Traffic" }));
    expect(screen.getByRole("tab", { name: "Traffic" }).getAttribute("aria-selected")).toBe("true");
    expect(await screen.findByText(/last 30 days.*admins included in visits/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "30 days" }).getAttribute("aria-pressed")).toBe("true");
    await user.click(screen.getByRole("tab", { name: "Product" }));
    expect(await screen.findByText("Sign-up funnel")).toBeTruthy();
    expect(screen.getByRole("tabpanel").getAttribute("aria-labelledby")).toBe("tu-tab-product");
  });

  it("moves between tabs with the arrow keys", async () => {
    const user = userEvent.setup();
    renderUsage();
    await loaded();
    screen.getByRole("tab", { name: "Operations" }).focus();
    await user.keyboard("{ArrowRight}");
    expect(screen.getByRole("tab", { name: "Traffic" }).getAttribute("aria-selected")).toBe("true");
    expect(document.activeElement).toBe(screen.getByRole("tab", { name: "Traffic" }));
  });
});

describe("Usage, states", () => {
  it("shows the error with its code and asks again on Try again", async () => {
    setVariant("error");
    renderUsage();
    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain("Couldn’t load the figures");
    expect(alert.textContent).toContain("The request failed (internal).");
    window.sessionStorage.clear();
    await userEvent.setup().click(screen.getByRole("button", { name: "Try again" }));
    await loaded();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("is busy while loading, with the status line", async () => {
    setVariant("loading");
    const { container } = renderUsage();
    expect((await screen.findByRole("status")).textContent).toBe("Loading figures…");
    expect(container.querySelector("[aria-busy='true']")).not.toBeNull();
  });

  it("says there is no previous period on a new service, and every change is a dash", async () => {
    setVariant("empty");
    renderUsage();
    await loaded();
    expect(screen.getByRole("note").textContent).toMatch(/^No data yet\. The service is new/);
    expect(screen.getAllByText("No data yet. Figures start after the first daily summary.").length).toBeGreaterThan(2);
    for (const chip of screen.getAllByTitle("Change vs the previous period")) expect(chip.textContent).toBe("—");
  });

  it("a user session gets the not-found page", async () => {
    setMockRole("user");
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    const request = vi.spyOn(apiClient, "request");
    render(
      <QueryClientProvider client={new QueryClient()}>
        <Caught>
          <AdminUsage locale="en" />
        </Caught>
      </QueryClientProvider>,
    );
    expect(await screen.findByText(/caught: .*(NEXT_HTTP_ERROR_FALLBACK;404|NEXT_NOT_FOUND)/)).toBeTruthy();
    expect(request.mock.calls.filter(([path]) => path.includes("usage"))).toEqual([]);
  });
});

class Caught extends Component<{ children: ReactNode }, { error: Error | undefined }> {
  override state = { error: undefined as Error | undefined };
  static getDerivedStateFromError(error: Error): { error: Error } {
    return { error };
  }
  override render(): ReactNode {
    return this.state.error ? <p>caught: {this.state.error.message}</p> : this.props.children;
  }
}

describe("Usage, Operations", () => {
  it("shows no banner when nothing is over a limit, and a check with the job count on every source", async () => {
    renderUsage();
    await loaded();
    expect(screen.queryByTestId("usage-banner")).toBeNull();
    expect(screen.getByText(/8 of 8 ran fine$/)).toBeTruthy();
    const sources = within(screen.getByTestId("usage-sources"));
    expect(sources.getByText("Greenhouse").parentElement?.textContent).toMatch(/Greenhouse.*· 140 jobs/);
    expect(sources.queryByText(/failed/)).toBeNull();
    expect(screen.getByRole("meter", { name: "AWS" }).getAttribute("aria-valuenow")).toBe("42");
    expect(screen.getByText("Burst threshold: 20 a day")).toBeTruthy();
    expect(screen.getByText("Counted when the daily summary runs at 06:00 UTC")).toBeTruthy();
    expect(screen.getByText("Not yet counted")).toBeTruthy();
    expect(screen.getByText(/^Since midnight UTC \(\d\d:\d\d\)$/)).toBeTruthy();
  });

  it("lists every warning in the banner and marks each figure", async () => {
    setVariant("alerts");
    renderUsage();
    await loaded();
    const banner = within(screen.getByTestId("usage-banner"));
    expect(banner.getByText("4 things need attention")).toBeTruthy();
    const line = banner.getByText(/failed in the last run/).textContent;
    expect(line).toBe(
      "Remote OK failed in the last run · AWS spend is at 84 % of its limit · Server error rate is 3.4 % · Sign-ups today are above the burst threshold",
    );
    expect(within(screen.getByTestId("usage-sources")).getByText("Remote OK").parentElement?.textContent).toContain(
      "· failed",
    );
    expect(screen.getByRole("meter", { name: "AWS" }).getAttribute("aria-valuenow")).toBe("84");
    expect(
      screen.getByText("Above 80 % of the limit · the service pauses when AWS and AI together reach US$10"),
    ).toBeTruthy();
    expect(screen.getByTestId("usage-error-rate").className).toContain("text-danger");
    expect(screen.getByText("Above 2 % limit")).toBeTruthy();
    // `bg-surface` would win over `bg-danger-soft` in the stylesheet: the warning card must not carry it.
    expect(screen.getByTestId("usage-signups").className).toContain("bg-danger-soft");
    expect(screen.getByTestId("usage-signups").className).not.toContain("bg-surface");
    expect(screen.getByTestId("usage-signups").className).not.toContain("border-border");
    expect(screen.getByText("Burst: above the 10 a day threshold")).toBeTruthy();
  });

  it("shows no error-rate warning when the rate is under its limit, and none when there is no limit", async () => {
    renderUsage();
    await loaded();
    expect(screen.getByTestId("usage-error-rate").className).not.toContain("text-danger");
    expect(screen.queryByText(/Above .* limit$/)).toBeNull();
  });

  it("repeats the legend under Today and under Website vs AI app when they show a chip (Q10)", async () => {
    setVariant("small");
    renderUsage();
    await loaded();
    const legend = "Any figure about fewer than 5 people is hidden, so no one can be singled out.";
    expect(screen.getAllByText(legend)).toHaveLength(1); // Operations: under Today
    expect(
      cardOf(screen.getByText("Active users")).querySelector("[title^='Hidden to protect privacy']"),
    ).not.toBeNull();
    await userEvent.setup().click(screen.getByRole("tab", { name: "Product" }));
    await screen.findByText("Website vs AI app");
    expect(screen.getAllByText(legend).length).toBeGreaterThanOrEqual(2); // under the channels and at the bottom
  });

  it("shows an unavailable AWS spend as a dash and 'Not available yet', without a meter", async () => {
    setVariant("noAws");
    renderUsage();
    await loaded();
    expect(screen.getByText("Not available yet")).toBeTruthy();
    expect(screen.queryByRole("meter", { name: "AWS" })).toBeNull();
    expect(screen.getByRole("meter", { name: "AI" })).toBeTruthy();
  });

  it("gives every chart a label and a hidden table of dates and values", async () => {
    renderUsage();
    await loaded();
    const charts = screen.getAllByRole("img");
    expect(charts.length).toBeGreaterThanOrEqual(7);
    for (const chart of charts) expect(chart.getAttribute("aria-label")).toBeTruthy();
    const table = screen.getByRole("table", { name: "Requests per day, API and MCP" });
    expect(within(table).getAllByRole("row")).toHaveLength(8); // header + 7 days
    expect(screen.getAllByText("Today").length).toBeGreaterThan(0);
    expect(screen.getAllByText("7 days ago").length).toBeGreaterThan(0);
  });

  it("draws the chip, not a number, for people under k, and never a change over a hidden side", async () => {
    setVariant("small");
    renderUsage();
    await loaded();
    const active = cardOf(screen.getByText("Active users"));
    expect(within(active).getByText("fewer than 5")).toBeTruthy();
    expect(within(active).getByTitle("Change vs the previous period").textContent).toBe("—");
    expect(within(active).queryByText(/\d/, { selector: "span:not([title])" })).toBeNull();
    // no cap: the count stays and the meter is not drawn
    expect(screen.queryByRole("meter", { name: "Users against the cap" })).toBeNull();
    expect(screen.queryByText(/user cap/)).toBeNull();
  });
});

describe("Usage, Traffic", () => {
  async function openTraffic(): Promise<void> {
    renderUsage();
    await loaded();
    await userEvent.setup().click(screen.getByRole("tab", { name: "Traffic" }));
    await screen.findByText("Visits per page");
  }

  it("lists the design's page groups first, then the others, with their share", async () => {
    await openTraffic();
    const table = cardOf(screen.getByText("Visits per page"));
    const rows = within(table).getAllByRole("row").slice(1);
    expect(rows.map((r) => within(r).getAllByRole("rowheader")[0]?.textContent)).toEqual([
      "Landing",
      "Country pages",
      "Sources",
      "Coverage",
      "FAQ",
      "Legal",
      "Quality",
      "Other",
    ]);
    // Coverage had no previous visits: its change is a dash
    expect(within(nth(rows, 3)).getByTitle("Change vs the previous period").textContent).toBe("—");
  });

  it("names the top six countries in the page language and folds the rest and unknown into Other", async () => {
    await openTraffic();
    const table = cardOf(screen.getByText("Visits by visitor country"));
    const names = within(table)
      .getAllByRole("rowheader")
      .map((r) => r.textContent);
    expect(names).toEqual([
      "BRBrazil",
      "MXMexico",
      "ARArgentina",
      "COColombia",
      "CLChile",
      "PEPeru",
      "Other (3 countries)",
    ]);
  });

  it("derives 'No referrer (direct)' as visits minus every referrer row, and keeps Other as a dash change", async () => {
    await openTraffic();
    const table = cardOf(screen.getByText("Visits by referring site"));
    const rows = within(table).getAllByRole("row").slice(1);
    const cell = (row: HTMLElement, i: number): string => within(row).getAllByRole("cell").at(i)?.textContent ?? "";
    const named = rows.slice(0, -1).reduce((sum, r) => sum + Number(cell(r, 0).replaceAll(",", "")), 0);
    const direct = nth(rows, rows.length - 1);
    expect(within(direct).getByRole("rowheader").textContent).toBe("No referrer (direct)");
    const visits = cardOf(screen.getByText("Visits", { selector: "span" }));
    const total = Number(
      within(visits)
        .getAllByText(/^[\d,]+$/)[0]
        ?.textContent.replaceAll(",", ""),
    );
    expect(Number(cell(direct, 0).replaceAll(",", ""))).toBe(total - named);
    expect(cell(nth(rows, rows.length - 2), 1)).toBe("—");
  });
});

describe("Usage, Product", () => {
  async function openProduct(variant?: string): Promise<void> {
    if (variant) setVariant(variant);
    renderUsage();
    await loaded();
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "30 days" }));
    await user.click(screen.getByRole("tab", { name: "Product" }));
    await screen.findByText("Sign-up funnel");
  }

  it("shows the funnel with each step's share of the step before it", async () => {
    await openProduct();
    const funnel = within(screen.getByTestId("usage-funnel"));
    expect(funnel.getAllByText("Signed up").length).toBeGreaterThan(0);
    expect(funnel.getAllByText(/of sign-ups/)).toHaveLength(2 + 0); // onboarded and connected an AI app
    expect(funnel.getAllByText(/of onboarded/)).toHaveLength(1);
    expect(funnel.getAllByText(/of saved/)).toHaveLength(1);
  });

  it("shows one chip per hidden cell, and the legend names k once at the bottom", async () => {
    await openProduct();
    expect(screen.getAllByTitle("Hidden to protect privacy: fewer than 5 people").length).toBeGreaterThan(3);
    expect(
      screen.getByText("Any figure about fewer than 5 people is hidden, so no one can be singled out."),
    ).toBeTruthy();
  });

  it("sorts Source value by applied per 100 open, high to low, and by each column on click", async () => {
    await openProduct();
    const card = within(screen.getByTestId("usage-source-value"));
    const order = (): string[] => card.getAllByRole("rowheader").map((r) => r.textContent);
    const head = card.getByRole("columnheader", { name: /Applied per 100 open/ });
    expect(head.getAttribute("aria-sort")).toBe("descending");
    expect(within(head).getByRole("button").getAttribute("aria-label")).toBe(
      "Applied per 100 open, sorted high to low",
    );
    expect(order().at(-1)).toBe("Jobicy"); // hidden figures sort last
    const user = userEvent.setup();
    await user.click(within(head).getByRole("button"));
    expect(head.getAttribute("aria-sort")).toBe("ascending");
    expect(order().at(-1)).toBe("Jobicy");
    await user.click(card.getByRole("button", { name: "Sort by Open jobs" }));
    const open = card.getByRole("columnheader", { name: /Open jobs/ });
    expect(open.getAttribute("aria-sort")).toBe("descending");
    expect(head.getAttribute("aria-sort")).toBeNull();
    expect(order()[0]).toBe("Jobicy"); // the source with the most open jobs
  });

  it("shows retention as shaded shares, a dash for a week not yet over, and the chip for a hidden cell", async () => {
    await openProduct();
    const retention = within(screen.getByTestId("usage-retention"));
    expect(retention.getAllByText(/^\d+ %$/).length).toBeGreaterThan(3);
    expect(retention.getAllByText("—").length).toBeGreaterThan(0);
    expect(retention.getAllByTitle(/Hidden to protect privacy/).length).toBeGreaterThan(0);
  });

  it("with every group under k, no number reaches the page for a hidden figure", async () => {
    await openProduct("small");
    const chips = screen.getAllByTitle("Hidden to protect privacy: fewer than 5 people");
    expect(chips.length).toBeGreaterThan(10);
    for (const chip of chips) {
      expect(chip.textContent).toBe("fewer than 5");
      expect(chip.getAttribute("aria-label")).toBeNull();
    }
    const funnel = within(screen.getByTestId("usage-funnel"));
    expect(funnel.queryByText(/%/)).toBeNull(); // no share over a hidden number
    const retention = within(screen.getByTestId("usage-retention"));
    expect(retention.queryByText(/%/)).toBeNull();
    for (const bar of screen.getByTestId("usage-funnel").querySelectorAll("div[style*='width']")) {
      expect((bar as HTMLElement).style.width).toBe("0%");
    }
    // a chart with hidden days draws them without a bar and says so in its table, never with a number
    expect(screen.getAllByText("Days with fewer than 5 people are drawn without a bar.").length).toBeGreaterThan(0);
    const table = screen.getByRole("table", { name: "Website: active users per day" });
    expect(within(table).getAllByText("fewer than 5").length).toBeGreaterThan(5);
    await waitFor(() => {
      expect(screen.getByRole("tab", { name: "Product" }).getAttribute("aria-selected")).toBe("true");
    });
  });
});

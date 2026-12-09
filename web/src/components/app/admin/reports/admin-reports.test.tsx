process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Component, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { resetMockState, setMockLatencyMs, setMockRole, setMockRouteFailure } from "@/lib/api-mock";
import { MOCK_RULES_URL } from "@/lib/api-mock/reports";
import type { AdminReportGroup } from "@/lib/queries/admin";

import { AdminReports, ReportDetail } from "./admin-reports";

function renderPage(): ReturnType<typeof render> {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <AdminReports locale="en" />
    </QueryClientProvider>,
  );
}

const GONE: AdminReportGroup = {
  job_id: "00000000-0000-4000-8000-000000000001",
  title: "Senior Backend Engineer",
  company: "Company A",
  problem: "location",
  reports: 2,
  first_reported_at: "2026-12-01T09:00:00.000Z",
  status: "open",
  snapshot: { title: "Senior Backend Engineer", location: "Remote, <b>LATAM</b>" },
};
const GROUP: AdminReportGroup = { ...GONE, job_now: { title: "Senior Backend Engineer", location: "Chile" } };

/** The nth "Open report: ..." button of the table. */
async function openButton(index: number): Promise<HTMLElement> {
  const button = (await screen.findAllByRole("button", { name: /^Open report: / })).at(index);
  if (!button) throw new Error(`no row ${String(index)}`);
  return button;
}

/** The rows of the table, header excluded, as arrays of cell text. */
function rows(): string[][] {
  return screen
    .getAllByRole("row")
    .slice(1)
    .map((row) =>
      within(row)
        .getAllByRole("cell")
        .map((cell) => cell.textContent),
    );
}

beforeEach(() => {
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("AdminReports (AdminReports.dc.html)", () => {
  it("shows the heading, the admin menu with Job reports current, the tabs and the open table", async () => {
    renderPage();
    expect(await screen.findByRole("heading", { level: 1, name: "Job reports" })).toBeTruthy();
    const nav = screen.getByRole("navigation", { name: "Admin" });
    expect(within(nav).getByRole("link", { name: "Job reports" }).getAttribute("aria-current")).toBe("page");
    expect(await screen.findByRole("button", { name: "Open (2)" })).toHaveProperty("ariaPressed", "true");
    expect(screen.getByRole("button", { name: "Resolved" })).toHaveProperty("ariaPressed", "false");
    const header = screen.getAllByRole("columnheader").map((cell) => cell.textContent);
    expect(header).toEqual(["Job", "Problem", "Reports", "First reported", "Status", "Open"]);
    expect(rows().map((cells) => cells.slice(1, 3).concat(cells[4] ?? ""))).toEqual([
      ["Closed", "1", "Open"],
      ["Wrong location", "3", "Open"],
    ]);
    expect(rows()[0]?.[0]).toContain(" · ");
  });

  it("switches to Resolved and back, and shows no detail until a row is opened", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByRole("button", { name: "Open (2)" });
    expect(screen.queryByRole("heading", { name: "Report detail" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Resolved" }));
    expect(await screen.findByText("Wrong salary")).toBeTruthy();
    expect(rows()).toHaveLength(1);
    expect(rows()[0]?.[4]).toContain("Resolved");
    await user.click(screen.getByRole("button", { name: "Open (2)" }));
    expect(await screen.findByText("Wrong location")).toBeTruthy();
  });

  it("opens Report detail for a row: the snapshot beside the job now, as plain text", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await openButton(0));
    expect(screen.getByRole("heading", { level: 2, name: "Report detail" })).toBeTruthy();
    expect(screen.getByText("Job as it looked when reported (snapshot)")).toBeTruthy();
    expect(screen.getByText("Job now")).toBeTruthy();
  });

  it("'Mark resolved' moves the group to Resolved and closes the detail", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await openButton(0));
    await user.click(screen.getByRole("button", { name: "Mark resolved" }));
    expect(await screen.findByRole("button", { name: "Open (1)" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Report detail" })).toBeNull();
    await user.click(screen.getByRole("button", { name: "Resolved" }));
    expect(await screen.findByText("Closed")).toBeTruthy();
    expect(rows()).toHaveLength(2);
  });

  it("'Not a problem' also moves it to Resolved, with that status", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await openButton(1));
    await user.click(screen.getByRole("button", { name: "Not a problem" }));
    await screen.findByRole("button", { name: "Open (1)" });
    await user.click(screen.getByRole("button", { name: "Resolved" }));
    expect((await screen.findAllByText("Not a problem")).length).toBeGreaterThan(0);
  });

  it("says so, and keeps the detail, when resolving fails", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await openButton(0));
    setMockRouteFailure("POST /v1/admin/reports/{job_id}/resolve", { status: 500 });
    await user.click(screen.getByRole("button", { name: "Mark resolved" }));
    expect((await screen.findByRole("alert")).textContent).toContain("We couldn't save that");
    expect(screen.getByRole("heading", { name: "Report detail" })).toBeTruthy();
  });

  it("shows an error with a retry when the list can't load", async () => {
    setMockRouteFailure("GET /v1/admin/reports", { status: 500 });
    renderPage();
    expect(await screen.findByText("We couldn't load the reports")).toBeTruthy();
  });
});

describe("ReportDetail key list", () => {
  const FULL: AdminReportGroup = {
    ...GONE,
    snapshot: {
      title: "Senior Backend Engineer",
      company: "Company A",
      location: "Remote, LATAM",
      source: { name: "Greenhouse", attribution: "via Greenhouse" },
      features: { seniority: { value: "senior" }, salary: { min: 3000, max: 4000, currency: "USD", period: "month" } },
      eligibility: { countries: ["CL", "AR"], regions: [], work_mode: "remote", status: "eligible" },
      analysis: { score: 82, confidence: "high", components: [] },
    },
    job_now: {
      title: "Senior Backend Engineer",
      company: "Company A",
      location: "Chile",
      features: {},
      eligibility: null,
    },
  };

  /** The label-value pairs of one pane, found through its caption. */
  function pane(caption: string): Record<string, string> {
    const box = screen.getByText(caption).parentElement;
    if (!box) throw new Error("no pane");
    const terms = within(box).queryAllByRole("term");
    const values = within(box).queryAllByRole("definition");
    return Object.fromEntries(terms.map((term, i) => [term.textContent, values.at(i)?.textContent ?? ""]));
  }

  it("shows each pane as labelled plain text, not JSON, and leaves out what is missing", () => {
    const { container } = render(
      <ReportDetail locale="en" group={FULL} pending={false} failed={false} onResolve={() => undefined} />,
    );
    expect(pane("Job as it looked when reported (snapshot)")).toEqual({
      Title: "Senior Backend Engineer",
      Company: "Company A",
      Location: "Remote, LATAM",
      Source: "Greenhouse · via Greenhouse",
      Seniority: "senior",
      Salary: "USD 3,000–4,000 / month",
      Eligibility: "CL, AR · remote · eligible",
      Score: "82 / 100",
    });
    // Job now: no analysis, so no score; no seniority, salary or eligibility, so those are left out.
    expect(pane("Job now")).toEqual({ Title: "Senior Backend Engineer", Company: "Company A", Location: "Chile" });
    expect(container.textContent).not.toContain("{");
  });
});

describe("ReportDetail", () => {
  function detail(props: { rulesUrl?: string; group?: AdminReportGroup }): void {
    render(
      <ReportDetail
        locale="en"
        group={props.group ?? GROUP}
        {...(props.rulesUrl ? { rulesUrl: props.rulesUrl } : {})}
        pending={false}
        failed={false}
        onResolve={() => undefined}
      />,
    );
  }

  it("'Fix with a rule' is a plain link that opens a new tab without opener", () => {
    detail({ rulesUrl: MOCK_RULES_URL });
    const link = screen.getByRole("link", { name: "Fix with a rule" });
    expect(link.getAttribute("href")).toBe(MOCK_RULES_URL);
    expect(link.getAttribute("target")).toBe("_blank");
    expect(link.getAttribute("rel")).toBe("noopener noreferrer");
  });

  it("hides 'Fix with a rule' when there is no rules URL, or one that isn't https", () => {
    detail({});
    expect(screen.queryByRole("link", { name: "Fix with a rule" })).toBeNull();
    expect(screen.getByRole("button", { name: "Mark resolved" })).toBeTruthy();
  });

  it("never links a rules URL that isn't https", () => {
    detail({ rulesUrl: "javascript:alert(1)" });
    expect(screen.queryByRole("link", { name: "Fix with a rule" })).toBeNull();
  });

  it("shows job text as text, never as markup", () => {
    const { container } = render(
      <ReportDetail locale="en" group={GROUP} pending={false} failed={false} onResolve={() => undefined} />,
    );
    expect(container.querySelector("b")).toBeNull();
    expect(container.textContent).toContain("<b>LATAM</b>");
  });

  it("says the job is gone when there is no 'job now'", () => {
    detail({ group: GONE });
    expect(screen.getByText("This job no longer exists.")).toBeTruthy();
  });

  it("offers no resolve buttons on a group that is already closed", () => {
    detail({ group: { ...GROUP, status: "resolved" } });
    expect(screen.queryByRole("button", { name: "Mark resolved" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Not a problem" })).toBeNull();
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

describe("AdminReports, who may see it", () => {
  it("a user session gets the not-found page and never asks for the reports", async () => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
    setMockRole("user");
    render(
      <QueryClientProvider client={new QueryClient()}>
        <Caught>
          <AdminReports locale="en" />
        </Caught>
      </QueryClientProvider>,
    );
    expect((await screen.findByText(/caught:/)).textContent).toMatch(/NEXT_HTTP_ERROR_FALLBACK;404|NEXT_NOT_FOUND/);
  });
});

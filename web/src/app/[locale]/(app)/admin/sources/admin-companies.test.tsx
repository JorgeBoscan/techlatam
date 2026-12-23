process.env.NEXT_PUBLIC_API_MOCK = "1";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Component, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError } from "@/lib/api-client";
import { resetMockState, setMockLatencyMs, setMockRole } from "@/lib/api-mock";
import { MOCK_ADMIN_COMPANIES_KEY } from "@/lib/api-mock/admin-companies";
import type { AdminCompanies } from "@/lib/queries/admin-companies";

import { AdminCompanies as Page } from "./admin-companies";

const LIST = "/v1/admin/companies";
const real = apiClient.request.bind(apiClient) as (...args: unknown[]) => Promise<unknown>;

function renderPage() {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <Page locale="en" />
    </QueryClientProvider>,
  );
}

async function table(): Promise<HTMLElement> {
  return screen.findByRole("table", { name: "Companies" });
}

/** The row of a company, by the start of its first cell (a pending row has a note under the name). */
async function rowOf(name: string): Promise<HTMLElement> {
  const row = within(await table())
    .getAllByRole("row")
    .find((r) => r.querySelector("td")?.textContent.startsWith(name));
  if (!row) throw new Error(`no row for ${name}`);
  return row;
}

function names(): string[] {
  return within(screen.getByRole("table", { name: "Companies" }))
    .getAllByRole("row")
    .slice(1)
    .map((r) => r.querySelector("td")?.firstChild?.textContent ?? "");
}

function filter(name: string): HTMLElement {
  return within(screen.getByRole("group", { name: "Filter companies by status" })).getByRole("button", { name });
}

/** A row's action button: its name is the label and the company ("Disable Acme Labs"), or the company and why it waits. */
function action(row: HTMLElement, label: string): HTMLElement {
  return within(row).getByRole("button", { name: (accessible) => accessible.startsWith(`${label} `) });
}

/** Answers `route` with `failure` and passes every other route through. */
function refuse(route: string, failure: ApiError) {
  return vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) => {
    if (path === route) return Promise.reject(failure);
    return real(path, ...rest);
  });
}

beforeEach(() => {
  vi.restoreAllMocks();
  window.sessionStorage.clear();
  resetMockState();
  setMockLatencyMs(0);
  setMockRole("admin");
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("Companies and sources, list", () => {
  it("shows the three tiles and the rows in the order the API sends them", async () => {
    renderPage();
    await table();
    const tiles = screen.getAllByTestId("tile-value").map((t) => t.textContent);
    expect(tiles).toEqual(["6", "2", "2"]); // Active, Discovered, Failing
    expect(screen.getByText("across 5 ATS")).toBeTruthy();
    expect(screen.getByText("waiting for review")).toBeTruthy();
    expect(screen.getByText("2+ runs in a row")).toBeTruthy();
    expect(names().slice(0, 3)).toEqual(["Globex Corporation", "Initech", "Acme Labs"]);
  });

  it("shows the columns of the render and '—' for a company that never answered", async () => {
    renderPage();
    const headers = within(await table())
      .getAllByRole("columnheader")
      .map((h) => h.textContent);
    expect(headers).toEqual(["Company", "Source", "Board", "Status", "Last OK", "LATAM / total jobs", "Action"]);
    const initech = await rowOf("Initech");
    const cells = within(initech).getAllByRole("cell");
    expect(cells[1]?.textContent).toBe("Lever");
    expect(cells[4]?.textContent).toBe("—");
    expect(cells[5]?.textContent).toBe("—");
    expect(within(await rowOf("Acme Labs")).getAllByRole("cell")[5]?.textContent).toBe("61 / 148");
  });

  it("v1-58: below 641 px the board id is under the company name, and the Board column is hidden on phones", async () => {
    renderPage();
    const headers = within(await table()).getAllByRole("columnheader");
    expect(headers[2]?.className).toContain("max-[640px]:hidden");
    const cells = within(await rowOf("Acme Labs")).getAllByRole("cell");
    expect(cells[2]?.className).toContain("max-[640px]:hidden");
    const line = cells[0]?.querySelector("span.min-\\[641px\\]\\:hidden");
    expect(line?.textContent).toBe(cells[2]?.textContent);
    expect(line?.textContent).toBeTruthy();
    expect(line?.className).toContain("text-[12px]");
  });

  it("marks a pending row, and the Export button's count says how many changes wait", async () => {
    renderPage();
    expect(within(await rowOf("Umbrella Corp")).getByText("Not in the data repo yet")).toBeTruthy();
    expect(within(await rowOf("Acme Labs")).queryByText("Not in the data repo yet")).toBeNull();
    expect(screen.getByText("3 changes are not in the data repo yet.")).toBeTruthy();
  });

  it("uses the render's labels, and shows one action per status: Disable, Activate, Check", async () => {
    renderPage();
    await table();
    expect(screen.getByRole("button", { name: "+ Add company" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Export to data repo" })).toBeTruthy();
    expect(action(await rowOf("Acme Labs"), "Disable")).toBeTruthy();
    expect(action(await rowOf("Soylent Corp"), "Activate")).toBeTruthy();
    expect(action(await rowOf("Globex Corporation"), "Check")).toBeTruthy();
    expect(action(await rowOf("Pied Piper"), "Activate")).toBeTruthy();
  });

  it("offers Disable only on a Teamtailor or Workday row, never Activate", async () => {
    renderPage();
    for (const name of ["Stark Industries", "Wayne Enterprises"]) {
      const buttons = within(await rowOf(name)).getAllByRole("button");
      expect(buttons.map((b) => b.textContent)).toEqual(["Disable"]);
    }
  });
});

describe("Companies and sources, host sites", () => {
  it("a disabled Teamtailor row has no Activate, and a failing Workday row offers Disable, not Check", async () => {
    const list = (await real(LIST, "get")) as AdminCompanies;
    const edited: AdminCompanies = {
      ...list,
      companies: list.companies.map((c) => {
        if (c.source === "teamtailor") return { ...c, status: "disabled" as const };
        return c.source === "workday" ? { ...c, status: "failing" as const } : c;
      }),
    };
    vi.spyOn(apiClient, "request").mockImplementation((path: string, ...rest: unknown[]) =>
      path === LIST ? Promise.resolve(edited) : real(path, ...rest),
    );
    renderPage();
    expect(within(await rowOf("Wayne Enterprises")).queryByRole("button")).toBeNull();
    expect(
      within(await rowOf("Stark Industries"))
        .getAllByRole("button")
        .map((b) => b.textContent),
    ).toEqual(["Disable"]);
  });
});

describe("Companies and sources, filters", () => {
  it("All is pressed at first; each filter keeps only its status and says which is pressed", async () => {
    renderPage();
    await table();
    expect(filter("All").getAttribute("aria-pressed")).toBe("true");
    const user = userEvent.setup();
    await user.click(filter("Failing"));
    expect(filter("Failing").getAttribute("aria-pressed")).toBe("true");
    expect(filter("All").getAttribute("aria-pressed")).toBe("false");
    expect(names()).toEqual(["Globex Corporation", "Initech"]);
    await user.click(filter("Disabled"));
    expect(names()).toEqual(["Cyberdyne", "Pied Piper"]);
    await user.click(filter("Discovered"));
    expect(names()).toHaveLength(2);
    await user.click(filter("Active"));
    expect(names()).toHaveLength(6);
  });

  it("says so when a filter has no rows: Discovered shows 0 and the empty line when none was found", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_COMPANIES_KEY, "noDiscovered");
    renderPage();
    await table();
    expect(screen.getAllByTestId("tile-value")[1]?.textContent).toBe("0");
    await userEvent.setup().click(filter("Discovered"));
    expect(screen.getByText("No companies with this status.")).toBeTruthy();
  });

  it("says so when there are no companies at all", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_COMPANIES_KEY, "empty");
    renderPage();
    expect(await screen.findByText("No companies yet.")).toBeTruthy();
  });

  it("shows a load error with Retry, and Retry reads the list again", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_COMPANIES_KEY, "error");
    renderPage();
    const alert = await screen.findByRole("alert");
    expect(within(alert).getByText("We couldn't load the companies")).toBeTruthy();
    window.sessionStorage.clear();
    await userEvent.setup().click(within(alert).getByRole("button", { name: "Try again" }));
    expect(await table()).toBeTruthy();
  });
});

describe("Companies and sources, row actions", () => {
  it("Disable sends the change, reads the list again and the row says Disabled", async () => {
    const request = vi.spyOn(apiClient, "request");
    renderPage();
    const user = userEvent.setup();
    await user.click(action(await rowOf("Acme Labs"), "Disable"));
    await waitFor(() => {
      expect(within(screen.getByRole("table", { name: "Companies" })).getAllByText("Disabled")).toHaveLength(3);
    });
    const post = request.mock.calls.find(([path]) => path === "/v1/admin/companies/{source}/{board}/disable");
    expect(post?.[2]).toEqual({ params: { path: { source: "greenhouse", board: "acme-labs" } } });
  });

  it("sends a Workday board id as it is: the client encodes the slash as one path segment", async () => {
    const request = vi.spyOn(apiClient, "request");
    renderPage();
    await userEvent.setup().click(action(await rowOf("Stark Industries"), "Disable"));
    await waitFor(() => {
      expect(request.mock.calls.some(([path]) => path === "/v1/admin/companies/{source}/{board}/disable")).toBe(true);
    });
    const post = request.mock.calls.find(([path]) => path === "/v1/admin/companies/{source}/{board}/disable");
    expect(post?.[2]).toEqual({
      params: { path: { source: "workday", board: "stark.wd5.example.test/Stark" } },
    });
  });

  it.each([
    [
      "host_site",
      new ApiError(422, "host_site", "x", { error: { code: "host_site", message: "x" } }),
      /company ids are hosts/,
    ],
    [
      "multi_match",
      new ApiError(422, "http_422", "Unprocessable", { error: "multi_match" }),
      /matches several entries; activate it in the data repo/,
    ],
    [
      "multi_match in the standard body",
      new ApiError(422, "multi_match", "x", { error: { code: "multi_match" } }),
      /matches several entries; activate it in the data repo/,
    ],
    ["an unknown failure", new ApiError(500, "internal", "x"), /could not be made/],
    ["a paused service", new ApiError(503, "unavailable", "x"), /could not be made/],
  ] as const)("Activate shows %s inline on the row, not a crash", async (_name, failure, message) => {
    refuse("/v1/admin/companies/{source}/{board}/activate", failure);
    renderPage();
    const row = await rowOf("Soylent Corp");
    await userEvent.setup().click(action(row, "Activate"));
    const alert = await within(await rowOf("Soylent Corp")).findByRole("alert");
    expect(alert.textContent).toMatch(message);
    // A multi-match is final (nothing on the page fixes it): no button to retry. Every other refusal keeps its button.
    const buttons = within(await rowOf("Soylent Corp")).queryAllByRole("button");
    expect(buttons).toHaveLength(message.source.includes("several entries") ? 0 : 1);
  });

  it("the sample company the data repo holds twice answers 422 multi_match on Disable, worded for Disable, with no retry", async () => {
    renderPage();
    await userEvent.setup().click(action(await rowOf("Twin Entry Inc"), "Disable"));
    const row = await rowOf("Twin Entry Inc");
    expect((await within(row).findByRole("alert")).textContent).toBe(
      "This company matches several entries; disable it in the data repo.",
    );
    expect(within(row).queryByRole("button")).toBeNull();
  });

  it("Disable shows a mocked 422 multi_match inline on the row", async () => {
    refuse(
      "/v1/admin/companies/{source}/{board}/disable",
      new ApiError(422, "http_422", "Unprocessable", { error: "multi_match" }),
    );
    renderPage();
    await userEvent.setup().click(action(await rowOf("Hooli"), "Disable"));
    expect((await within(await rowOf("Hooli")).findByRole("alert")).textContent).toBe(
      "This company matches several entries; disable it in the data repo.",
    );
    expect(within(await rowOf("Hooli")).queryByRole("button")).toBeNull();
  });

  it("Check starts, the row says Checking… and its button is blocked, then the company answers", async () => {
    renderPage();
    await userEvent.setup().click(action(await rowOf("Initech"), "Check"));
    const row = await rowOf("Initech");
    await waitFor(() => {
      expect(within(row).getAllByText("Checking…")).toHaveLength(2); // the chip and the blocked button
    });
    expect(
      within(row)
        .getByRole("button", { name: /Initech: Checking…/ })
        .getAttribute("aria-disabled"),
    ).toBe("true");
  });

  it("blocks Check during the cooldown and says how long is left", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_COMPANIES_KEY, "cooldown");
    renderPage();
    const button = within(await rowOf("Globex Corporation")).getByRole("button", {
      name: /Globex Corporation: Available in 5 h/,
    });
    expect(button.getAttribute("aria-disabled")).toBe("true");
  });

  it("shows a dropped check as Not run with its note, and Check works again", async () => {
    window.sessionStorage.setItem(MOCK_ADMIN_COMPANIES_KEY, "dropped");
    renderPage();
    const row = await rowOf("Initech");
    expect(within(row).getByText("Not run")).toBeTruthy();
    expect(within(row).getByText("The queued check was not picked up in time. Try again.")).toBeTruthy();
    expect(action(row, "Check").getAttribute("aria-disabled")).not.toBe("true");
  });

  it.each([
    ["cooldown", /Already checked\. Available in 5 h\./],
    ["running", /Initech is being collected right now\./],
    ["disabled", /Initech is turned off/],
  ] as const)("a refused Check (409 %s) says why inline", async (reason, message) => {
    refuse(
      "/v1/admin/companies/{source}/{board}/check",
      new ApiError(409, "http_409", "c", {
        error: "conflict",
        reason,
        next_check_at: new Date(Date.now() + 5 * 3_600_000).toISOString(),
      }),
    );
    renderPage();
    await userEvent.setup().click(action(await rowOf("Initech"), "Check"));
    expect((await within(await rowOf("Initech")).findByRole("alert")).textContent).toMatch(message);
  });
});

describe("Companies and sources, export", () => {
  it("downloads the YAML, with the render's label, and the button stays enabled when nothing is pending", async () => {
    const created: Blob[] = [];
    vi.stubGlobal("URL", {
      ...URL,
      createObjectURL: vi.fn((blob: Blob) => {
        created.push(blob);
        return "blob:mock";
      }),
      revokeObjectURL: vi.fn(),
    });
    const names: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(function (this: HTMLAnchorElement) {
      names.push(this.download);
    });
    window.sessionStorage.setItem(MOCK_ADMIN_COMPANIES_KEY, "empty");
    renderPage();
    await screen.findByText("No companies yet.");
    const button = screen.getByRole("button", { name: "Export to data repo" });
    expect(button.getAttribute("aria-disabled")).not.toBe("true");
    await userEvent.setup().click(button);
    await waitFor(() => {
      expect(names).toHaveLength(1);
    });
    expect(names[0]).toMatch(/^techlatam-pending-\d{4}-\d{2}-\d{2}\.yaml$/);
    expect(created).toHaveLength(1);
  });

  it("says so when the export could not be downloaded", async () => {
    refuse("/v1/admin/companies/export", new ApiError(503, "unavailable", "x"));
    renderPage();
    await table();
    await userEvent.setup().click(screen.getByRole("button", { name: "Export to data repo" }));
    expect((await screen.findByRole("alert")).textContent).toContain("The export could not be downloaded");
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
        <Page locale="en" />
      </Caught>
    </QueryClientProvider>,
  );
}

const NOT_FOUND = /caught: .*(NEXT_HTTP_ERROR_FALLBACK;404|NEXT_NOT_FOUND)/;

describe("Companies and sources, admin only", () => {
  beforeEach(() => {
    vi.spyOn(console, "error").mockImplementation(() => undefined);
  });

  it("a user session gets the not-found page and never asks for the companies or the sources", async () => {
    setMockRole("user");
    const request = vi.spyOn(apiClient, "request");
    renderBoundary();
    expect(await screen.findByText(NOT_FOUND)).toBeTruthy();
    expect(request.mock.calls.filter(([path]) => path.startsWith("/v1/admin"))).toEqual([]);
  });

  it("an admin session sees the page (positive control)", async () => {
    renderBoundary();
    await table();
    expect(screen.queryByText(NOT_FOUND)).toBeNull();
  });

  it("the API refusing the list with 403 gets the not-found page too", async () => {
    refuse(LIST, new ApiError(403, "forbidden", "Admins only."));
    renderBoundary();
    expect(await screen.findByText(NOT_FOUND)).toBeTruthy();
  });
});

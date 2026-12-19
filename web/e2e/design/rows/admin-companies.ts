import { expect, type Locator, type Page } from "@playwright/test";

import type { ScreenRow, ScreenState } from "../lib/rows";

// docs/design/pages/AdminCompanies.dc.html draws the page (header, tiles, filters, table, the Job boards placeholder).
// Built on top of it from the same tokens (docs/design/checklists/AdminCompanies.md): the Add dialog, the row errors, the
// Checking and Not run chips, the switches and the Job boards table (the v1-21 / v1-25 Sources list). The admin session
// is the mock's "admin" seed; the scenarios are `tl.mockAdminCompanies` and `tl.mockAdminSources` (sessionStorage), the
// failures `tl.e2eCompaniesFail` and `tl.e2eRerunFail` (localStorage), all read when the page loads.
const ROLE_KEY = "tl.e2eRole";
const COMPANIES_KEY = "tl.mockAdminCompanies";
const SOURCES_KEY = "tl.mockAdminSources";
const FAIL_KEY = "tl.e2eCompaniesFail";
const RERUN_FAIL_KEY = "tl.e2eRerunFail";
const RERUN = "Re-run Get on Board";

interface Setup {
  readonly companies?: string;
  readonly sources?: string;
  readonly fail?: string;
}

async function open(page: Page, setup: Setup = {}): Promise<void> {
  await page.goto("/en/admin/sources");
  await page.evaluate(
    ({ role, companiesKey, sourcesKey, failKey, rerunFailKey, companies, sources, fail }) => {
      window.localStorage.setItem(role, "admin");
      window.localStorage.removeItem(failKey);
      window.localStorage.removeItem(rerunFailKey);
      if (fail) window.localStorage.setItem(failKey, fail);
      for (const [key, value] of [
        [companiesKey, companies],
        [sourcesKey, sources],
      ] as const) {
        if (value) window.sessionStorage.setItem(key, value);
        else window.sessionStorage.removeItem(key);
      }
    },
    {
      role: ROLE_KEY,
      companiesKey: COMPANIES_KEY,
      sourcesKey: SOURCES_KEY,
      failKey: FAIL_KEY,
      rerunFailKey: RERUN_FAIL_KEY,
      companies: setup.companies ?? "",
      sources: setup.sources ?? "",
      fail: setup.fail ?? "",
    },
  );
  await page.reload();
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("table", { name: "Job boards" })).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

const companies = (page: Page): Locator => page.getByRole("table", { name: "Companies" });
const boards = (page: Page): Locator => page.getByRole("table", { name: "Job boards" });
const rowOf = (page: Page, name: string): Locator => companies(page).getByRole("row").filter({ hasText: name });

/** The page in a scenario, then `then` (a filter click, a dialog, a refused action), then the text that proves the state. */
const state = (
  name: string,
  setup: Setup,
  then: (page: Page) => Promise<void> = () => Promise.resolve(),
): ScreenState => ({
  name,
  prepare: async (page: Page): Promise<void> => {
    await open(page, setup);
    await then(page);
  },
});

const filter = (name: string) => async (page: Page) => {
  await page.getByRole("group", { name: "Filter companies by status" }).getByRole("button", { name }).click();
  await expect(page.getByRole("button", { name, pressed: true })).toBeVisible();
};

async function openDialog(page: Page): Promise<Locator> {
  await page.getByRole("button", { name: "+ Add company" }).click();
  const dialog = page.getByRole("dialog", { name: "Add a company" });
  await expect(dialog).toBeVisible();
  return dialog;
}

async function fill(dialog: Locator, name: string, board: string, ats = "lever"): Promise<void> {
  await dialog.getByLabel(/Company name/).fill(name);
  await dialog.getByLabel(/^ATS/).selectOption(ats);
  await dialog.getByLabel(/Board id/).fill(board);
  await dialog.getByRole("button", { name: "Add company" }).click();
}

const dialogState = (name: string, setup: Setup, fillIn: (dialog: Locator) => Promise<void>, text: RegExp | string) =>
  state(name, setup, async (page) => {
    const dialog = await openDialog(page);
    await fillIn(dialog);
    await expect(dialog.getByText(text)).toBeVisible();
  });

/** A row action refused: the inline sentence under the company's name. */
const refused = (name: string, setup: Setup, target: { company: string; button: RegExp }, text: RegExp | string) =>
  state(name, setup, async (page) => {
    await rowOf(page, target.company).getByRole("button", { name: target.button }).click();
    await expect(rowOf(page, target.company).getByRole("alert")).toContainText(text);
  });

const FAILURES = (name: string, chip: RegExp, text: string): ScreenState =>
  state(name, { sources: "failures" }, async (page) => {
    await boards(page).getByRole("button", { name: chip }).click();
    await expect(page.getByRole("dialog").getByText(text)).toBeVisible();
  });

async function openConfirm(page: Page): Promise<void> {
  await page.getByRole("button", { name: RERUN }).click();
  await expect(page.getByRole("dialog", { name: "Re-run Get on Board?" })).toBeVisible();
}

const row: ScreenRow = {
  screen: "admin-companies",
  design: "AdminCompanies.dc.html",
  checklist: "AdminCompanies.md",
  reference: "AdminCompanies.png",
  route: "/en/admin/sources",
  states: [
    // The render's three statuses (Active, Discovered, Failing) plus Disabled, a pending row and the Job boards card.
    state("default", {}),
    state("filter-active", {}, filter("Active")),
    state("filter-discovered", {}, filter("Discovered")),
    state("filter-failing", {}, filter("Failing")),
    state("filter-disabled", {}, filter("Disabled")),
    // What the service shows today: no discovered rows, so the tile says 0 and the filter its empty line.
    state("empty-filter", { companies: "noDiscovered" }, async (page) => {
      await filter("Discovered")(page);
      await expect(page.getByText("No companies with this status.")).toBeVisible();
    }),
    state("empty", { companies: "empty" }, async (page) => {
      await expect(page.getByText("No companies yet.")).toBeVisible();
    }),
    state("error", { companies: "error" }, async (page) => {
      await expect(page.getByText("We couldn't load the companies")).toBeVisible();
    }),
    // The Add dialog: empty, then each refusal.
    state("dialog-empty", {}, async (page) => {
      await openDialog(page);
    }),
    dialogState(
      "dialog-field-errors",
      {},
      async (dialog) => {
        await dialog.getByRole("button", { name: "Add company" }).click();
      },
      "Enter the company's name.",
    ),
    dialogState(
      "dialog-exists",
      {},
      (dialog) => fill(dialog, "Acme again", "acme-labs", "greenhouse"),
      "This company is already in the list.",
    ),
    dialogState(
      "dialog-host-site",
      { fail: "add_host_site" },
      (dialog) => fill(dialog, "Some site", "some-site"),
      "This ATS can only be added in the data repo.",
    ),
    dialogState(
      "dialog-paused",
      { fail: "paused" },
      (dialog) => fill(dialog, "Some site", "some-site"),
      "The change could not be made. Try again in a few minutes.",
    ),
    // Check: in progress, waiting out the cooldown, and a run the queue dropped.
    state("check-starting", { companies: "checking" }, async (page) => {
      await expect(rowOf(page, "Initech").getByText("Checking…").first()).toBeVisible();
    }),
    state("check-cooldown", { companies: "cooldown" }, async (page) => {
      await expect(rowOf(page, "Globex").getByRole("button", { name: /Available in 5 h/ })).toBeVisible();
    }),
    state("check-dropped", { companies: "dropped" }, async (page) => {
      await expect(rowOf(page, "Initech").getByText("Not run")).toBeVisible();
    }),
    // Row refusals, inline under the company's name.
    refused(
      "row-host-site",
      { fail: "host_site" },
      { company: "Soylent Corp", button: /^Activate/ },
      /company ids are hosts/,
    ),
    refused(
      "row-multi-match-activate",
      { fail: "multi_match" },
      { company: "Soylent Corp", button: /^Activate/ },
      "activate it in the data repo",
    ),
    refused(
      "row-multi-match-disable",
      {},
      { company: "Twin Entry Inc", button: /^Disable/ },
      "disable it in the data repo",
    ),
    refused("row-paused", { fail: "paused" }, { company: "Acme Labs", button: /^Disable/ }, "could not be made"),
    // The Job boards card: the default shows every source with its switch; these are its other states.
    state("boards-off", { sources: "disabled" }, async (page) => {
      await expect(page.getByText("Paused while the tenants")).toBeVisible();
    }),
    state("boards-switch-error", { fail: "source_host_site" }, async (page) => {
      await boards(page).getByRole("switch", { name: "Turn Lever off" }).click();
      await expect(boards(page).getByRole("alert")).toContainText("can only be switched on in the data repo");
    }),
    state("boards-starting", { sources: "starting" }, async (page) => {
      await expect(boards(page).getByText("Starting")).toBeVisible();
    }),
    state("boards-dropped", { sources: "dropped" }, async (page) => {
      await expect(boards(page).getByText("Dropped")).toBeVisible();
    }),
    state("confirm", {}, openConfirm),
    state("cooling-down", {}, async (page) => {
      await openConfirm(page);
      await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(page.getByRole("button", { name: "Get on Board: Available in 6 h" })).toBeVisible();
    }),
    state("rerun-error", { fail: "" }, async (page) => {
      await page.evaluate((key) => {
        window.localStorage.setItem(key, "1");
      }, RERUN_FAIL_KEY);
      await openConfirm(page);
      await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
      await expect(page.getByRole("alert")).toHaveText("The re-run could not start. Try again in a few minutes.");
    }),
    FAILURES("failures-two", /Partial: see the failures of Greenhouse/, "puzzle-consulting-services"),
    FAILURES("failures-more", /Failed: see the failures of Get on Board/, "And 10 more."),
    FAILURES("failures-lost", /Partial: see the failures of Lever/, "Jobs that could not be saved: 7"),
    FAILURES("failures-not-recorded", /Partial: see the failures of Ashby/, "No details were recorded"),
  ],
};

export default row;

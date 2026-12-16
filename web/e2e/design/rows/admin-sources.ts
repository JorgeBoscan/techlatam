import { expect, type Page } from "@playwright/test";

import type { ScreenRow, ScreenState } from "../lib/rows";

// No render draws the Sources tab (docs/design/checklists/AdminSources.md): it is built from the "Last ingestion run"
// table of docs/design/pages/Admin.dc.html and the buttons and dialog frame of AdminUsers.dc.html. The admin session is
// the mock's "admin" seed; `tl.e2eRerunFail` makes the next re-run a 503 (src/lib/api-mock/admin.ts).
const ROLE_KEY = "tl.e2eRole";
const FAIL_KEY = "tl.e2eRerunFail";
const SCENARIO_KEY = "tl.mockAdminSources";
const RERUN = "Re-run Get on Board";

async function openSources(page: Page, scenario?: string): Promise<void> {
  await page.goto("/en/admin/sources");
  await page.evaluate(
    ({ role, key, name }) => {
      window.localStorage.setItem(role, "admin");
      if (name) window.sessionStorage.setItem(key, name);
    },
    { role: ROLE_KEY, key: SCENARIO_KEY, name: scenario ?? "" },
  );
  await page.reload();
  await page.waitForLoadState("networkidle");
  // Only the layout of the width is visible: the other is display: none and left out of the role tree.
  await expect(page.getByRole("table", { name: "Sources" })).toBeVisible();
  await page.evaluate(() => document.fonts.ready);
}

/** The list in one of the mock's states (`MOCK_ADMIN_SOURCES_KEY`), waiting for the text that proves it. */
const scenario = (name: string, scene: string, text: string): ScreenState => ({
  name: scene,
  prepare: async (page: Page): Promise<void> => {
    await openSources(page, name);
    await expect(page.getByRole("table", { name: "Sources" }).getByText(text).first()).toBeVisible();
  },
});

/** The failure dialog of one source's chip, in the `failures` state of the list. */
const failuresDialog = (name: string, chip: RegExp, text: string): ScreenState => ({
  name,
  prepare: async (page: Page): Promise<void> => {
    await openSources(page, "failures");
    await page.getByRole("table", { name: "Sources" }).getByRole("button", { name: chip }).click();
    await expect(page.getByRole("dialog").getByText(text)).toBeVisible();
    await page.evaluate(() => document.fonts.ready);
  },
});

async function openConfirm(page: Page): Promise<void> {
  await openSources(page);
  await expect(page.getByRole("button", { name: RERUN })).toBeVisible();
  await page.getByRole("button", { name: RERUN }).click();
  await expect(page.getByRole("dialog", { name: "Re-run Get on Board?" })).toBeVisible();
}

const row: ScreenRow = {
  screen: "admin-sources",
  design: "Admin.dc.html",
  checklist: "AdminSources.md",
  reference: "Admin.png",
  route: "/en/admin/sources",
  states: [
    // Four sources: one cooling down for 4 h, one failed, one ok, one that never ran.
    { name: "default", prepare: (page: Page) => openSources(page) },
    { name: "confirm", prepare: openConfirm },
    // v1-25: no render draws these; each is built from the table's chips and cells (DECISIONS 2026-12-16).
    scenario("starting", "starting", "Starting"),
    scenario("running", "running", "Running"),
    scenario("dropped", "dropped", "Dropped"),
    scenario("disabled", "disabled", "Paused while the tenants"),
    failuresDialog("failures-two", /Partial: see the failures of Greenhouse/, "puzzle-consulting-services"),
    failuresDialog("failures-more", /Failed: see the failures of Get on Board/, "And 10 more."),
    failuresDialog("failures-lost", /Partial: see the failures of Lever/, "Jobs that could not be saved: 7"),
    failuresDialog("failures-not-recorded", /Partial: see the failures of Ashby/, "No details were recorded"),
    {
      name: "cooling-down",
      prepare: async (page: Page): Promise<void> => {
        await openConfirm(page);
        await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
        await expect(page.getByRole("dialog")).toHaveCount(0);
        await expect(page.getByRole("button", { name: "Get on Board: Available in 6 h" })).toBeVisible();
      },
    },
    {
      name: "error",
      prepare: async (page: Page): Promise<void> => {
        await openConfirm(page);
        await page.evaluate((key) => {
          window.localStorage.setItem(key, "1");
        }, FAIL_KEY);
        await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
        await expect(page.getByRole("alert")).toHaveText("The re-run could not start. Try again in a few minutes.");
      },
    },
  ],
};

export default row;

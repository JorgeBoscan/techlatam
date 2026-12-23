import { expect, type Locator, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../../helpers";
import { expectTileHeight } from "../lib/admin";
import { cssColor } from "../rows/connect";

// Interactions of "Companies and sources" (docs/design/checklists/AdminCompanies.md). The render draws the header, tiles,
// filters, table and the Job boards placeholder; the Add dialog, the row errors, the switches and the re-run and failure
// dialogs are built on top of it. The admin session is the stand-in's "admin" seed; `tl.e2eRerunFail` makes the next
// re-run a 503 and `tl.e2eCompaniesFail` the next company write.
const RERUN = "Re-run Get on Board";

async function open(page: Page, fail?: string, scenario?: string, sources?: string): Promise<void> {
  await page.addInitScript(
    ([role, key, value, scenarioKey, scenarioValue, sourcesKey, sourcesValue]) => {
      window.localStorage.setItem(role ?? "", "admin");
      if (value) window.localStorage.setItem(key ?? "", value);
      if (scenarioValue) window.sessionStorage.setItem(scenarioKey ?? "", scenarioValue);
      if (sourcesValue) window.sessionStorage.setItem(sourcesKey ?? "", sourcesValue);
    },
    [
      "tl.e2eRole",
      "tl.e2eCompaniesFail",
      fail ?? "",
      "tl.mockAdminCompanies",
      scenario ?? "",
      "tl.mockAdminSources",
      sources ?? "",
    ],
  );
  await page.goto("/en/admin/sources");
  await expect(page.getByRole("button", { name: RERUN })).toBeVisible();
}

const companies = (page: Page): Locator => page.getByRole("table", { name: "Companies" });
const boards = (page: Page): Locator => page.getByRole("table", { name: "Job boards" });
const rowOf = (page: Page, name: string): Locator => companies(page).getByRole("row").filter({ hasText: name });
const filterBar = (page: Page): Locator => page.getByRole("group", { name: "Filter companies by status" });
const names = (page: Page): Locator => companies(page).locator("tbody tr td:first-child");

test.describe("admin sources (Job boards card)", () => {
  test("Companies and sources is fourth in the admin menu (Usage is second) and the current page", async ({ page }) => {
    await open(page);
    const links = page.getByRole("navigation", { name: "Admin" }).getByRole("link");
    await expect(links.nth(3)).toHaveText("Companies and sources");
    await expect(links.nth(3)).toHaveAttribute("aria-current", "page");
  });

  test("Re-run opens the dialog; Escape closes it, nothing is sent and focus returns to the row's button", async ({
    page,
  }) => {
    await open(page);
    const button = page.getByRole("button", { name: RERUN });
    await button.click();
    await expect(page.getByRole("dialog", { name: "Re-run Get on Board?" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(button).toBeFocused();
    await expect(button).toHaveText("Re-run");
  });

  test("the dialog traps Tab", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: RERUN }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    for (let i = 0; i < 6; i++) {
      await page.keyboard.press("Tab");
      expect(await dialog.evaluate((el) => el.contains(document.activeElement))).toBe(true);
    }
  });

  test("confirming starts the wait: the row's button is disabled, says when it is free again and has focus", async ({
    page,
  }) => {
    await open(page);
    await page.getByRole("button", { name: RERUN }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    const waiting = boards(page).getByRole("button", { name: "Get on Board: Available in 6 h" });
    await expect(waiting).toHaveAttribute("aria-disabled", "true");
    await expect(waiting).toHaveText("Available in 6 h");
    await expect(waiting).toBeFocused();
  });

  test("a failed start keeps the dialog open with the error line", async ({ page }) => {
    await open(page);
    await page.evaluate(() => {
      window.localStorage.setItem("tl.e2eRerunFail", "1");
    });
    await page.getByRole("button", { name: RERUN }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Re-run", exact: true }).click();
    await expect(page.getByRole("alert")).toHaveText("The re-run could not start. Try again in a few minutes.");
    await expect(page.getByRole("dialog")).toBeVisible();
  });

  test("Tab reaches each row's button in the list's order, the cooling-down one included", async ({ page }) => {
    await open(page);
    await boards(page).getByRole("button", { name: "Ashby: Available in 4 h" }).focus();
    // v1-25: a Failed or Partial chip is a button too (it opens the failures), so it takes its own stop in its row.
    // v1-41: each source's switch comes first in its row; Re-run is the row's last stop.
    for (const [role, name] of [
      ["switch", "Turn Get on Board off"],
      ["button", /Failed: see the failures of Get on Board/],
      ["button", "Re-run Get on Board"],
      ["switch", "Turn Greenhouse off"],
      ["button", "Re-run Greenhouse"],
      ["switch", "Turn Lever off"],
      ["button", "Re-run Lever"],
    ] as const) {
      await page.keyboard.press("Tab");
      await expect(page.getByRole(role, { name })).toBeFocused();
    }
  });

  test("every button is at least 44 px high and the page does not scroll sideways", async ({ page }) => {
    await open(page);
    for (const button of await boards(page)
      .getByRole("button", { name: /Re-run|Available in/ })
      .all()) {
      const box = await button.boundingBox();
      expect(box?.height).toBeGreaterThanOrEqual(44);
    }
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth),
    ).toBe(true);
  });

  test("the Failed and Partial chips answer a tap 22 px above and below their centre (44 px, geometrically)", async ({
    page,
  }) => {
    await page.addInitScript(() => {
      window.localStorage.setItem("tl.e2eRole", "admin");
      window.sessionStorage.setItem("tl.mockAdminSources", "failures");
    });
    await page.goto("/en/admin/sources");
    const chips = page.getByRole("button", { name: /see the failures of/ });
    await expect(chips.first()).toBeVisible();
    await expectTouchTargets(page);
    for (const chip of await chips.all()) {
      // Centred, not just "in view": the phone's fixed tab bar covers the last row's chip at the page's end.
      await chip.evaluate((el) => {
        el.scrollIntoView({ block: "center" });
      });
      const box = await chip.boundingBox();
      if (!box) throw new Error("chip has no box");
      // The chip's ::after is the hit area: the page must hand a tap 21.9 px from the centre to the chip itself.
      for (const dy of [-21.9, 21.9]) {
        const hit = await chip.evaluate((el, point) => document.elementFromPoint(point.x, point.y) === el, {
          x: box.x + box.width / 2,
          y: box.y + box.height / 2 + dy,
        });
        expect(hit, `${await chip.innerText()} at ${String(dy)} px`).toBe(true);
      }
    }
  });
});

test.describe("admin companies", () => {
  test("the header has the render's labels, accent Add first and then Export, and the tiles and columns of the render", async ({
    page,
  }) => {
    await open(page);
    await expect(page.getByRole("heading", { level: 1, name: "Companies and sources" })).toBeVisible();
    const add = page.getByRole("button", { name: "+ Add company" });
    const exportButton = page.getByRole("button", { name: "Export to data repo" });
    const [a, e] = [await add.boundingBox(), await exportButton.boundingBox()];
    expect(a && e && a.x < e.x).toBe(true);
    await expect(page.getByText("Active companies")).toBeVisible();
    await expect(page.getByText("waiting for review")).toBeVisible();
    await expect(page.getByText("2+ runs in a row")).toBeVisible();
    // v1-58: below 641 px the Board column is hidden (its id sits under the name), so a phone has one column fewer.
    const phone = (page.viewportSize()?.width ?? 0) <= 640;
    await expect(companies(page).getByRole("columnheader")).toHaveText([
      "Company",
      "Source",
      ...(phone ? [] : ["Board"]),
      "Status",
      "Last OK",
      "LATAM / total jobs",
      "Action",
    ]);
  });

  test("the three tiles are 133.8 high on desktop and 117.8 on a phone, as the source's arithmetic gives", async ({
    page,
  }) => {
    await open(page);
    const phone = (page.viewportSize()?.width ?? 0) <= 640;
    const tiles = page.locator("[data-tile]");
    await expect(tiles).toHaveCount(3);
    for (const tile of await tiles.all()) await expectTileHeight(tile, phone ? 117.8 : 133.8);
    for (const tile of await tiles.all()) {
      expect((await tile.getByTestId("tile-value").boundingBox())?.height).toBe(36);
      expect((await tile.locator("span").first().boundingBox())?.height).toBe(15);
    }
  });

  test("each filter keeps its own rows, says which is pressed, and works from the keyboard", async ({ page }) => {
    await open(page);
    const total = await names(page).count();
    for (const [name, rows] of [
      ["Failing", 2],
      ["Discovered", 2],
      ["Disabled", 2],
      ["Active", 6],
    ] as const) {
      await filterBar(page).getByRole("button", { name }).click();
      await expect(filterBar(page).getByRole("button", { name })).toHaveAttribute("aria-pressed", "true");
      await expect(filterBar(page).getByRole("button", { pressed: true })).toHaveCount(1);
      await expect(names(page)).toHaveCount(rows);
    }
    await filterBar(page).getByRole("button", { name: "All" }).focus();
    await page.keyboard.press("Tab");
    await page.keyboard.press("Space");
    await expect(filterBar(page).getByRole("button", { name: "Active" })).toHaveAttribute("aria-pressed", "true");
    await filterBar(page).getByRole("button", { name: "All" }).press("Enter");
    await expect(names(page)).toHaveCount(total);
  });

  test("Add: opens on the name, a valid company lands in the list as pending and focus returns to the button", async ({
    page,
  }) => {
    await open(page);
    const trigger = page.getByRole("button", { name: "+ Add company" });
    await trigger.click();
    const dialog = page.getByRole("dialog", { name: "Add a company" });
    await expect(dialog.getByLabel(/Company name/)).toBeFocused();
    await expect(dialog.getByLabel(/^ATS/).getByRole("option")).toHaveText(["Greenhouse", "Lever", "Ashby", "Gem"]);
    await dialog.getByLabel(/Company name/).fill("Soylent");
    await dialog.getByLabel(/^ATS/).selectOption("lever");
    await dialog.getByLabel(/Board id/).fill("soylent");
    await dialog.getByRole("button", { name: "Add company" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(rowOf(page, "Soylent").first()).toContainText("Not in the data repo yet");
    await expect(trigger).toBeFocused();
  });

  test("Add: an empty form and a duplicate say what is wrong under the field; Escape closes and returns focus", async ({
    page,
  }) => {
    await open(page);
    const trigger = page.getByRole("button", { name: "+ Add company" });
    await trigger.click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name: "Add company" }).click();
    await expect(dialog.getByText("Enter the company's name.")).toBeVisible();
    await expect(dialog.getByLabel(/Company name/)).toBeFocused();
    await dialog.getByLabel(/Company name/).fill("Acme again");
    await dialog.getByLabel(/^ATS/).selectOption("greenhouse");
    await dialog.getByLabel(/Board id/).fill("acme-labs");
    await dialog.getByRole("button", { name: "Add company" }).click();
    await expect(dialog.getByText("This company is already in the list.")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(trigger).toBeFocused();
  });

  test("the Add dialog traps Tab", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "+ Add company" }).click();
    const dialog = page.getByRole("dialog");
    for (let i = 0; i < 9; i++) {
      await page.keyboard.press("Tab");
      expect(await dialog.evaluate((el) => el.contains(document.activeElement))).toBe(true);
    }
  });

  test("Activate and Disable change the row's status and read the list again", async ({ page }) => {
    await open(page);
    await rowOf(page, "Soylent Corp")
      .getByRole("button", { name: /^Activate/ })
      .click();
    await expect(rowOf(page, "Soylent Corp").getByText("Active", { exact: true })).toBeVisible();
    await rowOf(page, "Soylent Corp")
      .getByRole("button", { name: /^Disable/ })
      .click();
    await expect(rowOf(page, "Soylent Corp").getByText("Disabled", { exact: true })).toBeVisible();
  });

  test("Check says Checking… with its button blocked, then the company answers and shows its jobs", async ({
    page,
  }) => {
    test.setTimeout(30_000);
    await open(page);
    const globex = rowOf(page, "Globex");
    await globex.getByRole("button", { name: /^Check/ }).click();
    await expect(globex.getByText("Checking…").first()).toBeVisible();
    await expect(globex.getByRole("button", { name: /Globex Corporation: Checking…/ })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await expect(globex.getByText("Active", { exact: true })).toBeVisible({ timeout: 20_000 });
    await expect(globex.getByText("7 / 31")).toBeVisible();
  });

  test("a switch turns a source off and on, and its row says Disabled while it is off", async ({ page }) => {
    await open(page);
    await boards(page).getByRole("switch", { name: "Turn Lever off" }).click();
    const lever = boards(page).getByRole("row").filter({ hasText: "Lever" });
    await expect(lever.getByRole("switch", { name: "Turn Lever on" })).toHaveAttribute("aria-checked", "false");
    await expect(lever.getByText("Disabled", { exact: true })).toBeVisible();
    await expect(rowOf(page, "Globex").getByText("Disabled", { exact: true })).toBeVisible();
    await lever.getByRole("switch", { name: "Turn Lever on" }).click();
    await expect(lever.getByRole("switch", { name: "Turn Lever off" })).toHaveAttribute("aria-checked", "true");
  });

  test("Export downloads techlatam-pending-<date>.yaml", async ({ page }) => {
    await open(page);
    const [download] = await Promise.all([
      page.waitForEvent("download"),
      page.getByRole("button", { name: "Export to data repo" }).click(),
    ]);
    expect(download.suggestedFilename()).toMatch(/^techlatam-pending-\d{4}-\d{2}-\d{2}\.yaml$/);
  });

  test("a company the data repo holds twice says so under its name and offers no retry", async ({ page }) => {
    await open(page);
    await rowOf(page, "Twin Entry Inc")
      .getByRole("button", { name: /^Disable/ })
      .click();
    await expect(rowOf(page, "Twin Entry Inc").getByRole("alert")).toHaveText(
      "This company matches several entries; disable it in the data repo.",
    );
    await expect(rowOf(page, "Twin Entry Inc").getByRole("button")).toHaveCount(0);
  });

  test("a paused service shows the 503 on the row, and in the Add dialog", async ({ page }) => {
    await open(page, "paused");
    await rowOf(page, "Acme Labs")
      .getByRole("button", { name: /^Disable/ })
      .click();
    await expect(rowOf(page, "Acme Labs").getByRole("alert")).toContainText("could not be made");
    await page.getByRole("button", { name: "+ Add company" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByLabel(/Company name/).fill("Some site");
    await dialog.getByLabel(/Board id/).fill("some-site");
    await dialog.getByRole("button", { name: "Add company" }).click();
    await expect(dialog.getByRole("alert")).toContainText("could not be made");
  });

  test("touch targets, contrast and landmarks pass axe, and the page does not scroll sideways", async ({ page }) => {
    await open(page);
    await expectTouchTargets(page);
    await expectNoAccessibilityViolations(page);
    await expectNoHorizontalPageScroll(page);
    await page.getByRole("button", { name: "+ Add company" }).click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await expectNoAccessibilityViolations(page);
  });
});

test("a refused row action shows its sentence on screen, even when the table was scrolled to the Action button", async ({
  page,
}) => {
  await open(page);
  await rowOf(page, "Twin Entry Inc")
    .getByRole("button", { name: /^Disable/ })
    .click();
  const alert = rowOf(page, "Twin Entry Inc").getByRole("alert");
  await expect(alert).toBeVisible();
  const [box, view] = [await alert.boundingBox(), page.viewportSize()];
  expect(box && view && box.x >= 0 && box.x + box.width <= view.width).toBe(true);
});

/**
 * The 1440 viewport, with the browser's clock set (it keeps running, so the mock's timers work) to the time that once
 * made the table 1 px too wide: the stand-in's "Last OK" times are hours before now, and just after midnight they read
 * "Dec 20, 2026, 12:32 AM", the widest text the column gets (v1-57). Without the pin, whether the widest digits are
 * exercised depends on the hour the suite runs.
 */
async function at1440(page: Page): Promise<void> {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.clock.install({ time: new Date("2026-12-23T00:32:00") });
}

// The render's table (AdminCompanies.dc.html line 46) fits its card at 1440: nothing is clipped and nothing scrolls.
for (const scenario of [undefined, "checking", "cooldown"]) {
  test(`at 1440 every Action button is inside the card and every Last OK is one line (${scenario ?? "default"})`, async ({
    page,
  }) => {
    await at1440(page);
    await open(page, undefined, scenario);
    const card = await companies(page).locator("xpath=ancestor::div[contains(@class,'rounded')][1]").boundingBox();
    expect(card).not.toBeNull();
    const scroll = await companies(page).evaluate((t) => ({
      scrollWidth: t.parentElement?.scrollWidth ?? 0,
      clientWidth: t.parentElement?.clientWidth ?? 0,
    }));
    expect(scroll.scrollWidth, "the table does not scroll sideways").toBeLessThanOrEqual(scroll.clientWidth);
    for (const button of await companies(page).locator("tbody td:last-child button").all()) {
      const box = await button.boundingBox();
      expect((box?.x ?? 0) + (box?.width ?? 0), "Action button right edge").toBeLessThanOrEqual(
        (card?.x ?? 0) + (card?.width ?? 0),
      );
    }
    for (const cell of await companies(page).locator("tbody td:nth-child(5)").all()) {
      const lines = await cell.evaluate((el) => {
        const range = document.createRange();
        range.selectNodeContents(el);
        return new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
      });
      expect(lines, "Last OK lines").toBeLessThanOrEqual(1);
    }
  });
}

test("at 1440 a refused row action keeps the table inside its card", async ({ page }) => {
  await at1440(page);
  await open(page);
  await rowOf(page, "Twin Entry Inc")
    .getByRole("button", { name: /^Disable/ })
    .click();
  await expect(rowOf(page, "Twin Entry Inc").getByRole("alert")).toBeVisible();
  const scroll = await companies(page).evaluate((t) => ({
    scrollWidth: t.parentElement?.scrollWidth ?? 0,
    clientWidth: t.parentElement?.clientWidth ?? 0,
  }));
  expect(scroll.scrollWidth, "the table does not scroll sideways").toBeLessThanOrEqual(scroll.clientWidth);
});

// v1-42 FR-008: the states the 1440 design check only photographed (rows `check-dropped`, `boards-dropped` and
// `row-multi-match-activate`) are asserted, each with the table inside its card (AdminCompanies.md A3 and A5).
const fitsItsCard = async (table: Locator): Promise<void> => {
  const scroll = await table.evaluate((t) => ({
    scrollWidth: t.parentElement?.scrollWidth ?? 0,
    clientWidth: t.parentElement?.clientWidth ?? 0,
  }));
  expect(scroll.scrollWidth, "the table does not scroll sideways").toBeLessThanOrEqual(scroll.clientWidth);
};

test.describe("at 1440 the dropped and multi-match states", () => {
  test.beforeEach(async ({ page }) => {
    await at1440(page);
  });

  test("a check the queue dropped reads Not run with its line, and the row can be checked again", async ({ page }) => {
    await open(page, undefined, "dropped");
    const initech = rowOf(page, "Initech");
    await expect(initech.getByText("Not run", { exact: true })).toBeVisible();
    await expect(initech.getByText("The queued check was not picked up in time. Try again.")).toBeVisible();
    await expect(initech.getByText("Checking…")).toHaveCount(0);
    await expect(initech.getByRole("button", { name: /^Check/ })).not.toHaveAttribute("aria-disabled", "true");
    await fitsItsCard(companies(page));
  });

  test("the Not run chip is warning on warning-soft in the light and the dark theme", async ({ page }) => {
    await open(page, undefined, "dropped");
    const chip = rowOf(page, "Initech").getByText("Not run", { exact: true });
    for (const scheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      const soft = await cssColor(page, "--color-warning-soft");
      const warning = await cssColor(page, "--color-warning");
      await expect(chip, scheme).toHaveCSS("background-color", soft);
      await expect(chip, scheme).toHaveCSS("color", warning);
    }
  });

  test("a board whose run the queue dropped reads Dropped with its line and no live state", async ({ page }) => {
    await open(page, undefined, undefined, "dropped");
    const ashby = boards(page).getByRole("row").filter({ hasText: "Ashby" });
    await expect(ashby.getByText("Dropped", { exact: true })).toBeVisible();
    await expect(ashby.getByText("The queued run was not picked up in time. Try again.")).toBeVisible();
    await expect(ashby.getByText("Starting")).toHaveCount(0);
    await expect(ashby.getByText("Running")).toHaveCount(0);
    await expect(ashby.getByRole("switch", { name: "Turn Ashby off" })).toHaveAttribute("aria-checked", "true");
    await fitsItsCard(boards(page));
  });

  test("a company the data repo holds twice, on Activate, says so under its name and offers no retry", async ({
    page,
  }) => {
    await open(page, "multi_match");
    const soylent = rowOf(page, "Soylent Corp");
    await soylent.getByRole("button", { name: /^Activate/ }).click();
    await expect(soylent.getByRole("alert")).toHaveText(
      "This company matches several entries; activate it in the data repo.",
    );
    await expect(soylent.getByRole("button")).toHaveCount(0);
    await fitsItsCard(companies(page));
  });
});

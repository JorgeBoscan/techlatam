import { expect, type Page, test } from "@playwright/test";

import { expectTouchTargets } from "../../helpers";

// Interactions of the Sources tab (docs/design/checklists/AdminSources.md). No render draws it; the admin session is
// the stand-in's "admin" seed, and `tl.e2eRerunFail` makes the next re-run a 503.
const RERUN = "Re-run Get on Board";

async function open(page: Page): Promise<void> {
  await page.addInitScript((key: string) => {
    window.localStorage.setItem(key, "admin");
  }, "tl.e2eRole");
  await page.goto("/en/admin/sources");
  await expect(page.getByRole("button", { name: RERUN })).toBeVisible();
}

test.describe("admin sources", () => {
  test("Sources is third in the admin menu and the current page", async ({ page }) => {
    await open(page);
    const links = page.getByRole("navigation", { name: "Admin" }).getByRole("link");
    await expect(links.nth(2)).toHaveText("Sources");
    await expect(links.nth(2)).toHaveAttribute("aria-current", "page");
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
    const waiting = page.getByRole("button", { name: "Get on Board: Available in 6 h" });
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
    await page.getByRole("button", { name: "Ashby: Available in 4 h" }).focus();
    // v1-25: a Failed or Partial chip is a button too (it opens the failures), so it takes its own stop in its row.
    for (const name of [
      /Failed: see the failures of Get on Board/,
      "Re-run Get on Board",
      "Re-run Greenhouse",
      "Re-run Lever",
    ]) {
      await page.keyboard.press("Tab");
      await expect(page.getByRole("button", { name })).toBeFocused();
    }
  });

  test("every button is at least 44 px high and the page does not scroll sideways", async ({ page }) => {
    await open(page);
    for (const button of await page.getByRole("button", { name: /Re-run|Available in/ }).all()) {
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

import { expect, type Locator, type Page, test } from "@playwright/test";

import { expectNoHorizontalPageScroll, expectTouchTargets } from "../../helpers";
import { type AdminVariant, expectTileHeight, openAdmin } from "../lib/admin";
import { lowContrast } from "../lib/contrast";

// Measurements and interactions of docs/design/pages/Admin.dc.html on the built page, at 390 and 1440. The page's own
// interaction is the menu's "Overview" link; the header's menus are the shell's. The retry button, the chart legends and
// the states no render draws are built from the same tokens (docs/design/checklists/Admin.md).
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

async function css(target: Locator, ...props: string[]): Promise<Record<string, string>> {
  return target.evaluate((el, names) => {
    const style = getComputedStyle(el);
    return Object.fromEntries(names.map((name) => [name, style.getPropertyValue(name)]));
  }, props);
}

async function box(target: Locator): Promise<{ x: number; y: number; width: number; height: number }> {
  const b = await target.boundingBox();
  if (!b) throw new Error("no box");
  return b;
}

const card = (page: Page, label: string): Locator => page.locator("[data-tile]").filter({ hasText: label });

test.describe("admin: measurements", () => {
  test.beforeEach(async ({ page }) => {
    await openAdmin(page);
  });

  test("the page column: max 1200, padding 24 / 16 up to 640 px and 32 / 24 above, no horizontal scroll", async ({
    page,
  }) => {
    const column = page.locator("main > div").first();
    const style = await css(column, "padding-left", "padding-top", "max-width");
    expect(style["padding-left"]).toBe(isPhone(page) ? "16px" : "24px");
    expect(style["padding-top"]).toBe(isPhone(page) ? "24px" : "32px");
    expect(style["max-width"]).toBe("1200px");
    expect((await box(column)).x).toBe(isPhone(page) ? 0 : 120);
    await expectNoHorizontalPageScroll(page);
  });

  test("h1 'Overview': Space Grotesk 700, 32 px (30 on a phone), line 1.1, -0.02em", async ({ page }) => {
    const h1 = page.getByRole("heading", { level: 1, name: "Overview" });
    const style = await css(h1, "font-size", "font-weight", "line-height", "letter-spacing", "font-family");
    const size = isPhone(page) ? 30 : 32;
    expect(style["font-size"]).toBe(`${String(size)}px`);
    expect(style["font-weight"]).toBe("700");
    expect(Number.parseFloat(style["line-height"] ?? "0")).toBeCloseTo(size * 1.1, 1);
    expect(Number.parseFloat(style["letter-spacing"] ?? "0")).toBeCloseTo(-size * 0.02, 1);
    expect(style["font-family"]).toContain("spaceGrotesk");
  });

  test("tiles: radius 18, 1px border, padding 24 (16 on a phone); eyebrow 12 / 700 uppercase; value 28 / 700; note 13", async ({
    page,
  }) => {
    const tile = card(page, "Active users");
    const style = await css(tile, "border-radius", "border-top-width", "padding-left");
    expect(style["border-radius"]).toBe("18px");
    expect(style["border-top-width"]).toBe("1px");
    expect(style["padding-left"]).toBe(isPhone(page) ? "16px" : "24px");
    const eyebrow = await css(
      tile.getByText("Active users"),
      "font-size",
      "font-weight",
      "text-transform",
      "letter-spacing",
    );
    expect(eyebrow).toMatchObject({ "font-size": "12px", "font-weight": "700", "text-transform": "uppercase" });
    expect(Number.parseFloat(eyebrow["letter-spacing"] ?? "0")).toBeCloseTo(0.96, 1);
    const value = await css(tile.getByTestId("tile-value"), "font-size", "font-weight", "font-family");
    expect(value).toMatchObject({ "font-size": "28px", "font-weight": "700" });
    expect(value["font-family"]).toContain("spaceGrotesk");
    const note = await css(tile.getByText("cap 500"), "font-size", "line-height");
    expect(note["font-size"]).toBe("13px");
    expect(Number.parseFloat(note["line-height"] ?? "0")).toBeCloseTo(20.8, 1);
  });

  test("tile height follows the source: 117.8 on a phone, 169.6 on desktop (a 2-line eyebrow row), value box 36, eyebrow line 15", async ({
    page,
  }) => {
    const tiles = page.locator("[data-tile]");
    expect(await tiles.count()).toBeGreaterThan(0);
    for (const tile of await tiles.all()) await expectTileHeight(tile, isPhone(page) ? 117.8 : 169.6);
    expect((await box(card(page, "Active users").getByTestId("tile-value"))).height).toBe(36);
    expect((await box(card(page, "Active users").getByText("Active users"))).height).toBe(15);
  });

  test("the first row of tiles has a 12 px gap and four tiles on desktop; the last row 16", async ({ page }) => {
    const first = await box(card(page, "AWS spend this month"));
    const second = await box(card(page, "AI budget"));
    const last = await box(card(page, "Parse unknowns"));
    const lastNext = await box(card(page, "Unresolved locations"));
    if (isPhone(page)) {
      expect(second.y - (first.y + first.height)).toBe(12); // stacked
      expect(lastNext.y - (last.y + last.height)).toBe(16);
    } else {
      expect(second.x - (first.x + first.width)).toBeCloseTo(12, 0);
      expect(second.y).toBe(first.y);
      expect(lastNext.x - (last.x + last.width)).toBeCloseTo(16, 0);
      const active = await box(card(page, "Active users"));
      const weekly = await box(card(page, "Weekly active"));
      expect(active.y).toBe(first.y);
      expect(weekly.y).toBe(first.y); // four across
    }
  });

  test("the two charts: 200 px boxes, side by side on desktop and stacked on a phone", async ({ page }) => {
    const cost = page.getByRole("img", { name: /AI cost per day/ });
    const usage = page.getByRole("img", { name: /Calls and runs per day/ });
    expect((await box(cost)).height).toBe(200);
    expect((await box(usage)).height).toBe(200);
    expect((await css(cost, "border-radius"))["border-radius"]).toBe("12px");
    if (isPhone(page)) expect((await box(usage)).y).toBeGreaterThan((await box(cost)).y + 200);
    else expect((await box(usage)).y).toBe((await box(cost)).y);
  });

  test("the usage chart names tailorings and shows them at 0", async ({ page }) => {
    await expect(page.getByText("Tailorings · peak 0")).toBeVisible();
  });

  test("the ingestion table: header 13 px muted, cells 14 px, chips 12 px pills; scrolls inside its card, never the page", async ({
    page,
  }) => {
    const table = page.getByRole("table");
    await expect(table.getByRole("row")).toHaveCount(7);
    expect((await css(table.getByRole("columnheader", { name: "Source" }), "font-size"))["font-size"]).toBe("13px");
    expect((await css(table.getByRole("cell", { name: "Greenhouse" }), "font-size"))["font-size"]).toBe("14px");
    const chip = await css(table.getByText("OK").first(), "border-radius", "font-size", "font-weight");
    expect(chip).toMatchObject({ "font-size": "12px", "font-weight": "500" });
    await expectNoHorizontalPageScroll(page);
  });

  test("v0-40 states: Running, Not reached and the skip marker read as the checklist says (6.9)", async ({ page }) => {
    const table = page.getByRole("table");
    const running = table.getByText("Running", { exact: true });
    const notReached = table.getByText("Not reached", { exact: true });
    await expect(running).toHaveCount(1);
    await expect(notReached).toHaveCount(1);
    await expect(table.getByText("Skipped, done earlier today")).toHaveCount(1);
    expect((await css(running, "font-weight"))["font-weight"]).toBe("600");
    expect((await css(notReached, "font-weight"))["font-weight"]).toBe("600");
    // v0-40: an unfinished source past the run's time limit is "Interrupted", in the Failed chip's style.
    const interrupted = table.getByText("Interrupted", { exact: true });
    await expect(interrupted).toHaveCount(1);
    expect((await css(interrupted, "font-weight"))["font-weight"]).toBe("600");
    await expect(table.getByRole("row", { name: /Remote OK/ }).getByText("Running")).toHaveCount(0);
    // The running source is never shown as OK: its row has no "OK" chip.
    await expect(table.getByRole("row", { name: /Ashby/ }).getByText("OK", { exact: true })).toHaveCount(0);
  });

  test("the menu lists 'Overview', 'Usage', 'Users and waitlist', 'Companies and sources', 'Job reports' and 'Service reviews' (the pages that are built; Usage second, maintainer 2026-12-20), and 'Overview' is the current page", async ({
    page,
  }) => {
    const nav = page.getByRole("navigation", { name: "Admin" });
    await expect(nav.getByRole("link")).toHaveText([
      "Overview",
      "Usage",
      "Users and waitlist",
      "Companies and sources",
      "Job reports",
      "Service reviews",
    ]);
    const link = nav.getByRole("link", { name: "Overview" });
    await expect(link).toHaveAttribute("aria-current", "page");
    await expect(link).toHaveAttribute("href", "/en/admin");
    expect((await box(link)).height).toBeGreaterThanOrEqual(44);
    expect((await css(link, "background-color"))["background-color"]).not.toBe("rgba(0, 0, 0, 0)");
  });

  test("the menu stacks above the page on a phone and sits to its left on desktop", async ({ page }) => {
    const nav = await box(page.getByRole("navigation", { name: "Admin" }));
    const h1 = await box(page.getByRole("heading", { level: 1 }));
    if (isPhone(page)) expect(h1.y).toBeGreaterThan(nav.y + nav.height - 1);
    else expect(h1.x).toBeGreaterThan(nav.x + nav.width);
  });
});

test.describe("admin: keyboard, touch and contrast", () => {
  test("keyboard order inside the page: 'Overview', 'Usage', 'Users and waitlist', 'Companies and sources', 'Job reports', then 'Service reviews'", async ({
    page,
  }) => {
    await openAdmin(page);
    const stops = await page
      .getByRole("main")
      .evaluate((main) =>
        [...main.querySelectorAll<HTMLElement>("a[href], button, input, select, textarea, [tabindex]")]
          .filter((el) => el.tabIndex >= 0)
          .map((el) => el.textContent.trim()),
      );
    // v1-25: the Partial chip of Get on Board is a button now (it opens the failures), after the menu.
    // v1-71: the header row's "Refresh configuration" button comes between the menu and the table.
    expect(stops).toStrictEqual([
      "Overview",
      "Usage",
      "Users and waitlist",
      "Companies and sources",
      "Job reports",
      "Service reviews",
      "Refresh configuration",
      "Partial",
    ]);
  });

  test("keyboard order in the error state: 'Overview', 'Usage', 'Users and waitlist', 'Companies and sources', 'Job reports', 'Service reviews', then 'Try again'", async ({
    page,
  }) => {
    await openAdmin(page, "error");
    await page.getByRole("link", { name: "Overview" }).focus();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "Usage" })).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "Users and waitlist" })).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(
      page.getByRole("navigation", { name: "Admin" }).getByRole("link", { name: "Companies and sources" }),
    ).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "Job reports" })).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "Service reviews" })).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("button", { name: "Try again" })).toBeFocused();
  });

  for (const [name, variant] of [
    ["loaded", undefined],
    ["empty", "empty"],
    ["noAws", "no-aws"],
    ["paused", "paused"],
    ["error", "error"],
  ] as [string, AdminVariant | undefined][]) {
    for (const scheme of ["light", "dark"] as const) {
      test(`${name}, ${scheme}: contrast meets AA, touch targets are 44 px, no horizontal scroll`, async ({ page }) => {
        await page.emulateMedia({ colorScheme: scheme });
        await openAdmin(page, variant);
        expect(await lowContrast(page, "main")).toEqual([]);
        await expectTouchTargets(page);
        await expectNoHorizontalPageScroll(page);
      });
    }
  }
});

test.describe("admin: states and the menu entry", () => {
  test("paused: the status line says so, in the warning colours", async ({ page }) => {
    await openAdmin(page, "paused");
    await expect(page.getByText("Service status: paused · kill switch at US$10")).toBeVisible();
  });

  test("AWS spend not available: the tile shows no amount", async ({ page }) => {
    await openAdmin(page, "no-aws");
    const aws = card(page, "AWS spend this month");
    await expect(aws.getByTestId("tile-value")).toHaveText("—");
    await expect(aws).toContainText("Not available");
  });

  test("error: 'Try again' loads the page", async ({ page }) => {
    await openAdmin(page, "error");
    await expect(page.getByText("We couldn't load the overview")).toBeVisible();
    await page.evaluate(() => {
      window.sessionStorage.removeItem("tl.mockAdminMetrics");
    });
    await page.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByText(/jobs open/)).toBeVisible();
  });

  test("the account menu's Admin item opens the overview (menu on desktop, drawer on a phone)", async ({ page }) => {
    await openAdmin(page);
    await page.goto("/en/settings");
    if (isPhone(page)) await page.getByRole("button", { name: "Open menu" }).first().click();
    else await page.getByRole("button", { name: /Account menu/ }).click();
    await page
      .getByRole("link", { name: "Admin (admins only)" })
      .or(page.getByRole("menuitem", { name: "Admin (admins only)" }))
      .first()
      .click();
    await expect(page).toHaveURL(/\/en\/admin$/);
    await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
  });

  test("a user session sees no Admin item and the not-found page at /en/admin", async ({ page }) => {
    await page.goto("/en/settings");
    if (isPhone(page)) await page.getByRole("button", { name: "Open menu" }).first().click();
    else await page.getByRole("button", { name: /Account menu/ }).click();
    await expect(page.getByText("Settings", { exact: true }).first()).toBeVisible();
    await expect(page.getByText("Admin (admins only)")).toHaveCount(0);
    await page.goto("/en/admin");
    await expect(page.getByRole("heading", { name: "This page does not exist" })).toBeVisible();
    await expect(page.getByText(/jobs open/)).toHaveCount(0);
  });
});

// v1-39: the pause cause and "Resume service" (no render draws them; built from the burst notice's warning tokens and
// the page secondary button, docs/design/checklists/Admin.md).
test.describe("Pause cause and Resume service", () => {
  async function openTripped(page: Page): Promise<void> {
    await openAdmin(page); // the admin role, stored for the reload below
    await page.evaluate(() => {
      window.localStorage.setItem("tl.e2eCeilingTrip", "1");
    });
    await page.reload();
    await expect(page.getByTestId("pause-cause")).toBeVisible();
  }

  test("a cost-ceiling trip says where it tripped and Resume service brings the service back", async ({ page }) => {
    await openTripped(page);
    const cause = page.getByTestId("pause-cause");
    await expect(cause).toContainText("Paused at the cost ceiling: US$10.40 of US$10, Dec 6, 2026, 09:30 UTC");
    await expect(page.getByText("Service status: paused")).toBeVisible();
    await expectNoHorizontalPageScroll(page);
    const button = cause.getByRole("button", { name: "Resume service" });
    expect(await css(button, "border-top-left-radius", "font-size", "font-weight")).toEqual({
      "border-top-left-radius": "8px",
      "font-size": "14px",
      "font-weight": "600",
    });
    expect((await box(button)).height).toBeGreaterThanOrEqual(44);
    await button.click();
    await expect(page.getByTestId("pause-cause")).toHaveCount(0);
    await expect(page.getByText("Service status: running")).toBeVisible();
  });

  test("both causes: the ceiling line with Resume service, and the line saying the service is also paused by configuration", async ({
    page,
  }) => {
    await openAdmin(page);
    await page.evaluate(() => {
      window.localStorage.setItem("tl.e2eCeilingTrip", "both");
    });
    await page.reload();
    const cause = page.getByTestId("pause-cause");
    await expect(cause).toContainText("Paused at the cost ceiling: US$10.40 of US$10, Dec 6, 2026, 09:30 UTC");
    await expect(cause).toContainText(
      "Also paused by configuration: resuming the trip alone will not restart the service.",
    );
    await expectNoHorizontalPageScroll(page);
    await cause.getByRole("button", { name: "Resume service" }).click();
    await expect(page.getByTestId("pause-cause")).toHaveText(
      "Paused by configuration. Refresh configuration clears it once the data repository says paused: false.",
    );
    await expect(page.getByText("Service status: paused")).toBeVisible();
  });

  test("a manual pause says so and has no button", async ({ page }) => {
    await openAdmin(page, "paused");
    await expect(page.getByTestId("pause-cause")).toHaveText(
      "Paused by configuration. Refresh configuration clears it once the data repository says paused: false.",
    );
    await expect(page.getByRole("button", { name: "Resume service" })).toHaveCount(0);
  });

  test("a running service shows no cause and no button", async ({ page }) => {
    await openAdmin(page);
    await expect(page.getByTestId("pause-cause")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Resume service" })).toHaveCount(0);
  });

  for (const scheme of ["light", "dark"] as const) {
    test(`the cause line meets AA in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await openTripped(page);
      expect(await lowContrast(page, '[data-testid="pause-cause"]')).toEqual([]);
    });
  }
});

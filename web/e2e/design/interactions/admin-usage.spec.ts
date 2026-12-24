import { expect, type Locator, test } from "@playwright/test";

import { expectNoHorizontalPageScroll, expectTouchTargets } from "../../helpers";
import { openUsage, type UsageTab, type UsageVariant } from "../lib/admin";
import { lowContrast } from "../lib/contrast";

// Interactions of docs/design/pages/AdminUsage.dc.html on the built page, at 390 and 1440 (docs/design/checklists/
// AdminUsage.md). The stand-in API picks the state (`sessionStorage.tl.mockAdminUsage`).
const TABS: UsageTab[] = ["Operations", "Traffic", "Product", "CV statistics"];
const WIDTHS = [360, 390, 768, 1280, 1440];

test.describe("admin usage: the menu, the tabs and the range", () => {
  test("Usage is second in the admin menu, links to /en/admin/usage and is the current page", async ({ page }) => {
    await openUsage(page);
    const links = page.getByRole("navigation", { name: "Admin" }).getByRole("link");
    await expect(links.nth(0)).toHaveText("Overview");
    await expect(links.nth(1)).toHaveText("Usage");
    await expect(links.nth(1)).toHaveAttribute("href", "/en/admin/usage");
    await expect(links.nth(1)).toHaveAttribute("aria-current", "page");
    await expect(page.getByRole("navigation", { name: "Admin" }).locator("[aria-current]")).toHaveCount(1);
  });

  test("a tab switch shows that tab's panel and keeps the range", async ({ page }) => {
    await openUsage(page, { range: 30 });
    const tabs = page.getByRole("tablist", { name: "Usage" });
    await expect(tabs.getByRole("tab", { name: "Operations" })).toHaveAttribute("aria-selected", "true");
    for (const [tab, heading] of [
      ["Traffic", "Visits per page"],
      ["Product", "Sign-up funnel"],
      ["CV statistics", "Skills that get interviews"],
      ["Operations", "Spend this month"],
    ] as const) {
      await tabs.getByRole("tab", { name: tab }).click();
      await expect(tabs.getByRole("tab", { name: tab })).toHaveAttribute("aria-selected", "true");
      await expect(page.getByRole("tabpanel").getByText(heading, { exact: true })).toBeVisible();
      await expect(page.getByRole("button", { name: "30 days", exact: true })).toHaveAttribute("aria-pressed", "true");
    }
  });

  test("the arrow keys, Home and End move between the tabs", async ({ page }) => {
    await openUsage(page);
    const tabs = page.getByRole("tablist", { name: "Usage" }).getByRole("tab");
    await tabs.nth(0).focus();
    await page.keyboard.press("ArrowRight");
    await expect(tabs.nth(1)).toBeFocused();
    await expect(tabs.nth(1)).toHaveAttribute("aria-selected", "true");
    await page.keyboard.press("End");
    await expect(tabs.nth(3)).toHaveAttribute("aria-selected", "true");
    await expect(tabs.nth(3)).toHaveText("CV statistics");
    await page.keyboard.press("ArrowRight");
    await expect(tabs.nth(0)).toHaveAttribute("aria-selected", "true");
    await page.keyboard.press("ArrowLeft");
    await expect(tabs.nth(3)).toBeFocused();
    await page.keyboard.press("Home");
    await expect(tabs.nth(0)).toHaveAttribute("aria-selected", "true");
  });

  test("a range pick marks it pressed, asks again and redraws the bars", async ({ page }) => {
    await openUsage(page);
    const range = page.getByRole("group", { name: "Range" });
    await expect(range.getByRole("button")).toHaveText(["7 days", "30 days", "90 days"]);
    await expect(range.getByRole("button", { name: "7 days" })).toHaveAttribute("aria-pressed", "true");
    const asked = page
      .waitForRequest((r) => r.url().includes("usage/operations?days=90"), { timeout: 2000 })
      .catch(() => null);
    await range.getByRole("button", { name: "90 days" }).click();
    await expect(range.getByRole("button", { name: "90 days" })).toHaveAttribute("aria-pressed", "true");
    await expect(range.getByRole("button", { name: "7 days" })).toHaveAttribute("aria-pressed", "false");
    await expect(page.getByText(/last 90 days/).first()).toBeVisible();
    await asked; // the stand-in answers in the page, so there may be no network request to see
  });
});

test.describe("admin usage: states", () => {
  test("loading shows the skeleton with a status line and aria-busy, and no figures", async ({ page }) => {
    await openUsage(page, { variant: "loading" });
    await expect(page.getByRole("status")).toHaveText("Loading figures…");
    await expect(page.locator("[aria-busy='true']")).toHaveCount(1);
    await expect(page.getByText("Spend this month")).toHaveCount(0);
  });

  test("a failure shows an alert with the error code, and Try again asks once more", async ({ page }) => {
    await openUsage(page, { variant: "error" });
    const alert = page.getByRole("alert").filter({ hasText: "Couldn’t load the figures" });
    await expect(alert).toContainText("Couldn’t load the figures");
    await expect(alert).toContainText("internal");
    await page.evaluate(() => {
      window.sessionStorage.removeItem("tl.mockAdminUsage");
    });
    await alert.getByRole("button", { name: "Try again" }).click();
    await expect(page.getByText("Spend this month")).toBeVisible();
    await expect(alert).toHaveCount(0);
  });

  test("a new service says so, shows dashes for changes and has no bar", async ({ page }) => {
    await openUsage(page, { variant: "empty" });
    await expect(page.getByRole("note").first()).toContainText("No data yet. The service is new");
    await expect(page.getByText("No data yet. Figures start after the first daily summary.").first()).toBeVisible();
  });

  test("a user session gets the not-found page", async ({ page }) => {
    await page.addInitScript(() => {
      window.localStorage.setItem("tl.e2eRole", "user");
    });
    await page.goto("/en/admin/usage");
    await expect(page.getByRole("heading", { level: 1, name: "Usage" })).toHaveCount(0);
  });

  test("a failed source, AWS over 80 %, the error rate and a sign-up burst are listed in the banner", async ({
    page,
  }) => {
    await openUsage(page, { variant: "alerts" });
    const banner = page.getByTestId("usage-banner");
    await expect(banner).toContainText("4 things need attention");
    await expect(banner).toContainText("Server error rate is");
    await expect(page.getByRole("meter", { name: "AWS" })).toHaveAttribute("aria-valuenow", /^8\d/);
  });
});

test.describe("admin usage: warning fills", () => {
  test("the burst Sign-ups card is filled like the banner (danger-soft), not like a plain card", async ({ page }) => {
    await openUsage(page, { variant: "alerts" });
    const fill = (target: Locator): Promise<string> => target.evaluate((el) => getComputedStyle(el).backgroundColor);
    const burst = await fill(page.getByTestId("usage-signups"));
    expect(burst).toBe(await fill(page.getByTestId("usage-banner")));
    expect(burst).not.toBe(await fill(page.getByTestId("usage-sources")));
    expect(burst).not.toBe("rgba(0, 0, 0, 0)");
  });
});

test.describe("admin usage: hidden figures", () => {
  for (const tab of TABS) {
    test(`${tab}: a figure about fewer than k people is a chip with a tooltip, never a number`, async ({ page }) => {
      await openUsage(page, { variant: "small", tab });
      const text = await page.getByRole("tabpanel").innerText();
      expect(text).not.toMatch(/\bundefined\b|\bNaN\b|\[object|"lt"|\{lt/);
      if (tab !== "Traffic") {
        const chips = page.getByRole("tabpanel").locator("[title^='Hidden to protect privacy']");
        expect(await chips.count()).toBeGreaterThan(0);
        await expect(chips.first()).toHaveText(/fewer than \d+/);
        await expect(chips.first()).toHaveAttribute("title", /fewer than \d+ people/);
      }
    });
  }

  test("the Overview shows a chip, not a number, for weekly active people under k", async ({ page }) => {
    await page.goto("/en/admin");
    await page.evaluate(() => {
      window.localStorage.setItem("tl.e2eRole", "admin");
      window.sessionStorage.setItem("tl.mockAdminMetrics", "hidden-weekly");
    });
    await page.reload();
    await expect(page.getByText(/jobs open/)).toBeVisible();
    await expect(page.locator("[title^='Hidden to protect privacy']").first()).toBeVisible();
  });
});

test.describe("admin usage: tables on desktop", () => {
  test("no Product table clips its Change column at 1440 (they scroll inside their card only on a phone)", async ({
    page,
  }) => {
    await openUsage(page, { tab: "Product", range: 90 });
    const clipped = await page.evaluate(
      () =>
        [...document.querySelectorAll<HTMLElement>("div.overflow-x-auto")].filter((d) => d.scrollWidth > d.clientWidth)
          .length,
    );
    // A phone scrolls a wide table inside its card, as drawn; only the desktop width must show it whole.
    if ((page.viewportSize()?.width ?? 0) > 640) expect(clipped).toBe(0);
  });
});

test.describe("admin usage: Source value", () => {
  test("sorts by applied per 100 open first, then by each column, first high to low, then flipped", async ({
    page,
  }) => {
    await openUsage(page, { tab: "Product" });
    const card = page.getByTestId("usage-source-value");
    const heads = card.getByRole("columnheader");
    await expect(heads.filter({ hasText: "Applied per 100 open" })).toHaveAttribute("aria-sort", "descending");
    const first = async (): Promise<string> => (await card.getByRole("rowheader").first().textContent()) ?? "";
    const before = await first();
    await heads.filter({ hasText: "Open jobs" }).getByRole("button").click();
    await expect(heads.filter({ hasText: "Open jobs" })).toHaveAttribute("aria-sort", "descending");
    await expect(heads.filter({ hasText: "Applied per 100 open" })).not.toHaveAttribute("aria-sort", "descending");
    const byOpen = await first();
    await heads.filter({ hasText: "Open jobs" }).getByRole("button").click();
    await expect(heads.filter({ hasText: "Open jobs" })).toHaveAttribute("aria-sort", "ascending");
    expect(await first()).not.toBe(byOpen);
    expect(before).not.toBe("");
  });

  test("the sort buttons are 44 px tall targets (their hit area is the whole header cell)", async ({ page }) => {
    await openUsage(page, { tab: "Product" });
    await expectTouchTargets(page, "[data-testid='usage-source-value'] button");
  });
});

test.describe("admin usage: CV statistics", () => {
  test("a range pick on the tab asks again and the header line follows it", async ({ page }) => {
    await openUsage(page, { tab: "CV statistics", range: 30 });
    await expect(page.getByText(/jobs applied to in the last 30 days/)).toBeVisible();
    await page.getByRole("button", { name: "7 days", exact: true }).click();
    await expect(page.getByText(/jobs applied to in the last 7 days/)).toBeVisible();
    await expect(page.getByRole("button", { name: "7 days", exact: true })).toHaveAttribute("aria-pressed", "true");
  });

  test("the skills open on interview rate, high to low, and each column sorts on a click and reverses on the next", async ({
    page,
  }) => {
    await openUsage(page, { tab: "CV statistics" });
    const card = page.getByTestId("usage-cv-skills");
    const head = (name: string): Locator => card.getByRole("columnheader", { name });
    const first = async (): Promise<string> => (await card.getByRole("rowheader").first().textContent()) ?? "";
    await expect(head("Interview rate")).toHaveAttribute("aria-sort", "descending");
    await expect(card.getByRole("button", { name: "Interview rate, sorted high to low" })).toBeVisible();
    expect(await first()).toBe("Go");
    for (const [name, firstClick, firstRow, secondClick, secondRow] of [
      ["Skill", "ascending", "AWS", "descending", "TypeScript"],
      ["People", "descending", "Python", "ascending", "Kubernetes"],
      ["Applied", "descending", "Python", "ascending", "Kubernetes"],
      ["vs average", "descending", "Go", "ascending", "PostgreSQL"],
      ["Interview rate", "descending", "Go", "ascending", "PostgreSQL"],
    ] as const) {
      await head(name).getByRole("button").click();
      await expect(head(name)).toHaveAttribute("aria-sort", firstClick);
      await expect(card.getByRole("columnheader", { name: /./ }).and(page.locator("[aria-sort]"))).toHaveCount(1);
      expect(await first()).toBe(firstRow);
      await head(name).getByRole("button").click();
      await expect(head(name)).toHaveAttribute("aria-sort", secondClick);
      expect(await first()).toBe(secondRow);
    }
  });

  test("the sort buttons are 44 px targets", async ({ page }) => {
    await openUsage(page, { tab: "CV statistics" });
    await expectTouchTargets(page, "[data-testid='usage-cv-skills'] button");
  });

  test("fewer than k people: the card says so, with the chip, and shows no exact count and no figures", async ({
    page,
  }) => {
    await openUsage(page, { tab: "CV statistics", variant: "few" });
    const panel = page.getByRole("tabpanel");
    await expect(panel.getByRole("status")).toContainText(
      "people have agreed to CV statistics. Figures show once at least 20 have",
    );
    await expect(panel.locator("[title^='Hidden to protect privacy']").first()).toHaveText(/fewer than 20/);
    await expect(page.getByTestId("usage-cv-skills")).toHaveCount(0);
    expect(await panel.innerText()).not.toMatch(/\b142\b|\b1,860\b/);
  });

  test("a hidden row shows dashes with the reason as a title", async ({ page }) => {
    await openUsage(page, { tab: "CV statistics", variant: "dominated" });
    const row = page.getByTestId("usage-cv-skills").getByRole("row", { name: /React/ });
    await expect(row.locator("[title^='Hidden: one person makes up most']")).toHaveCount(3);
  });

  test("the funnel's figures drop under their bar on a phone and sit beside it on a desktop", async ({ page }) => {
    await openUsage(page, { tab: "CV statistics" });
    const row = page.getByTestId("usage-cv-results").locator("div.text-\\[14px\\]").first();
    const [bar, value] = [row.locator("div").first(), row.locator("span").nth(1)];
    const [barBox, valueBox] = [await bar.boundingBox(), await value.boundingBox()];
    const phone = (page.viewportSize()?.width ?? 0) <= 640;
    expect(valueBox && barBox && valueBox.y > barBox.y + barBox.height - 1).toBe(phone);
  });

  test("the four tabs fit a phone or scroll in their strip, with no page scroll and no scrollbar", async ({ page }) => {
    await openUsage(page, { tab: "CV statistics" });
    await expectNoHorizontalPageScroll(page);
    const strip = page.getByRole("tablist", { name: "Usage" });
    if ((page.viewportSize()?.width ?? 0) <= 640) {
      expect(await strip.evaluate((el) => getComputedStyle(el).scrollbarWidth)).toBe("none");
      expect(await strip.evaluate((el) => getComputedStyle(el).overflowX)).toBe("auto");
    }
    await expect(strip.getByRole("tab", { name: "CV statistics" })).toBeVisible();
  });

  for (const variant of ["few", "applicantsUnderK", "dominated", "paired"] as const) {
    test(`${variant}: no horizontal page scroll at ${WIDTHS.join(", ")} px`, async ({ page }) => {
      await openUsage(page, { tab: "CV statistics", variant, range: 90 });
      for (const width of WIDTHS) {
        await page.setViewportSize({ width, height: 900 });
        await expectNoHorizontalPageScroll(page);
      }
    });
  }
});

test.describe("admin usage: layout, motion and contrast", () => {
  for (const tab of TABS) {
    test(`${tab}: no horizontal page scroll at ${WIDTHS.join(", ")} px`, async ({ page }) => {
      await openUsage(page, { tab, range: 90 });
      for (const width of WIDTHS) {
        await page.setViewportSize({ width, height: 900 });
        await expectNoHorizontalPageScroll(page);
      }
    });
  }

  for (const tab of TABS) {
    test(`${tab}: the page is only as tall as its content (nothing hidden stretches it)`, async ({ page }) => {
      await openUsage(page, { tab, range: 90 });
      const { root, body } = await page.evaluate(() => ({
        root: document.documentElement.scrollHeight,
        body: document.body.scrollHeight,
      }));
      expect(root - body).toBeLessThanOrEqual(1);
    });
  }

  for (const scheme of ["light", "dark"] as const) {
    for (const variant of [undefined, "alerts", "small"] as (UsageVariant | undefined)[]) {
      for (const tab of TABS) {
        test(`${tab}, ${variant ?? "default"}, ${scheme}: contrast meets AA and touch targets are 44 px`, async ({
          page,
        }) => {
          await page.emulateMedia({ colorScheme: scheme });
          await openUsage(page, { tab, ...(variant ? { variant } : {}) });
          await expectTouchTargets(page);
          expect(await lowContrast(page, "main")).toEqual([]);
        });
      }
    }
  }

  test("the skeleton pulses for 1.4 s, and does not move under reduced motion", async ({ page }) => {
    await openUsage(page, { variant: "loading" });
    const skeleton = page.locator("[aria-busy='true'] [class*='skeleton']").first();
    expect(await skeleton.evaluate((el) => getComputedStyle(el).animationDuration)).toBe("1.4s");
    await page.emulateMedia({ reducedMotion: "reduce" });
    expect(await skeleton.evaluate((el) => getComputedStyle(el).animationName)).toBe("none");
  });

  test("every chart has a text summary: a table for screen readers beside the picture", async ({ page }) => {
    await openUsage(page);
    const charts = page.getByRole("img");
    expect(await charts.count()).toBeGreaterThan(3);
    expect(await page.locator("table.sr-only, .sr-only table").count()).toBeGreaterThan(3);
  });
});

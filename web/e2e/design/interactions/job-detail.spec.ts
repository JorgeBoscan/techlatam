import { expect, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";
import { JOB_ROUTE } from "../rows/job-detail";

// Interactions of docs/design/pages/JobDetail.dc.html on the built job detail page.
const isPhone = (width: number | undefined): boolean => (width ?? 0) <= 640;

test.beforeEach(async ({ page }) => {
  await page.goto(JOB_ROUTE);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
});

test('"Back to Today" goes to Today', async ({ page }) => {
  const name = isPhone(page.viewportSize()?.width) ? "Today" : "Back to Today";
  // The header and the tab bar also hold "Today" links: the back link is the one inside the page's own content.
  await page.locator("#main-content").getByRole("link", { name, exact: true }).click();
  await expect(page).toHaveURL(/\/en\/today\/?$/);
});

test("a status change persists in the stand-in API", async ({ page }) => {
  const status = page.getByRole("combobox", { name: "Status" });
  await status.selectOption("applied");
  await expect(status).toHaveValue("applied");
  await page.reload();
  await expect(page.getByRole("combobox", { name: "Status" })).toHaveValue("applied");
});

test("Open posting opens the posting in a new tab and never leaks the opener", async ({ page, context }) => {
  await context.route("https://example.org/**", (route) =>
    route.fulfill({ body: "posting", contentType: "text/html" }),
  );
  const link = page.getByRole("link", { name: "Open posting", exact: true });
  await expect(link).toHaveAttribute("target", "_blank");
  await expect(link).toHaveAttribute("rel", "noopener noreferrer");
  const popup = context.waitForEvent("page");
  await link.click();
  expect((await popup).url()).toBe("https://example.org/jobs/9");
});

test("Mark as applied in the Apply kit sets the status", async ({ page }) => {
  const kitButton = page.getByRole("button", { name: "Mark as applied" });
  if (isPhone(page.viewportSize()?.width)) await page.getByText("Apply kit", { exact: true }).click();
  await kitButton.click();
  await expect(kitButton).toBeDisabled();
  await page.reload();
  await expect(page.getByRole("combobox", { name: "Status" })).toHaveValue("applied");
});

test("the Score breakdown accordion opens and closes (phone)", async ({ page }) => {
  skipWhen(!isPhone(page.viewportSize()?.width), "the accordions are the phone's");
  const breakdown = page.locator("details", { hasText: "Score breakdown" });
  await expect(breakdown).toHaveJSProperty("open", true);
  await breakdown.getByText("Score breakdown", { exact: true }).click();
  await expect(breakdown).toHaveJSProperty("open", false);
  await breakdown.getByText("Score breakdown", { exact: true }).click();
  await expect(breakdown).toHaveJSProperty("open", true);
});

test("Save on the phone's bar saves the job (phone)", async ({ page }) => {
  skipWhen(!isPhone(page.viewportSize()?.width), "the Save bar is the phone's");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("button", { name: "Saved", exact: true })).toBeDisabled();
  await expect(page.getByRole("combobox", { name: "Status" })).toHaveValue("saved");
});

test("the source is disclosed on the page, with its attribution, at both widths", async ({ page }) => {
  const tag = page.getByTestId("source-tag");
  await expect(tag).toContainText("Greenhouse");
  await expect(tag).toContainText("retrieved");
  // Maintainer decision 2026-12-04: the phone drops the "Source:" prefix and lets a long source wrap; desktop keeps it.
  const phone = isPhone(page.viewportSize()?.width);
  await expect(tag).toHaveText(phone ? /^Greenhouse · .+ · retrieved .+/ : /^Source: Greenhouse · .+ · retrieved .+/);
});

test("a long source name wraps on the phone and is never cut off", async ({ page }) => {
  skipWhen(!isPhone(page.viewportSize()?.width), "the wrapping tag is the phone's");
  const tag = page.getByTestId("source-tag");
  await tag.evaluate((node) => {
    node.textContent = `${"A very long source name ".repeat(6)}· via a long attribution · retrieved Nov 10, 2026`;
  });
  const { scrollWidth, clientWidth, height } = await tag.evaluate((node) => ({
    scrollWidth: node.scrollWidth,
    clientWidth: node.clientWidth,
    height: node.getBoundingClientRect().height,
  }));
  expect(scrollWidth).toBeLessThanOrEqual(clientWidth);
  expect(height).toBeGreaterThan(60);
  await expect(tag).toContainText("retrieved Nov 10, 2026");
});

test("the source tag stretches across the phone's content width (16 to 374 at 390)", async ({ page }) => {
  skipWhen(!isPhone(page.viewportSize()?.width), "the stretched tag is the phone's");
  const box = await page.getByTestId("source-tag").boundingBox();
  const width = page.viewportSize()?.width ?? 0;
  if (!box) throw new Error("no tag box");
  expect(box.x).toBeCloseTo(16, 0);
  expect(box.x + box.width).toBeCloseTo(width - 16, 0);
});

test("every accordion summary is a full 44 px tap area, open or closed (phone)", async ({ page }) => {
  skipWhen(!isPhone(page.viewportSize()?.width), "the accordions are the phone's");
  const summaries = page.locator("#main-content summary");
  expect(await summaries.count()).toBeGreaterThanOrEqual(3);
  for (const open of [true, false]) {
    for (const details of await page.locator("#main-content details").all()) {
      await details.evaluate((node, value) => ((node as HTMLDetailsElement).open = value), open);
    }
    for (const summary of await summaries.all()) {
      // Mid-screen, clear of the sticky Open posting / Save bar: under it a summary is covered by the bar, not by its page.
      await summary.evaluate((node) => {
        node.scrollIntoView({ block: "center" });
      });
      const { height, covered } = await summary.evaluate((node) => {
        const box = node.getBoundingClientRect();
        const covered: string[] = [];
        // Every 2 px down the middle and along the left and right thirds: the summary must be the element hit.
        for (let y = box.top + 0.5; y < box.bottom; y += 2) {
          for (const x of [box.left + 8, box.left + box.width / 2, box.right - 8]) {
            const hit = document.elementFromPoint(x, y);
            if (hit !== node && !node.contains(hit)) covered.push([Math.round(x), Math.round(y)].join(","));
          }
        }
        return { height: box.height, covered };
      });
      expect(height).toBeGreaterThanOrEqual(44);
      expect(covered).toEqual([]);
    }
  }
});

test("the phone layout is at 640 px and below, the desktop layout from 641", async ({ page }) => {
  await page.setViewportSize({ width: 640, height: 900 });
  await expect(page.locator("#main-content summary").first()).toBeVisible();
  await expect(page.getByRole("heading", { name: "Our analysis" })).toHaveCount(0);
  await page.setViewportSize({ width: 641, height: 900 });
  await expect(page.getByRole("heading", { name: "Our analysis" })).toBeVisible();
  await expect(page.locator("#main-content summary")).toHaveCount(0);
});

test("label in name: every named control on the page starts its accessible name with its visible text", async ({
  page,
}) => {
  const bad = await page.evaluate(() => {
    const controls = document.querySelectorAll("#main-content a, #main-content button, #main-content summary");
    const failures: string[] = [];
    for (const control of controls) {
      const visible = control.textContent
        .replace(/^[←↗\s]+/, "")
        .trim()
        .toLowerCase();
      const label = control.getAttribute("aria-label")?.toLowerCase();
      if (visible && label && !label.startsWith(visible)) failures.push(`${visible} / ${label}`);
    }
    return { failures, checked: controls.length };
  });
  expect(bad.checked).toBeGreaterThanOrEqual(4);
  expect(bad.failures).toEqual([]);
});

// JobDetail.dc.html draws Today as the current item: `aria-current="page"` with a 2 px accent underline in the header
// (1440), the accent tab on a phone (390). Only Today is current.
test("Today is the current item in the header and the tab bar", async ({ page }) => {
  const phone = isPhone(page.viewportSize()?.width);
  const nav = page.getByRole("navigation", { name: phone ? "Primary" : "Main", exact: true });
  const current = nav.locator('[aria-current="page"]');
  await expect(current).toHaveCount(1);
  await expect(current).toHaveText(/^Today$/);
  if (phone) {
    const colours = await page.evaluate(() => {
      const probe = document.createElement("span");
      probe.className = "text-accent-text";
      document.body.append(probe);
      const accentText = getComputedStyle(probe).color;
      probe.remove();
      return accentText;
    });
    expect(await current.evaluate((e) => getComputedStyle(e).color)).toBe(colours);
  } else {
    const underline = await current.locator("span").evaluate((e) => {
      const s = getComputedStyle(e);
      return { width: s.borderBottomWidth, colour: s.borderBottomColor, weight: s.fontWeight };
    });
    expect(underline).toMatchObject({ width: "2px", weight: "600" });
    const probe = await page.evaluate(() => {
      const el = document.createElement("span");
      el.className = "border-accent border-b-2";
      document.body.append(el);
      const c = getComputedStyle(el).borderBottomColor;
      el.remove();
      return c;
    });
    expect(underline.colour).toBe(probe);
  }
});

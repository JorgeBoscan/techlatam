import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions of docs/design/pages/Applications.dc.html on the built page. The source's state object has one
// interaction family: layout (goList / goBoard). Search, Show closed and the checkbox are the page's own controls;
// the status menu is the product's move control, which no render shows. Mock fixture (api-mock/fixtures/users.ts):
// one job each in Saved (#3, Andina Cloud), Applied, Interview, Offer, and two Closed (shown: the source's Show closed
// checkbox is `checked`).
const ROUTE = "/en/applications";
const SAVED_ID = "00000000-0000-4000-8000-000000000003";

const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;
const layout = (page: Page) => page.getByRole("tablist", { name: "Layout" });
const column = (page: Page, name: RegExp) => page.locator("section", { has: page.getByRole("heading", { name }) });

test.beforeEach(async ({ page }) => {
  await page.goto(ROUTE);
  await expect(page.getByRole("heading", { level: 1, name: "My applications" })).toBeVisible();
});

test("the List / Board switch is on both widths, Board is selected first, and each tab selects its view", async ({
  page,
}) => {
  await expect(layout(page)).toBeVisible();
  await expect(layout(page).getByRole("tab", { name: "Board" })).toHaveAttribute("aria-selected", "true");
  await layout(page).getByRole("tab", { name: "List" }).click();
  await expect(layout(page).getByRole("tab", { name: "List" })).toHaveAttribute("aria-selected", "true");
  await expect(layout(page).getByRole("tab", { name: "Board" })).toHaveAttribute("aria-selected", "false");
  await layout(page).getByRole("tab", { name: "Board" }).click();
  await expect(layout(page).getByRole("tab", { name: "Board" })).toHaveAttribute("aria-selected", "true");
});

test("the board is five columns on desktop; the list view and the phone are grouped sections with no empty column", async ({
  page,
}) => {
  const closed = page.getByRole("checkbox", { name: "Show closed" });
  await expect(closed).toBeChecked();
  // With every status filled there is no empty column; unticking Show closed empties Closed, which shows the drag tile.
  await expect(page.getByText("Drag a job here")).toHaveCount(0);
  await closed.uncheck();
  if (isPhone(page)) {
    await expect(page.getByText("Drag a job here")).toHaveCount(0);
  } else {
    await expect(page.getByText("Drag a job here")).toHaveCount(1);
    await expect(column(page, /^Closed/)).toContainText("Drag a job here");
  }
  await layout(page).getByRole("tab", { name: "List" }).click();
  await expect(page.getByText("Drag a job here")).toHaveCount(0);
  // The empty Closed group is not drawn at all.
  await expect(page.getByRole("heading", { level: 2, name: /^Closed/ })).toHaveCount(0);
  await expect(page.getByRole("heading", { level: 2, name: /^Saved/ })).toBeVisible();
});

test("the chosen view is kept on the next visit", async ({ page }) => {
  await layout(page).getByRole("tab", { name: "List" }).click();
  await page.goto(ROUTE);
  await expect(layout(page).getByRole("tab", { name: "List" })).toHaveAttribute("aria-selected", "true");
  await layout(page).getByRole("tab", { name: "Board" }).click();
  await page.goto(ROUTE);
  await expect(layout(page).getByRole("tab", { name: "Board" })).toHaveAttribute("aria-selected", "true");
});

test("search by company or title filters the applications", async ({ page }) => {
  const search = page.getByLabel("Search by company or title");
  await expect(page.getByRole("article")).toHaveCount(6);
  await search.fill("Andina");
  await expect(page.getByRole("article")).toHaveCount(1);
  await expect(page.locator(`a[href*="id=${SAVED_ID}"]`)).toBeVisible();
  await search.fill("role #4");
  await expect(page.getByRole("article")).toHaveCount(1);
  await expect(page.locator(`a[href*="id=${SAVED_ID}"]`)).toHaveCount(0);
  await search.fill("zzzz");
  await expect(page.getByRole("heading", { name: "No applications match your search" })).toBeVisible();
  await search.fill("");
  await expect(page.getByRole("article")).toHaveCount(6);
});

test("Show closed is ticked at first, hides the closed applications when unticked and shows them again", async ({
  page,
}) => {
  const box = page.getByRole("checkbox", { name: "Show closed" });
  await expect(box).toBeChecked();
  await expect(page.getByRole("article")).toHaveCount(6);
  await expect(page.getByRole("heading", { level: 2, name: /^Closed/ })).toBeVisible();
  await box.uncheck();
  await expect(page.getByRole("article")).toHaveCount(4);
  // The board keeps its empty Closed column (with the drag tile); the phone's grouped list drops the group.
  await expect(page.getByRole("heading", { level: 2, name: /^Closed/ })).toHaveCount(isPhone(page) ? 0 : 1);
  await box.check();
  await expect(page.getByRole("article")).toHaveCount(6);
});

test("a card's title opens the job's detail page", async ({ page }) => {
  await page.locator(`a[href*="id=${SAVED_ID}"]`).click();
  await expect(page).toHaveURL(new RegExp(`/en/jobs/?\\?id=${SAVED_ID}`));
});

test("the status menu moves a card to another status, and the count follows", async ({ page }) => {
  skipWhen(isPhone(page), "the board columns are desktop only; the list move is covered by the grouped-list test");
  await expect(column(page, /^Saved/).getByRole("article")).toHaveCount(1);
  await page.locator(`#application-status-trigger-${SAVED_ID}`).click();
  await page.getByRole("menuitem", { name: "Move to Interview" }).click();
  await expect(column(page, /^Saved/).getByRole("article")).toHaveCount(0);
  await expect(column(page, /^Interview/).getByRole("article")).toHaveCount(2);
  await expect(column(page, /^Saved/).getByText("Drag a job here")).toBeVisible();
});

test("the status menu moves a row on the grouped list (phone and list view)", async ({ page }) => {
  await layout(page).getByRole("tab", { name: "List" }).click();
  await expect(page.getByRole("heading", { level: 2, name: /^Saved/ })).toBeVisible();
  await page.locator(`#application-status-trigger-${SAVED_ID}`).click();
  await page.getByRole("menuitem", { name: "Move to Offer" }).click();
  await expect(page.getByRole("heading", { level: 2, name: /^Saved/ })).toHaveCount(0);
  await expect(column(page, /^Offer/).getByRole("article")).toHaveCount(2);
});

test("every application names its source (always disclose the source)", async ({ page }) => {
  const cards = page.getByRole("article");
  await expect(cards).toHaveCount(6);
  for (const card of await cards.all()) {
    // WP07's SourceTag: a name beside the title (the title already opens the job), not a link, so its name is its text.
    await expect(card.getByTestId("source-tag")).toBeVisible();
    await expect(card.getByTestId("source-tag")).toHaveText(/\S/);
  }
});

test("text keeps the design's line height: `normal` where the source sets none, 1.6 on the description", async ({
  page,
}) => {
  const lineHeight = (selector: string) =>
    page
      .locator(selector)
      .first()
      .evaluate((el) => getComputedStyle(el).lineHeight);
  expect(await lineHeight("section h2, label[for]")).toBe("normal");
  expect(await lineHeight("article span")).toBe("normal");
  expect(await lineHeight("h1 + p")).not.toBe("normal");
  const search = await page.getByLabel("Search by company or title").boundingBox();
  expect(search?.height).toBeGreaterThanOrEqual(46);
  expect(search?.height).toBeLessThan(47);
});

test("the phone/desktop switch sits at 640/641 px: 640 is the grouped list, 641 is the board columns", async ({
  page,
}) => {
  skipWhen(isPhone(page), "this test sets its own viewport; it runs once, on the desktop project");
  await page.getByRole("checkbox", { name: "Show closed" }).uncheck();
  // Only the board draws an empty column's "Drag a job here" tile (the grouped list drops the empty group).
  for (const [width, board] of [
    [640, false],
    [641, true],
  ] as const) {
    await page.setViewportSize({ width, height: 900 });
    await expect(page.getByText("Drag a job here")).toHaveCount(board ? 1 : 0);
  }
});

interface Hit {
  readonly box: number;
  readonly hittable: number;
  readonly covered: string[];
}

/** Walks the element's centre line in 1 px steps and counts the points that really land on it (or inside it). */
const hit = (page: Page, selector: string, nth = 0): Promise<Hit> =>
  page
    .locator(selector)
    .nth(nth)
    .evaluate((el) => {
      el.scrollIntoView({ block: "center" });
      const r = el.getBoundingClientRect();
      const x = r.left + r.width / 2;
      let hittable = 0;
      const covered: string[] = [];
      for (let y = r.top + 0.5; y < r.bottom; y++) {
        const at = document.elementFromPoint(x, y);
        if (at && (at === el || el.contains(at))) hittable++;
        else
          covered.push(`y+${(y - r.top).toFixed(1)} h${r.height.toFixed(2)} ${at?.tagName.toLowerCase() ?? "nothing"}`);
      }
      return { box: Math.round(r.height), hittable, covered };
    });

const TITLE = "article a[href*='/jobs?id=']";
const TRIGGER = "[id^='application-status-trigger-']";

/** Every match of the selector (one per application) is at least 44 px tall and hittable over its whole height. */
async function expectWholeTapArea(page: Page, selector: string, where: string): Promise<void> {
  const count = await page.locator(selector).count();
  expect(count, `${selector} on the ${where}`).toBeGreaterThan(0);
  for (let i = 0; i < count; i++) {
    const { box, hittable, covered } = await hit(page, selector, i);
    expect(box, `${selector} #${String(i)} on the ${where}`).toBeGreaterThanOrEqual(44);
    expect(hittable, `${selector} #${String(i)} on the ${where}, covered at ${covered.join(", ")}`).toBe(box);
  }
}

test("tap areas: the title link and the status trigger are hittable over their whole 44 px", async ({ page }) => {
  // Board cards exist on desktop only; the grouped list (row link and trigger) is the same markup on both widths.
  const selectors = isPhone(page) ? [] : [TITLE, TRIGGER];
  for (const selector of selectors) await expectWholeTapArea(page, selector, "board");
  await layout(page).getByRole("tab", { name: "List" }).click();
  for (const selector of [TITLE, TRIGGER]) await expectWholeTapArea(page, selector, "list");
});

// open: the design's subtitle and empty tile say "Drag a job", and the source's state object has no drag handler.
test.fixme(
  "dragging a card to another column moves it",
  {
    annotation: {
      type: "fixme",
      description:
        "drag-and-drop: follow-up mission (maintainer decision 2026-12-04); the status menu is the keyboard alternative",
    },
  },
  async () => {
    // Intentionally empty: nothing to drive until the follow-up mission builds drag and drop.
  },
);

// "+ Add a job from anywhere" (AddJob.dc.html, F18): radius 8, 9/14 padding, 14 px 600, after "Show closed", linking to the
// add-a-job page that returns here.
test('"+ Add a job from anywhere" opens the add-a-job page', async ({ page }) => {
  const link = page.getByRole("link", { name: "+ Add a job from anywhere" });
  await expect(link).toHaveAttribute("href", "/en/add-job?from=applications");
  expect(await link.evaluate((node) => getComputedStyle(node).borderTopLeftRadius)).toBe("8px");
  expect(await link.evaluate((node) => [getComputedStyle(node).fontSize, getComputedStyle(node).fontWeight])).toEqual([
    "14px",
    "600",
  ]);
  expect((await link.boundingBox())?.height).toBeGreaterThanOrEqual(44);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await link.click();
  await expect(page).toHaveURL(/\/en\/add-job\?from=applications$/);
  await expect(page.getByRole("dialog", { name: "Add a job from anywhere" })).toBeVisible();
});

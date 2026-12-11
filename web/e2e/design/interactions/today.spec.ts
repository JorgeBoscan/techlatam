import { expect, type Locator, type Page, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions of docs/design/pages/Today.dc.html on the built page, at 390 and 1440 (the two projects).
// Source: the state object's view tabs (goNew / goSaved / goAll), the Sort select, the filter fieldsets and "Reset
// filters", the card's Save and Discard…, the endless scroll with its skeleton, and the phone's "Filters (N)" button.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;
const allTab = (page: Page): string => (isPhone(page) ? "All" : "All matches");

async function openToday(page: Page): Promise<void> {
  await page.goto("/en/today");
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("article").first()).toBeVisible();
}

/** The filter controls: the desktop aside, or the phone dialog the Filters button opens. */
async function filterPanel(page: Page): Promise<Locator> {
  if (!isPhone(page)) return page.getByRole("complementary", { name: "Filters" });
  await page.getByRole("button", { name: /^Filters/ }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  return dialog;
}

async function closeFilterPanel(page: Page): Promise<void> {
  if (isPhone(page)) {
    await page.getByRole("dialog").getByRole("button", { name: "Show results" }).click();
    await expect(page.getByRole("dialog")).toBeHidden();
  }
}

test.describe("tabs", () => {
  test("switching tabs changes the list and moves the selection (New, Saved, All matches)", async ({ page }) => {
    await openToday(page);
    const tabs = page.getByRole("tablist", { name: "Today views" });
    await expect(tabs.getByRole("tab", { name: "New" })).toHaveAttribute("aria-selected", "true");
    const newCount = await page.getByRole("article").count();

    await tabs.getByRole("tab", { name: "Saved" }).click();
    await expect(tabs.getByRole("tab", { name: "Saved" })).toHaveAttribute("aria-selected", "true");
    await expect(tabs.getByRole("tab", { name: "New" })).toHaveAttribute("aria-selected", "false");
    await expect(page.getByRole("article")).toHaveCount(1);

    await tabs.getByRole("tab", { name: allTab(page) }).click();
    await expect(tabs.getByRole("tab", { name: allTab(page) })).toHaveAttribute("aria-selected", "true");
    await expect.poll(() => page.getByRole("article").count()).toBeGreaterThanOrEqual(newCount);
    await expect(page).toHaveURL(/tab=all/);
  });

  test("the tabs follow the design's look: pills on desktop, a three-column segmented group on phone", async ({
    page,
  }) => {
    await openToday(page);
    const active = page.getByRole("tab", { name: "New" });
    const radius = await active.evaluate((el) => getComputedStyle(el).borderTopLeftRadius);
    if (isPhone(page)) {
      expect(parseFloat(radius)).toBeLessThan(20);
      const columns = await page
        .getByRole("tablist")
        .evaluate((el) => getComputedStyle(el).gridTemplateColumns.split(" ").length);
      expect(columns).toBe(3);
    } else {
      expect(parseFloat(radius)).toBeGreaterThan(100);
    }
  });
});

test.describe("filters", () => {
  test("a filter narrows the list and Reset filters brings it back", async ({ page }) => {
    await openToday(page);
    const before = await page.getByRole("article").count();

    let panel = await filterPanel(page);
    await panel.getByRole("checkbox", { name: "Remote" }).check();
    await closeFilterPanel(page);
    await expect.poll(() => page.getByRole("article").count()).toBeLessThan(before);
    if (isPhone(page)) await expect(page.getByRole("button", { name: "Filters (1)" })).toBeVisible();

    panel = await filterPanel(page);
    await panel.getByRole("button", { name: "Reset filters" }).click();
    await expect(panel.getByRole("checkbox", { name: "Remote" })).not.toBeChecked();
    await closeFilterPanel(page);
    await expect.poll(() => page.getByRole("article").count()).toBe(before);
    if (isPhone(page)) await expect(page.getByRole("button", { name: "Filters", exact: true })).toBeVisible();
  });

  test("the design's fieldsets and options are all there, with no Junior", async ({ page }) => {
    await openToday(page);
    const panel = await filterPanel(page);
    for (const legend of ["Work mode", "Role family", "Seniority", "Employment type", "Languages required", "Salary"]) {
      await expect(panel.getByRole("group", { name: legend })).toBeVisible();
    }
    for (const label of ["DevOps / SRE", "Lead / Staff", "Only jobs whose languages I have"]) {
      await expect(panel.getByRole("checkbox", { name: label })).toBeVisible();
    }
    await expect(panel.getByRole("checkbox", { name: "Junior" })).toHaveCount(0);
    await expect(panel.getByRole("spinbutton", { name: "Minimum (USD / month)" })).toBeVisible();
  });

  test("the filters are an aside on desktop and a dialog behind a button on phone", async ({ page }) => {
    await openToday(page);
    if (isPhone(page)) {
      await expect(page.getByRole("complementary")).toHaveCount(0);
      const panel = await filterPanel(page);
      const box = await panel.boundingBox();
      expect(box?.width).toBeGreaterThanOrEqual(389);
      await panel.getByRole("button", { name: "Close filters" }).click();
      await expect(page.getByRole("dialog")).toBeHidden();
      await page.getByRole("button", { name: "Filters" }).click();
      await page.keyboard.press("Escape");
      await expect(page.getByRole("dialog")).toBeHidden();
    } else {
      await expect(page.getByRole("complementary", { name: "Filters" })).toBeVisible();
      await expect(page.getByRole("button", { name: /^Filters/ })).toHaveCount(0);
    }
  });

  test("desktop: the aside is as wide as the reference (the salary input's own width sets its minimum), so no label wraps", async ({
    page,
  }) => {
    skipWhen(isPhone(page), "desktop only");
    await openToday(page);
    const aside = page.getByRole("complementary", { name: "Filters" });
    // The source's `<input type=number>` has no width: its natural width is the aside's min-content, about 266 px.
    expect((await aside.boundingBox())?.width ?? 0).toBeGreaterThan(260);
    // The label's text is one line (a wrapped one has two client rects).
    const lines = await aside.getByText("Only jobs whose languages I have").evaluate((label) => {
      const range = document.createRange();
      range.selectNode(label.lastChild as Node);
      return range.getClientRects().length;
    });
    expect(lines).toBe(1);
  });

  test("the checkbox rows are 36 px high on desktop (as drawn) and 44 px in the phone dialog", async ({ page }) => {
    await openToday(page);
    const panel = await filterPanel(page);
    const row = panel.getByRole("checkbox", { name: "Hybrid" }).locator("xpath=ancestor::label");
    const box = await row.boundingBox();
    expect(Math.round(box?.height ?? 0)).toBe(isPhone(page) ? 44 : 36);
    const mark = await panel.getByRole("checkbox", { name: "Hybrid" }).boundingBox();
    expect(Math.round(mark?.width ?? 0)).toBe(18);
  });
});

test("sort changes the order of the list", async ({ page }) => {
  await openToday(page);
  const firstCard = page.getByRole("article").first();
  const bestMatch = await firstCard.innerText();
  await page.getByLabel("Sort").selectOption("newest");
  await expect.poll(async () => page.getByRole("article").first().innerText()).not.toBe(bestMatch);
});

test.describe("card actions", () => {
  test("Save moves the job to the Saved tab", async ({ page }) => {
    await openToday(page);
    const card = page.getByRole("article").nth(2);
    await card.getByRole("button", { name: /^Save / }).click();

    await page.getByRole("tab", { name: "Saved" }).click();
    await expect(page.getByRole("article")).toHaveCount(2);
    // On the Saved tab the job's Save is already done: the button says so and cannot be pressed again.
    await expect(page.getByRole("button", { name: /^Saved: / })).toHaveCount(2);
    await expect(page.getByRole("button", { name: /^Saved: / }).first()).toBeDisabled();
  });

  test("Discard… opens the confirmation dialog, and Cancel leaves the job where it was", async ({ page }) => {
    await openToday(page);
    const count = await page.getByRole("article").count();
    await page
      .getByRole("article")
      .first()
      .getByRole("button", { name: /^Discard / })
      .click();
    const dialog = page.getByRole("dialog", { name: "Discard this job" });
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("article")).toHaveCount(count);
  });

  test("the desktop card has Open posting, the phone card does not (the title opens the job)", async ({ page }) => {
    await openToday(page);
    const links = page
      .getByRole("article")
      .first()
      .getByRole("link", { name: /^Open posting: / });
    await expect(links).toHaveCount(isPhone(page) ? 0 : 1);
    const save = page
      .getByRole("article")
      .first()
      .getByRole("button", { name: /^Save / });
    const box = await save.boundingBox();
    // Drawn 40 px; built at 44 (maintainer, 2026-12-04).
    expect(Math.round(box?.height ?? 0)).toBe(44);
    if (isPhone(page)) expect(Math.round(box?.width ?? 0)).toBe(44);
  });
});

test.describe("the source", () => {
  test("every card shows its source tag (via ... · checked ..., or Added by you)", async ({ page }) => {
    await openToday(page);
    const cards = page.getByRole("article");
    const count = await cards.count();
    await expect(page.getByTestId("source-tag")).toHaveCount(count);
    for (let index = 0; index < count; index += 1) {
      await expect(cards.nth(index).getByTestId("source-tag")).toHaveText(/^via |^Added by you, from /);
    }
    if (!isPhone(page)) {
      await expect(cards.first().getByTestId("source-tag")).toHaveText(/checked \d+ (min|h|d) ago$/);
    }
  });
});

test.describe("endless scroll", () => {
  test("scrolling to the end loads the next page, with a skeleton and 'Loading more jobs…' and no Load more button", async ({
    page,
  }) => {
    await openToday(page);
    const before = await page.getByRole("article").count();
    await expect(page.getByRole("button", { name: /load more/i })).toHaveCount(0);

    // Hold the mock's 10 ms latency open so the skeleton can be seen.
    await page.evaluate(() => {
      const real = window.setTimeout.bind(window);
      window.setTimeout = ((handler: TimerHandler, ms?: number, ...args: unknown[]) =>
        ms === 10 ? 0 : real(handler, ms, ...args)) as typeof window.setTimeout;
    });
    const loading = page.getByRole("status").filter({ hasText: "Loading more jobs…" });
    await expect(async () => {
      await page.mouse.wheel(0, 3000);
      await expect(loading).toBeVisible({ timeout: 500 });
    }).toPass({ timeout: 10_000 });
    await expect(page.locator("main [aria-hidden='true'].border-border")).toBeVisible();

    // Let it finish: reload with the real timers and scroll again.
    await page.reload();
    await page.waitForLoadState("networkidle");
    await expect(async () => {
      await page.mouse.wheel(0, 3000);
      expect(await page.getByRole("article").count()).toBeGreaterThan(before);
    }).toPass({ timeout: 10_000 });
  });
});

test("the page never scrolls sideways", async ({ page }) => {
  await openToday(page);
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
});

test.describe("add a job from anywhere (AddJob.dc.html, F18)", () => {
  test("the button links to the dialog; on desktop it is the secondary button beside Sort, under the summary", async ({
    page,
  }) => {
    await openToday(page);
    if (isPhone(page)) {
      const link = page.getByRole("link", { name: "Add a job from anywhere" });
      await expect(link).toHaveText("+ Add job");
      await expect(link).toHaveAttribute("href", "/en/add-job?from=today");
      const [linkBox, titleBox] = [
        await link.boundingBox(),
        await page.getByRole("heading", { level: 1 }).boundingBox(),
      ];
      expect(Math.abs((linkBox?.y ?? 0) - (titleBox?.y ?? 0))).toBeLessThanOrEqual(8);
      expect(linkBox?.height).toBeGreaterThanOrEqual(44);
      expect(await link.evaluate((node) => getComputedStyle(node).borderTopLeftRadius)).toBe("10px");
    } else {
      const button = page.getByRole("link", { name: "+ Add a job from anywhere" });
      await expect(button).toHaveAttribute("href", "/en/add-job?from=today");
      expect(await button.evaluate((node) => getComputedStyle(node).borderTopLeftRadius)).toBe("12px");
      expect((await button.boundingBox())?.height).toBe(48);
      // Today.md L3: Sort stays on its own line under the summary, and the button shares that line.
      const [sort, summary, title] = [
        await page.getByLabel("Sort").boundingBox(),
        await page.getByText(/new jobs? for you/).boundingBox(),
        await page.getByRole("heading", { level: 1 }).boundingBox(),
      ];
      const box = await button.boundingBox();
      expect(sort?.y).toBeGreaterThan((summary?.y ?? 0) + (summary?.height ?? 0));
      expect(
        Math.abs((box?.y ?? 0) + (box?.height ?? 0) / 2 - ((sort?.y ?? 0) + (sort?.height ?? 0) / 2)),
      ).toBeLessThanOrEqual(2);
      // The Sort control (its label and select) starts at the title's left edge.
      const sortLabel = await page.getByText("Sort", { exact: true }).first().boundingBox();
      expect(sortLabel?.x).toBe(title?.x);
    }
    await page.getByRole("link", { name: /Add (a )?job/ }).click();
    await expect(page).toHaveURL(/\/en\/add-job\?from=today$/);
  });

  // Today.dc.html:57-58 (v0-42, FR-014; supersedes the hidden-link decisions): desktop, the link ends the tab row, pushed
  // right (margin-left: auto, 14 / 600); phone, it is centred under the list. TodayEmpty has none.
  test("the 'See this month's AI ranking' link goes to the AI run page: right of the tabs on desktop, under the list on the phone", async ({
    page,
  }) => {
    await openToday(page);
    const link = page.getByRole("link", { name: "See this month's AI ranking" });
    await expect(link).toHaveAttribute("href", "/en/ai-run");
    expect(await link.evaluate((el) => [getComputedStyle(el).fontSize, getComputedStyle(el).fontWeight])).toEqual([
      "14px",
      "600",
    ]);
    const box = await link.boundingBox();
    const tabs = await page.getByRole("tablist").boundingBox();
    if (isPhone(page)) {
      const lastCard = await page.getByRole("article").last().boundingBox();
      expect(box?.y).toBeGreaterThan((lastCard?.y ?? 0) + (lastCard?.height ?? 0) - 1);
    } else {
      expect(box?.x).toBeGreaterThan((tabs?.x ?? 0) + (tabs?.width ?? 0));
    }
  });

  test("the phone drawer has 'Add a job' after Privacy center; the account dropdown does not", async ({ page }) => {
    await openToday(page);
    if (isPhone(page)) {
      await page
        .getByRole("button", { name: /open menu/i })
        .first()
        .click();
      const links = page.getByRole("dialog").getByRole("navigation").getByRole("link");
      await expect(links).toHaveText(["Settings", "Privacy center", "Add a job", "FAQ"]);
      await expect(links.nth(2)).toHaveAttribute("href", "/en/add-job?from=today");
    } else {
      await page.getByRole("button", { name: /account menu/i }).click();
      await expect(page.getByRole("menuitem", { name: "Add a job" })).toHaveCount(0);
    }
  });
});

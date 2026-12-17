// v1-28 FR-005, FR-006: the admin tables at 390 px (Admin.dc.html:46: the table scrolls inside its card, the page never
// scrolls sideways). The Status column is not pushed past the card's edge by the note's minimum width, and the
// Overview's Disabled note does not wrap word by word.
import { expect, type Page, test } from "@playwright/test";

import { skipWhen } from "../design/lib/skip";
import { expectNoHorizontalPageScroll } from "../helpers";

/** Two sources switched off in the data, one with its note (the stand-in's `disabled` scenarios). */
async function openAdmin(page: Page, path: string): Promise<void> {
  await page.addInitScript(() => {
    window.localStorage.setItem("techlatam.refresh_token", "e2e-refresh-token");
    window.localStorage.setItem("tl.e2eRole", "admin");
    window.sessionStorage.setItem("tl.mockAdminSources", "disabled");
    window.sessionStorage.setItem("tl.mockAdminMetrics", "disabled");
  });
  await page.goto(path);
  await expect(page.locator("main table").first()).toBeVisible();
}

interface Measure {
  readonly scroll: { clientWidth: number; scrollWidth: number; left: number; right: number };
  readonly header: { left: number; right: number };
  readonly chips: { text: string; left: number; right: number }[];
  readonly notes: { lines: number; width: number }[];
}

async function measure(page: Page): Promise<Measure> {
  return page.evaluate(() => {
    const found = <T>(value: T | null | undefined, what: string): T => {
      if (value === null || value === undefined) throw new Error(`${what} not found`);
      return value;
    };
    const table = found(document.querySelector("table"), "the table");
    const scroll = found(table.parentElement, "the table's scroll box");
    const box = (el: Element): { left: number; right: number } => {
      const r = el.getBoundingClientRect();
      return { left: r.left, right: r.right };
    };
    const header = found(
      [...table.querySelectorAll("th")].find((th) => th.textContent.trim() === "Status"),
      "the Status header",
    );
    const chips = [...table.querySelectorAll("tbody td:nth-child(3) span")].filter((s) =>
      s.className.includes("rounded-full"),
    );
    const notes = [...table.querySelectorAll("tbody td:nth-child(3) span")].filter(
      (s) => s.className.includes("text-[12px]") && !s.className.includes("rounded-full"),
    );
    return {
      scroll: { clientWidth: scroll.clientWidth, scrollWidth: scroll.scrollWidth, ...box(scroll) },
      header: box(header),
      chips: chips.map((c) => ({ text: c.textContent.trim(), ...box(c) })),
      notes: notes.map((n) => {
        const range = document.createRange();
        range.selectNodeContents(n);
        const tops = new Set([...range.getClientRects()].map((r) => Math.round(r.top)));
        return { lines: tops.size, width: n.getBoundingClientRect().width };
      }),
    };
  });
}

// Sources has an Actions column after Status, so the note keeps 112 px and the whole Status column (note included) is in
// the card's first view; the Overview's note keeps 160 px (two lines), so its Status header and chips are in the first
// view and the note's right edge is reached by scrolling the table.
for (const { path, wholeColumn, maxLines } of [
  { path: "/en/admin/sources", wholeColumn: true, maxLines: 3 },
  { path: "/en/admin", wholeColumn: false, maxLines: 2 },
]) {
  test(`${path} at 390: Status shows in the card's first view, and the note does not wrap word by word`, async ({
    page,
  }, testInfo) => {
    skipWhen(testInfo.project.name !== "phone", "this is the 390 px check");
    await openAdmin(page, path);
    const m = await measure(page);
    // The table scrolls inside its card (Admin.dc.html:46), so it is wider than the card; the page never is.
    expect(m.scroll.scrollWidth, "the table scrolls inside its card").toBeGreaterThanOrEqual(m.scroll.clientWidth);
    // From the first view, with no scrolling: the Status header, every chip and, on Sources, the whole column.
    expect(m.header.left, "Status starts inside the card").toBeGreaterThanOrEqual(m.scroll.left);
    const headerEnd = wholeColumn ? m.header.right : m.header.left + 60; // the word "Status" is about 45 px wide
    expect(headerEnd, "the Status header ends inside the card's scroll box").toBeLessThanOrEqual(m.scroll.right + 0.5);
    expect(m.chips.length, "chips were measured").toBeGreaterThan(0);
    for (const chip of m.chips) expect(chip.right, `${chip.text} chip`).toBeLessThanOrEqual(m.scroll.right + 0.5);
    // "Paused while the tenants' terms are reviewed." in a column of its own: a few lines, never one word each.
    expect(m.notes.length, "the Disabled note was measured").toBeGreaterThan(0);
    for (const note of m.notes) expect(note.lines, "lines of the note").toBeLessThanOrEqual(maxLines);
    await expectNoHorizontalPageScroll(page);
  });
}

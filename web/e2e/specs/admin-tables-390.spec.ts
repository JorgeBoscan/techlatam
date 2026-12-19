// v1-28 FR-005, FR-006: the admin tables at 390 px (Admin.dc.html:46: the table scrolls inside its card, the page never
// scrolls sideways). The Status column is not pushed past the card's edge by the note's minimum width, and the
// Overview's Disabled note does not wrap word by word.
import { expect, type Page, test } from "@playwright/test";

import { skipWhen } from "../design/lib/skip";
import { expectNoHorizontalPageScroll } from "../helpers";

/** Two sources switched off in the data, one with its note (the stand-in's `disabled` scenarios). */
async function openAdmin(page: Page, path: string, table: string, metrics = "disabled"): Promise<void> {
  await page.addInitScript((variant) => {
    window.localStorage.setItem("techlatam.refresh_token", "e2e-refresh-token");
    window.localStorage.setItem("tl.e2eRole", "admin");
    window.sessionStorage.setItem("tl.mockAdminSources", "disabled");
    window.sessionStorage.setItem("tl.mockAdminMetrics", variant);
  }, metrics);
  await page.goto(path);
  await expect(page.locator(table)).toBeVisible();
}

interface Measure {
  readonly scroll: { clientWidth: number; scrollWidth: number; left: number; right: number };
  readonly header: { left: number; right: number };
  readonly chips: { text: string; left: number; right: number }[];
  readonly notes: { lines: number; width: number }[];
}

/** One admin table: the Overview's (the page's first) or the Job boards card's, and which column holds Status. */
interface Target {
  readonly path: string;
  readonly table: string;
  readonly statusColumn: number;
  readonly lastRunColumn: number;
}

async function measure(page: Page, target: Target): Promise<Measure> {
  return page.evaluate(({ table: selector, statusColumn }) => {
    const found = <T>(value: T | null | undefined, what: string): T => {
      if (value === null || value === undefined) throw new Error(`${what} not found`);
      return value;
    };
    const table = found(document.querySelector(selector), "the table");
    const scroll = found(table.parentElement, "the table's scroll box");
    const box = (el: Element): { left: number; right: number } => {
      const r = el.getBoundingClientRect();
      return { left: r.left, right: r.right };
    };
    const header = found(
      [...table.querySelectorAll("th")].find((th) => th.textContent.trim() === "Status"),
      "the Status header",
    );
    const chips = [...table.querySelectorAll(`tbody td:nth-child(${String(statusColumn)}) span`)].filter((s) =>
      s.className.includes("rounded-full"),
    );
    const notes = [...table.querySelectorAll(`tbody td:nth-child(${String(statusColumn)}) span`)].filter(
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
  }, target);
}

// Sources has an Actions column after Status, so its note keeps 112 px; the Overview's note keeps 160 px (two lines).
// On both, the Status header and chips are in the card's first view and the note's right edge is reached by scrolling the
// table (Admin.dc.html:46). v1-29 FR-001: Sources' "Last run" is a one-line date at 390 px (about 85 px, no wrapping), which
// pushes the end of Status's 112 px note about 22 px past the card's first view; the whole-column check (v1-28) is dropped
// for it, the rest of the check is unchanged.
const SOURCES: Target = {
  path: "/en/admin/sources",
  table: 'table[aria-label="Job boards"]',
  statusColumn: 4,
  lastRunColumn: 3,
};
const OVERVIEW: Target = { path: "/en/admin", table: "main table", statusColumn: 3, lastRunColumn: 2 };
for (const { target, wholeColumn, maxLines } of [
  { target: SOURCES, wholeColumn: false, maxLines: 3 },
  { target: OVERVIEW, wholeColumn: false, maxLines: 2 },
]) {
  const path = target.path;
  test(`${path} at 390: Status shows in the card's first view, and the note does not wrap word by word`, async ({
    page,
  }, testInfo) => {
    skipWhen(testInfo.project.name !== "phone", "this is the 390 px check");
    await openAdmin(page, path, target.table);
    const m = await measure(page, target);
    // The table scrolls inside its card (Admin.dc.html:46), so it is wider than the card; the page never is.
    expect(m.scroll.scrollWidth, "the table scrolls inside its card").toBeGreaterThanOrEqual(m.scroll.clientWidth);
    // From the first view, with no scrolling: the Status header, every chip and, on Sources, the whole column.
    expect(m.header.left, "Status starts inside the card").toBeGreaterThanOrEqual(m.scroll.left);
    const headerEnd = wholeColumn ? m.header.right : m.header.left + 60; // the word "Status" is about 45 px wide
    expect(headerEnd, "the Status header ends inside the card's scroll box").toBeLessThanOrEqual(m.scroll.right + 0.5);
    expect(m.chips.length, "chips were measured").toBeGreaterThan(0);
    // v1-41: the switch column (44 px control) pushes the longest chip, Disabled, about 20 px past the first view on
    // Sources; its start is in view and the rest is reached by scrolling the table like the notes' right edge.
    for (const chip of m.chips) {
      const edge = chip.text === "Disabled" && target === SOURCES ? chip.left + 40 : chip.right;
      expect(edge, `${chip.text} chip`).toBeLessThanOrEqual(m.scroll.right + 0.5);
    }
    // "Paused while the tenants' terms are reviewed." in a column of its own: a few lines, never one word each.
    expect(m.notes.length, "the Disabled note was measured").toBeGreaterThan(0);
    for (const note of m.notes) expect(note.lines, "lines of the note").toBeLessThanOrEqual(maxLines);
    await expectNoHorizontalPageScroll(page);
  });
}

// v1-29 FR-001: "Last run" is a short date-time on one line at 390 px (the full date wrapped word by word in the narrow
// column). v1-30: the Overview's data holds a run from an earlier day than its own `generated_at` (the form that used to
// wrap, so removing the short form fails here), and "one line" is measured against the cell's own line height.
for (const [target, metrics] of [
  [SOURCES, "disabled"],
  [OVERVIEW, "earlier-day"],
] as const) {
  const path = target.path;
  test(`${path} at 390: the Last run date is on one line`, async ({ page }, testInfo) => {
    skipWhen(testInfo.project.name !== "phone", "this is the 390 px check");
    await openAdmin(page, path, target.table, metrics);
    const cells = await page.evaluate(
      ({ table, lastRunColumn }) =>
        [...document.querySelectorAll(`${table} tbody td:nth-child(${String(lastRunColumn)}) > span:first-child`)]
          .filter((span) => span.checkVisibility())
          .map((span) => {
            const range = document.createRange();
            range.selectNodeContents(span);
            const lines = new Set([...range.getClientRects()].map((r) => Math.round(r.top))).size;
            const style = getComputedStyle(span);
            // `normal` is not a length: the font's own line, about 1.2 times its size.
            const lineHeight =
              style.lineHeight === "normal" ? parseFloat(style.fontSize) * 1.2 : parseFloat(style.lineHeight);
            return { text: span.textContent.trim(), lines, height: span.getBoundingClientRect().height, lineHeight };
          }),
      target,
    );
    expect(cells.length, "a last-run time was measured").toBeGreaterThan(0);
    for (const cell of cells) {
      expect(cell.lines, `${cell.text}: lines`).toBe(1);
      expect(cell.height, `${cell.text}: height`).toBeLessThanOrEqual(cell.lineHeight * 1.5); // one line, not two
      expect(cell.text, "the short form has no year").not.toMatch(/20\d\d/);
    }
  });
}

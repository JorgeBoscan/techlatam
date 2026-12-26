import { expect, type Page, test } from "@playwright/test";

import { JOB_SOURCES } from "../../../src/app/[locale]/(public)/sources/sources-data";

// Interactions of docs/design/pages/Sources.dc.html on the built page: "Request removal", and the table (the design
// shows no phone state; the maintainer chose cards, 2026-12-25).
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

test.describe("sources", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto("/en/sources");
  });

  test('"Request removal" is the removal contact link, as the current page has it (a mailto)', async ({ page }) => {
    const button = page.getByRole("link", { name: "Request removal" });
    await expect(button).toHaveAttribute("href", "mailto:hola@techlatam.dev");
    expect(Math.round((await button.boundingBox())?.height ?? 0)).toBeGreaterThanOrEqual(44);
  });

  // v1-75: at 640 px and below each source is a labelled card (the v1-73 legal card, Sources.md "Phone cards"); from
  // 641 px the table is today's, scrolling inside its card if it must. The page never scrolls sideways at either.
  test("each source is a labelled card on a phone and a table row on a desktop; the page never scrolls sideways", async ({
    page,
  }) => {
    const look = await page.locator("table").evaluate((table) => {
      const css = (el: Element | null, pseudo?: string): CSSStyleDeclaration => getComputedStyle(el ?? table, pseudo);
      const row = table.querySelector("tbody tr");
      const head = table.querySelector("thead");
      return {
        table: css(table).display,
        row: {
          display: css(row).display,
          border: css(row).borderTopWidth,
          radius: css(row).borderTopLeftRadius,
          padding: css(row).padding,
        },
        gap: css(table.querySelector("tbody")).rowGap,
        head: { display: css(head).display, width: head?.getBoundingClientRect().width ?? -1 },
        labels: [...table.querySelectorAll("tbody tr:first-child td")].map((td) => ({
          label: td.getAttribute("data-label"),
          content: css(td, "::before").content,
        })),
        title: css(table.querySelector("tbody th"), "::before").content,
        minWidth: css(table).minWidth,
        scroller: css(table.parentElement).overflowX,
        cardBox: css(table.parentElement?.parentElement ?? null).borderTopWidth,
      };
    });
    expect(look.labels.map((l) => l.label)).toEqual(["Type", "How we credit it"]);
    if (isPhone(page)) {
      expect(look.table).toBe("block");
      expect(look.row).toEqual({ display: "flex", border: "1px", radius: "12px", padding: "12px 14px" });
      expect(look.gap).toBe("8px");
      // The head row is visually hidden, never display:none (which would drop the headers from the tree).
      expect(look.head.width).toBeLessThanOrEqual(2);
      expect(look.head.display).not.toBe("none");
      // CSS alt text: the label is drawn but not read a second time after the column header names the cell.
      for (const l of look.labels) expect(l.content).toBe(`"${l.label ?? ""}" / ""`);
      expect(["none", "normal"]).toContain(look.title);
      expect(look.minWidth).toBe("0px");
      expect(look.scroller).toBe("visible");
      // The outer card box is dropped: each row is its own card.
      expect(look.cardBox).toBe("0px");
    } else {
      expect(look.table).toBe("table");
      expect(look.row.display).toBe("table-row");
      expect(look.row.border).toBe("0px");
      expect(look.head.display).toBe("table-header-group");
      expect(look.minWidth).toBe("560px");
      expect(look.scroller).toBe("auto");
      expect(look.cardBox).toBe("1px");
      for (const l of look.labels) expect(["none", "normal"]).toContain(l.content);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  });

  // Vitest has no CSS, so the roles that must survive `display:block` are proven here (Chrome drops implicit ones).
  test("the table keeps its roles in the accessibility tree: one table, three headers, a rowheader and two cells per source", async ({
    page,
  }) => {
    await expect(page.getByRole("table", { name: "Sources techlatam reads" })).toHaveCount(1);
    await expect(page.getByRole("columnheader")).toHaveText(["Source", "Type", "How we credit it"]);
    await expect(page.getByRole("rowheader")).toHaveText(JOB_SOURCES.map((source) => source.name));
    await expect(page.getByRole("cell")).toHaveCount(JOB_SOURCES.length * 2);
    // Visually hidden on a phone, never display:none: a box of at most 2 px, still in the tree.
    const head = page.locator("thead");
    const headWidth = (await head.boundingBox())?.width ?? 0;
    if (isPhone(page)) expect(headWidth).toBeLessThanOrEqual(2);
    else expect(headWidth).toBeGreaterThan(400);
    expect(await head.evaluate((el) => getComputedStyle(el).display)).not.toBe("none");
  });

  test("a cell's accessible name does not repeat the label shown above it", async ({ page }) => {
    for (const cell of await page.getByRole("cell").all()) {
      await expect(cell).toHaveAccessibleName(((await cell.textContent()) ?? "").trim());
    }
  });

  test("lists every source with its type pill and credit", async ({ page }) => {
    const rows = page.locator("tbody tr");
    await expect(rows).toHaveCount(JOB_SOURCES.length);
    await expect(rows.filter({ hasText: "Remote OK" })).toContainText("Job board");
    await expect(rows.filter({ hasText: "Greenhouse" })).toContainText("Company job boards");
  });
});

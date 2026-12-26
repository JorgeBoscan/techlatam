import { expect, type Page, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions of docs/design/pages/Legal.dc.html on the built Privacy and Terms pages: the pill row navigates and
// the section index jumps to its section.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

test.describe("legal", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto("/en/privacy");
  });

  test("the Terms of use tab goes to the terms and becomes the active tab", async ({ page }) => {
    const tabs = page.getByRole("navigation", { name: "Legal documents" });
    await expect(tabs.getByRole("link", { name: "Privacy policy" })).toHaveAttribute("aria-current", "page");
    await tabs.getByRole("link", { name: "Terms of use" }).click();
    await expect(page).toHaveURL(/\/en\/terms\/?$/);
    await expect(
      page.getByRole("navigation", { name: "Legal documents" }).getByRole("link", { name: "Terms of use" }),
    ).toHaveAttribute("aria-current", "page");
    await page
      .getByRole("navigation", { name: "Legal documents" })
      .getByRole("link", { name: "Privacy policy" })
      .click();
    await expect(page).toHaveURL(/\/en\/privacy\/?$/);
  });

  test("the active tab is the ink pill and the others are bordered surface pills, 44 px tall", async ({ page }) => {
    const tabs = page.getByRole("navigation", { name: "Legal documents" }).getByRole("link");
    const look = await tabs.evaluateAll((els) =>
      els.map((el) => {
        const style = getComputedStyle(el);
        return {
          fill: style.backgroundColor,
          text: style.color,
          h: Math.round(el.getBoundingClientRect().height),
          r: style.borderRadius,
        };
      }),
    );
    expect(look[0]?.fill).not.toBe(look[1]?.fill);
    expect(look[0]?.fill).toBe(look[1]?.text);
    expect(look.every((l) => l.h >= 44 && parseFloat(l.r) > 20)).toBe(true);
  });

  test("Remove my company and Support are the footer's mailto links: no page of theirs exists", async ({ page }) => {
    const tabs = page.getByRole("navigation", { name: "Legal documents" });
    await expect(tabs.getByRole("link", { name: "Remove my company" })).toHaveAttribute("href", /^mailto:/);
    await expect(tabs.getByRole("link", { name: "Support" })).toHaveAttribute("href", /^mailto:/);
    // v0-40: the pill beside Support for GitHub Issues, in the same pill style and at least 44 px tall.
    const issues = tabs.getByRole("link", { name: "Report a problem on GitHub Issues" });
    await expect(issues).toHaveAttribute("href", "https://github.com/JorgeBoscan/techlatam/issues");
    expect((await issues.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    expect(await issues.getAttribute("class")).toBe(
      await tabs.getByRole("link", { name: "Support" }).getAttribute("class"),
    );
  });

  test("the footer's GitHub link sits after Support: GitHub's mark in the text color, named, 44 px tall", async ({
    page,
  }) => {
    const footer = page.getByRole("contentinfo");
    const links = footer.getByRole("link");
    const github = footer.getByRole("link", { name: "techlatam on GitHub" });
    await expect(github).toHaveAttribute("href", "https://github.com/JorgeBoscan/techlatam");
    await expect(links.last()).toHaveAttribute("aria-label", "techlatam on GitHub");
    expect((await github.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    expect(await github.locator("svg").getAttribute("fill")).toBe("currentColor");
    const color = await github.evaluate((el) => getComputedStyle(el).color);
    expect(await github.locator("svg").evaluate((el) => getComputedStyle(el).fill)).toBe(color);
  });

  test("a section index link jumps to its section", async ({ page }) => {
    const index = page.getByRole("navigation", { name: "Sections in this document" }).getByRole("link");
    // A section well inside the page: the last one cannot scroll to the top, so it would not show a missing offset.
    const target = index.nth(3);
    const id = ((await target.getAttribute("href")) ?? "").slice(1);
    await target.click();
    await expect.poll(() => page.url().endsWith(`#${id}`)).toBe(true);
    const heading = page.locator(`[id="${id}"]`);
    await expect(heading).toBeInViewport();
    // The sticky header must not cover it (the design's scroll-margin-top: 84px).
    expect((await heading.boundingBox())?.y ?? 0).toBeGreaterThanOrEqual(60);
  });

  test("every point of an index link's drawn area opens that link's own section, never a neighbour's", async ({
    page,
  }) => {
    const links = page.getByRole("navigation", { name: "Sections in this document" }).getByRole("link");
    // Measured the way a tap lands: elementFromPoint over a grid across each link's drawn box (its padding included).
    // The 1 px at each edge is skipped: touching links share that sub-pixel boundary.
    const result = await links.evaluateAll((els) =>
      els.map((el) => {
        const box = el.getBoundingClientRect();
        let misses = 0;
        let samples = 0;
        for (let y = box.top + 1; y < box.bottom - 1; y += 1) {
          for (let x = box.left + 1; x < box.right; x += 8) {
            samples += 1;
            if (document.elementFromPoint(x, y)?.closest("a")?.isSameNode(el) !== true) {
              misses += 1;
            }
          }
        }
        return { text: el.textContent, height: box.height, samples, misses };
      }),
    );
    expect(result.length).toBeGreaterThan(3);
    expect(result.filter((r) => r.misses > 0)).toEqual([]);
    // The design draws each link as padding 6/10 around one 14 px line: about 29 px, not a taller box.
    const single = result.filter((r) => r.height < 40);
    expect(single.length).toBeGreaterThan(0);
    expect(single.every((r) => Math.round(r.height) <= 30)).toBe(true);
  });

  test("the Last updated line carries the three document-language links of the same document", async ({ page }) => {
    const line = page.locator("article p").first();
    await expect(line).toContainText("Last updated:");
    await expect(line.getByRole("link")).toHaveText(["English", "Español", "Português"]);
    expect(await line.getByRole("link").evaluateAll((els) => els.map((el) => el.getAttribute("href")))).toEqual([
      "/en/privacy",
      "/es/privacy",
      "/pt/privacy",
    ]);
    await line.getByRole("link", { name: "Español" }).click();
    await expect(page).toHaveURL(/\/es\/privacy\/?$/);
  });

  test("the section index sits beside the text on desktop and above it on a phone", async ({ page }) => {
    const index = await page.getByRole("navigation", { name: "Sections in this document" }).boundingBox();
    const text = await page.locator("article").boundingBox();
    expect(index).not.toBeNull();
    expect(text).not.toBeNull();
    if (isPhone(page)) {
      expect((index?.y ?? 0) + (index?.height ?? 0)).toBeLessThanOrEqual((text?.y ?? 0) + 1);
    } else {
      expect((index?.x ?? 0) + (index?.width ?? 0)).toBeLessThan(text?.x ?? 0);
      expect(index?.width ?? 0).toBeLessThanOrEqual(240);
      expect(text?.width ?? 0).toBeLessThanOrEqual(760);
    }
  });
});

// v1-73: every table of the shared legal renderer is a list of labelled cards at 640 px and below and today's table at
// 641 px and up. No render shows the phone state, so it copies the Applications phone card (Legal.md "Phone tables").
const LOCALES = ["en", "es", "pt"] as const;

// What a phone must not do: scroll sideways, or cut a cell's text. Returns one line per problem, so a failure says what.
// The width is the emulated phone's own (390): on a mobile device Chrome widens `innerWidth` to fit overflowing content,
// so reading it back would let a too-wide page pass.
const overflowProblems = (page: Page): Promise<string[]> =>
  page.evaluate((width) => {
    const problems: string[] = [];
    if (document.documentElement.scrollWidth > width) {
      problems.push(
        `page scrolls sideways: scrollWidth ${String(document.documentElement.scrollWidth)} > ${String(width)}`,
      );
    }
    for (const table of document.querySelectorAll("table")) {
      const box = table.getBoundingClientRect();
      if (box.left < 0 || box.right > width) {
        problems.push(`table outside the viewport: ${String(box.left)}..${String(box.right)} of ${String(width)}`);
      }
      for (const cell of table.querySelectorAll("th, td")) {
        const cellBox = cell.getBoundingClientRect();
        if (cellBox.width <= 2 || cellBox.height <= 2) continue; // the visually hidden header row: not drawn
        const text = cell.textContent.slice(0, 30);
        if (cell.scrollWidth > cell.clientWidth) problems.push(`cell clipped: "${text}"`);
        if (cellBox.right > box.right + 0.5) problems.push(`cell beyond its table: "${text}"`);
      }
    }
    return problems;
  }, page.viewportSize()?.width ?? 390);

test.describe("legal tables as phone cards (v1-73)", () => {
  for (const locale of LOCALES) {
    test(`${locale}: at 390 px nothing scrolls sideways and no cell is cut`, async ({ page }) => {
      skipWhen(!isPhone(page), "phone only");
      await page.goto(`/${locale}/privacy`);
      await expect(page.locator("table")).toHaveCount(2);
      expect(await overflowProblems(page)).toEqual([]);
    });

    test(`${locale}: at 390 px every value after the first carries its column header as a label`, async ({ page }) => {
      skipWhen(!isPhone(page), "phone only");
      await page.goto(`/${locale}/privacy`);
      const cells = await page.locator("tbody td").evaluateAll((els) =>
        els.map((el) => {
          const before = getComputedStyle(el, "::before");
          return {
            first: el.previousElementSibling === null,
            label: el.getAttribute("data-label"),
            content: before.content,
            display: before.display,
          };
        }),
      );
      expect(cells.length).toBeGreaterThan(10);
      for (const cell of cells) {
        if (cell.first) {
          // The title: no label of its own.
          expect(["none", "normal"]).toContain(cell.content);
        } else {
          expect(cell.label).toBeTruthy();
          expect(cell.display).not.toBe("none");
          // CSS alt text: Chrome resolves `attr(data-label) / ""` to `"<label>" / ""`. The `/ ""` makes the label
          // visual only, so a screen reader does not read it a second time after the column header names the cell.
          expect(cell.content).toBe(`"${cell.label ?? ""}" / ""`);
        }
      }
    });

    test(`${locale}: the header row is hidden but the table keeps its roles in the accessibility tree`, async ({
      page,
    }) => {
      await page.goto(`/${locale}/privacy`);
      await expect(page.getByRole("table")).toHaveCount(2);
      const first = (await page.locator("th").first().textContent()) ?? "";
      await expect(page.getByRole("columnheader", { name: first }).first()).toBeAttached();
      await expect(page.getByRole("cell")).toHaveCount(await page.locator("tbody td").count());
      if (isPhone(page)) {
        // Visually hidden, never display:none (which would remove it from the tree).
        const box = await page.locator("thead").first().boundingBox();
        expect(box?.width ?? 0).toBeLessThanOrEqual(2);
        expect(
          await page
            .locator("thead")
            .first()
            .evaluate((el) => getComputedStyle(el).display),
        ).not.toBe("none");
      }
    });
  }

  test("a cell's accessible name does not repeat the label shown above it", async ({ page }) => {
    skipWhen(!isPhone(page), "phone only");
    await page.goto("/en/privacy");
    const cell = page.locator("tbody tr").first().locator("td").nth(1);
    await expect(cell).toHaveAccessibleName(((await cell.textContent()) ?? "").trim());
  });

  // v1-75: a title that holds a bold run is normal weight on a phone, so the run stands out; a plain title stays 600.
  test("at 390 px a title with a bold run is normal weight and the run is 600; a plain title stays 600", async ({
    page,
  }) => {
    skipWhen(!isPhone(page), "phone only");
    await page.goto("/en/privacy");
    const weights = await page.locator("tbody td:first-child").evaluateAll((els) =>
      els.map((el) => ({
        title: getComputedStyle(el).fontWeight,
        bold:
          el.querySelector("strong") === null ? null : getComputedStyle(el.querySelector("strong") ?? el).fontWeight,
        text: el.textContent.slice(0, 30),
      })),
    );
    const withBold = weights.filter((w) => w.bold !== null);
    expect(withBold.length).toBeGreaterThan(0);
    expect(withBold.some((w) => w.text.includes("OpenRouter"))).toBe(true);
    for (const w of withBold) expect({ title: w.title, bold: w.bold }).toEqual({ title: "400", bold: "600" });
    const plain = weights.filter((w) => w.bold === null);
    expect(plain.length).toBeGreaterThan(0);
    for (const w of plain) expect(w.title).toBe("600");
  });

  test("at 1440 px the tables are today's: visible header row, table rows, no labels", async ({ page }) => {
    skipWhen(isPhone(page), "desktop only");
    await page.goto("/en/privacy");
    await expect(page.locator("thead").first()).toBeVisible();
    const look = await page
      .locator("table")
      .first()
      .evaluate((table) => {
        // A missing element falls back to the table itself, which fails the comparison below.
        const style = (selector: string, pseudo?: string): CSSStyleDeclaration =>
          getComputedStyle(table.querySelector(selector) ?? table, pseudo);
        return {
          table: getComputedStyle(table).display,
          thead: style("thead").display,
          row: style("tbody tr").display,
          cell: style("tbody td").display,
          second: style("tbody td:nth-child(2)", "::before").content,
          minWidth: getComputedStyle(table).minWidth,
          cards: style("tbody tr").borderTopWidth,
        };
      });
    expect(look.second).toMatch(/^(none|normal)$/);
    expect({ ...look, second: "" }).toEqual({
      table: "table",
      thead: "table-header-group",
      row: "table-row",
      cell: "table-cell",
      second: "",
      minWidth: "520px",
      cards: "0px",
    });
  });

  test.describe("without JavaScript", () => {
    test.use({ javaScriptEnabled: false });
    test("the 390 px cards fit the same", async ({ page }) => {
      skipWhen(!isPhone(page), "phone only");
      await page.goto("/en/privacy");
      expect(await overflowProblems(page)).toEqual([]);
    });
  });
});

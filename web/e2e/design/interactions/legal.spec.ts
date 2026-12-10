import { expect, type Page, test } from "@playwright/test";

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

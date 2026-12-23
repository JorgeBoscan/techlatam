import { expect, type Page, test } from "@playwright/test";

// Interactions of docs/design/pages/Country.dc.html on the built page: breadcrumb links, the two CTA buttons and the
// "Other countries" chips all navigate.
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

test.describe("country", () => {
  test.beforeEach(async ({ page }) => {
    await page.goto("/en/tech-jobs/mexico");
  });

  test("the breadcrumb goes Home and Countries", async ({ page }) => {
    const crumbs = page.getByRole("navigation", { name: "Breadcrumb" });
    await crumbs.getByRole("link", { name: "Countries" }).click();
    await expect(page).toHaveURL(/\/en\/countries\/?$/);
    await page.goBack();
    await crumbs.getByRole("link", { name: "Home" }).click();
    await expect(page).toHaveURL(/\/en\/?$/);
  });

  test("the breadcrumb text sits where the design draws it, and its tap area covers it without touching a neighbour", async ({
    page,
  }) => {
    const crumbs = page.getByRole("navigation", { name: "Breadcrumb" });
    const m = await crumbs.evaluate((nav) => {
      const home = nav.querySelector("a");
      const textNode = home?.firstChild;
      if (!home || !textNode) {
        throw new Error("no Home crumb");
      }
      const range = document.createRange();
      range.selectNodeContents(textNode);
      const text = range.getBoundingClientRect();
      // The slash glyph itself, not the span (the span's text carries the spaces around it).
      const sepNode = nav.querySelector('[aria-hidden="true"]')?.firstChild;
      const slashAt = sepNode?.textContent?.indexOf("/") ?? 0;
      const slashRange = document.createRange();
      if (sepNode) {
        slashRange.setStart(sepNode, slashAt);
        slashRange.setEnd(sepNode, slashAt + 1);
      }
      const slash = slashRange.getBoundingClientRect();
      const next = nav.querySelectorAll("a")[1]?.getBoundingClientRect();
      const hits = (x: number, y: number): boolean => document.elementFromPoint(x, y)?.closest("a") === home;
      const mid = text.top + text.height / 2;
      // Points across a 44 x 44 box starting at the text's left edge.
      let missed = 0;
      for (let dx = 1; dx < 44; dx += 3) {
        for (let dy = -21; dy <= 21; dy += 3) {
          if (!hits(text.left + dx, mid + dy)) {
            missed += 1;
          }
        }
      }
      return {
        navLeft: nav.getBoundingClientRect().left,
        textLeft: text.left,
        gapToSlash: slash.left - text.right,
        nextLeft: next?.left ?? 0,
        homeRight: text.left + 44,
        missed,
      };
    });
    // Design: "Home / Countries" is one inline run, so Home starts at the nav's left edge and a space (about 4 px) sits
    // between it and the slash.
    expect(Math.abs(m.textLeft - m.navLeft)).toBeLessThan(0.5);
    expect(m.gapToSlash).toBeLessThan(5.5);
    expect(m.missed).toBe(0);
    expect(m.homeRight).toBeLessThanOrEqual(m.nextLeft);
  });

  test("an Other countries chip opens that country's page", async ({ page }) => {
    const chips = page.getByRole("navigation", { name: "Other countries" }).getByRole("link");
    // Every published country but this one: three in the fixture (the design draws seven).
    await expect(chips).toHaveCount(3);
    const name = (await chips.first().textContent()) ?? "";
    await chips.first().click();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(`Remote tech jobs you can take from ${name}`);
  });

  test("the chips keep the design's 36 px pill, and the link around each is a 44 px tap target", async ({ page }) => {
    const chip = page.getByRole("navigation", { name: "Other countries" }).getByRole("link").first();
    await chip.scrollIntoViewIfNeeded();
    const link = await chip.boundingBox();
    const pill = await chip.locator("span").boundingBox();
    expect(Math.round(link?.height ?? 0)).toBe(44);
    // 36 px with Inter; the fallback font's taller `normal` line makes it 37-38 until v0-10's fonts land. Never 44.
    expect(pill?.height ?? 0).toBeGreaterThanOrEqual(36);
    expect(pill?.height ?? 0).toBeLessThan(41);
  });

  test("the breadcrumb is one design line, and every link's tap area is 44 px high (it holds at the tap-area edges)", async ({
    page,
  }) => {
    const crumbs = page.getByRole("navigation", { name: "Breadcrumb" });
    const nav = await crumbs.boundingBox();
    // The nav itself is one 14 px line (about 17 to 20 px); the 44 px tap areas overlap the space above and below it.
    expect(nav?.height ?? 99).toBeLessThan(24);
    for (const name of ["Home", "Countries"]) {
      const link = crumbs.getByRole("link", { name });
      const box = await link.boundingBox();
      const mid = (box?.y ?? 0) + (box?.height ?? 0) / 2;
      const left = (box?.x ?? 0) + 1;
      const hit = (y: number): Promise<boolean> =>
        link.evaluate(
          (el, [px, py]) =>
            document
              .elementFromPoint(px ?? 0, py ?? 0)
              ?.closest("a")
              ?.isSameNode(el) === true,
          [left, y],
        );
      expect(await hit(mid - 21)).toBe(true);
      expect(await hit(mid + 21)).toBe(true);
      expect(await hit(mid - 24)).toBe(false);
      expect(await hit(mid + 24)).toBe(false);
    }
  });

  test("a job type row opens that job type's page for this country", async ({ page }) => {
    const row = page.getByRole("link", { name: /^Design/ }).first();
    await expect(row).toHaveAttribute("href", "/en/tech-jobs/mexico/design");
    expect(Math.round((await row.boundingBox())?.height ?? 0)).toBeGreaterThanOrEqual(44);
    await row.click();
    await expect(page).toHaveURL(/\/en\/tech-jobs\/mexico\/design\/?$/);
  });

  test("11 more job types opens a list of chips; a chip opens its page; no Sales and other row", async ({ page }) => {
    const more = page.getByText("11 more job types");
    await more.click();
    const chip = page.locator("details").getByRole("link", { name: "Marketing" });
    await expect(chip).toBeVisible();
    await chip.click();
    await expect(page).toHaveURL(/\/en\/tech-jobs\/mexico\/marketing\/?$/);
    await page.goBack();
    await expect(page.getByText("Sales and other")).toHaveCount(0);
  });

  test(
    "the job type list opens with JavaScript off (a native details)",
    { tag: "@js-off-desktop" },
    async ({ browser }) => {
      const context = await browser.newContext({ javaScriptEnabled: false });
      const page = await context.newPage();
      await page.goto("/en/tech-jobs/mexico");
      const chip = page.locator("details").getByRole("link", { name: "Marketing" });
      await expect(chip).toBeHidden();
      await page.getByText("11 more job types").click();
      await expect(chip).toBeVisible();
      await context.close();
    },
  );

  test("the CTA buttons go to sign in and to Connect your AI", async ({ page }) => {
    await page.getByRole("link", { name: "Sign in with Google" }).click();
    await expect(page).toHaveURL(/\/en\/sign-in\/?$/);
    await page.goBack();
    await page.getByRole("link", { name: "Connect your AI" }).last().click();
    await expect(page).toHaveURL(/\/en\/connect\/?$/);
  });

  test("the stat cards sit four across on desktop and one per row on a phone, and nothing scrolls the page", async ({
    page,
  }) => {
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    const top = (text: string): Promise<number> =>
      page.getByText(text, { exact: true }).evaluate((el) => el.getBoundingClientRect().top);
    const first = await top("Open jobs eligible from Mexico");
    const second = await top("Publish a salary");
    if (isPhone(page)) {
      expect(second).toBeGreaterThan(first + 40);
    } else {
      expect(Math.abs(second - first)).toBeLessThan(2);
    }
  });
});

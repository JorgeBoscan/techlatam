// v1-40 FR-015 (maintainer's choice, 2026-12-18; no render draws it): a paused account's banner is pinned at the top of
// the viewport and the sticky header sits directly under it, offset by the banner's measured height (a wrapped sentence
// included). Anchors and focused controls scroll clear of both. An active account's header sticks at 0 as before.
import { expect, type Page, test } from "@playwright/test";

const PAGES = ["/en/settings", "/en/privacy-center"] as const;
// A page the server refuses for a paused account (anything but the two above): `PausedGate` shows the notice instead.
const REFUSED_PAGE = "/en/today";
const SCHEMES = ["light", "dark"] as const;

/** A short window, so every page scrolls far at both widths (the project's width is kept). */
async function shortWindow(page: Page): Promise<void> {
  await page.setViewportSize({ width: page.viewportSize()?.width ?? 390, height: 560 });
}

async function openPaused(page: Page, path: string): Promise<void> {
  await shortWindow(page);
  await page.addInitScript(() => {
    window.localStorage.setItem("tl.e2eAccountPaused", "1");
  });
  await page.goto(path);
  await expect(page.getByTestId("paused-banner")).toBeVisible();
  await page.waitForLoadState("networkidle");
  await page.evaluate(() => document.fonts.ready);
}

interface Geometry {
  readonly scrollY: number;
  readonly scrollable: number;
  readonly bannerTop: number;
  readonly bannerBottom: number;
  readonly headerTop: number;
  readonly headerBottom: number;
  readonly overflowX: boolean;
}

async function scrollToBottomAndMeasure(page: Page): Promise<Geometry> {
  await page.evaluate(() => {
    window.scrollTo(0, document.documentElement.scrollHeight);
  });
  await page.waitForFunction(() => window.scrollY > 0);
  return page.evaluate(() => {
    const rect = (el: Element | null): DOMRect => (el ?? document.body).getBoundingClientRect();
    const banner = rect(document.querySelector('[data-testid="paused-banner"]'));
    const header = rect(document.querySelector("header"));
    const root = document.documentElement;
    return {
      scrollY: window.scrollY,
      scrollable: root.scrollHeight - root.clientHeight,
      bannerTop: banner.top,
      bannerBottom: banner.bottom,
      headerTop: header.top,
      headerBottom: header.bottom,
      overflowX: root.scrollWidth > root.clientWidth,
    };
  });
}

// FR-001 (v1-42): the banner's text starts where the header's content starts (the logo), not 24 px further in.
async function leftEdges(page: Page): Promise<{ banner: number; logo: number }> {
  return page.evaluate(() => {
    const left = (selector: string): number => document.querySelector(selector)?.getBoundingClientRect().left ?? -1;
    return { banner: left('[data-testid="paused-banner"] p'), logo: left("header a") };
  });
}

function expectPinned(g: Geometry): void {
  expect(g.scrollY, "the page scrolled").toBeGreaterThan(200);
  expect(g.bannerTop, "banner at the top of the viewport").toBeCloseTo(0, 0);
  expect(g.bannerBottom, "banner has a height").toBeGreaterThan(20);
  expect(Math.abs(g.headerTop - g.bannerBottom), "header directly under the banner").toBeLessThanOrEqual(1);
  expect(g.overflowX, "no horizontal scroll").toBe(false);
}

for (const scheme of SCHEMES) {
  for (const path of PAGES) {
    test(`paused, ${scheme}, ${path}: scrolled to the bottom, the banner is at the top and the header right under it`, async ({
      page,
    }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await openPaused(page, path);
      expectPinned(await scrollToBottomAndMeasure(page));
    });
  }

  test(`paused, ${scheme}: the banner text lines up with the header's logo (${PAGES.join(", ")})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    for (const path of PAGES) {
      await openPaused(page, path);
      const edges = await leftEdges(page);
      expect(edges.logo, `the logo is on screen on ${path}`).toBeGreaterThan(0);
      expect(
        Math.abs(edges.banner - edges.logo),
        `${path}: banner ${String(edges.banner)}, logo ${String(edges.logo)}`,
      ).toBeLessThanOrEqual(2);
      expectPinned(await scrollToBottomAndMeasure(page));
    }
  });

  test(`paused, ${scheme}, ${REFUSED_PAGE}: the notice sits under the pinned banner and header`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await openPaused(page, REFUSED_PAGE);
    const notice = page.getByTestId("paused-notice");
    await expect(notice).toBeVisible();
    await expect(page.getByTestId("paused-banner")).toBeVisible();
    const g = await scrollToBottomAndMeasure(page);
    expect(g.bannerTop, "banner at the top of the viewport").toBeCloseTo(0, 0);
    expect(Math.abs(g.headerTop - g.bannerBottom), "header directly under the banner").toBeLessThanOrEqual(1);
    expect(g.overflowX, "no horizontal scroll").toBe(false);
    // The notice's heading, centred in the window, is what a person sees there: not the banner, not the header.
    const covered = await notice.getByRole("heading").evaluate((el) => {
      el.scrollIntoView({ block: "center" });
      const box = el.getBoundingClientRect();
      const hit = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2);
      return {
        top: box.top,
        headerBottom: document.querySelector("header")?.getBoundingClientRect().bottom ?? 0,
        inside: el.contains(hit),
      };
    });
    expect(covered.inside, "the heading is what is on screen at its own centre").toBe(true);
    expect(covered.top, "the heading is below the header").toBeGreaterThanOrEqual(covered.headerBottom);
    const edges = await leftEdges(page);
    expect(Math.abs(edges.banner - edges.logo), "banner text and logo share an edge").toBeLessThanOrEqual(2);
  });

  test(`paused, ${scheme}: a wrapping banner (360 px, Portuguese) still has the header right under it`, async ({
    page,
  }) => {
    await page.emulateMedia({ colorScheme: scheme });
    await page.setViewportSize({ width: 360, height: 560 });
    await openPaused(page, "/pt/settings");
    const lineHeight = 14 * 1.6;
    const sentence = await page.getByTestId("paused-banner").locator("p").boundingBox();
    expect(sentence?.height ?? 0, "the sentence wraps to two lines or more").toBeGreaterThan(lineHeight * 1.5);
    expectPinned(await scrollToBottomAndMeasure(page));
  });
}

test("paused: an anchor and a focused control land clear of the banner and the header", async ({ page }) => {
  await openPaused(page, "/en/settings");
  await page.evaluate(() => {
    window.location.hash = "#data-rights";
  });
  await page.waitForFunction(() => window.scrollY > 0);
  const anchor = await page.evaluate(() => ({
    target: document.getElementById("data-rights")?.getBoundingClientRect().top ?? -1,
    header: document.querySelector("header")?.getBoundingClientRect().bottom ?? 0,
  }));
  expect(anchor.target, "the anchor's top is below the header's bottom (1 px of rounding)").toBeGreaterThanOrEqual(
    anchor.header - 1,
  );

  // A control scrolled to 20 px under the banner, so the header covers it, then focused from the keyboard: the browser
  // must bring it clear of both (the banner alone is not enough).
  await page.keyboard.press("Tab");
  const focus = await page.evaluate(() => {
    const control = document.querySelector<HTMLElement>(
      "main :is(button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]))",
    );
    const banner = document.querySelector('[data-testid="paused-banner"]')?.getBoundingClientRect().bottom ?? 0;
    window.scrollBy(0, (control?.getBoundingClientRect().top ?? 0) - banner - 20);
    control?.focus();
    return {
      top: control?.getBoundingClientRect().top ?? -1,
      header: document.querySelector("header")?.getBoundingClientRect().bottom ?? 0,
    };
  });
  expect(focus.top, "the focused control's top is below the header's bottom (1 px of rounding)").toBeGreaterThanOrEqual(
    focus.header - 1,
  );
});

test("active: the header sticks at the top with no banner and no offset", async ({ page }) => {
  await shortWindow(page);
  await page.goto("/en/settings");
  await expect(page.locator("main")).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expect(page.getByTestId("paused-banner")).toHaveCount(0);
  await page.evaluate(() => {
    window.scrollTo(0, document.documentElement.scrollHeight);
  });
  await page.waitForFunction(() => window.scrollY > 0);
  expect(await page.evaluate(() => document.querySelector("header")?.getBoundingClientRect().top)).toBeCloseTo(0, 0);
  expect(await page.evaluate(() => document.documentElement.style.getPropertyValue("--tl-banner-h"))).toBe("");
});

interface BannerShift {
  readonly bannerAt: number;
  readonly shifts: readonly { at: number; value: number; nodes: string[] }[];
}

// The banner never moves the page after it has painted: no layout-shift entry (outside a user's input) is recorded
// from the moment the banner is on screen, whatever it shifts (the header, the content below).
test("paused: the banner appearing causes no layout shift (CLS contribution 0)", async ({ page }) => {
  await page.addInitScript(() => {
    window.localStorage.setItem("tl.e2eAccountPaused", "1");
    window.localStorage.setItem("tl.e2eSessionDelayMs", "600"); // the session arrives after the shell is painted
    const found: { bannerAt: number; shifts: { at: number; value: number; nodes: string[] }[] } = {
      bannerAt: -1,
      shifts: [],
    };
    (window as unknown as { __banner: typeof found }).__banner = found;
    new PerformanceObserver((list) => {
      for (const entry of list.getEntries() as unknown as {
        startTime: number;
        value: number;
        hadRecentInput: boolean;
        sources: { node: Element | null }[];
      }[]) {
        if (entry.hadRecentInput) continue;
        found.shifts.push({
          at: entry.startTime,
          value: entry.value,
          nodes: entry.sources.map((s) => (s.node ? s.node.nodeName.toLowerCase() : "?")),
        });
      }
    }).observe({ type: "layout-shift", buffered: true });
    new MutationObserver(() => {
      if (found.bannerAt < 0 && document.querySelector('[data-testid="paused-banner"]'))
        found.bannerAt = performance.now();
    }).observe(document, { childList: true, subtree: true });
  });
  await page.goto("/en/settings");
  await expect(page.getByTestId("paused-banner")).toBeVisible();
  await page.waitForLoadState("networkidle");
  // Two frames after the banner is there, so a shift it caused has been reported.
  await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
  const result = await page.evaluate(() => (window as unknown as { __banner: BannerShift }).__banner);
  expect(result.bannerAt).toBeGreaterThan(0);
  test.info().annotations.push({ type: "shifts", description: JSON.stringify(result) });
  const after = result.shifts.filter((s) => s.at >= result.bannerAt - 50);
  expect(after, JSON.stringify(result)).toEqual([]);
});

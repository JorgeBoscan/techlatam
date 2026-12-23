// The landing reveal on scroll (mission v1-20; docs/design/pages/landing-reveal-mock.dc.html): each block is hidden
// only after the browser has taken over (`html.rv-ready`), reveals once, and is never left hidden. These specs scroll
// the page the way a visitor does and never add a class themselves: the end state is the page's own.
import { type Browser, expect, type Page, test } from "@playwright/test";

const TARGETS = "[data-reveal]";
const PHONE = { width: 390, height: 844 } as const;
const DESKTOP = { width: 1440, height: 900 } as const;

// Every test sets its own viewport, so it only needs one of the two Playwright projects.
/* eslint-disable sonarjs/no-skipped-tests -- viewport is set explicitly per test below (same as a11y.spec.ts). */
// eslint-disable-next-line no-empty-pattern -- Playwright parses this signature at runtime.
test.beforeEach(({}, testInfo) => {
  test.skip(testInfo.project.name !== "desktop", "viewport is set explicitly per test below");
});
/* eslint-enable sonarjs/no-skipped-tests -- see above. */

/** Scrolls from the top to the bottom in steps, with short waits so the observer and the transitions run. */
async function scrollThrough(page: Page, onStep?: () => Promise<void>): Promise<void> {
  const step = Math.round((page.viewportSize()?.height ?? 800) / 2);
  for (let i = 0; i < 80; i += 1) {
    const atBottom = await page.evaluate((by) => {
      window.scrollBy(0, by);
      return window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 1;
    }, step);
    // eslint-disable-next-line sonarjs/no-fixed-wait-in-tests -- the observer's callbacks and the transitions are not observable from the DOM.
    await page.waitForTimeout(100);
    await onStep?.();
    if (atBottom) {
      return;
    }
  }
}

/** The marked blocks that are not fully shown: opacity other than 1 or a transform. */
const notShown = (page: Page): Promise<string[]> =>
  page.$$eval(TARGETS, (els) =>
    els
      .filter((el) => {
        const style = getComputedStyle(el);
        return style.opacity !== "1" || style.transform !== "none";
      })
      .map(
        (el) => `${el.tagName.toLowerCase()}[${el.getAttribute("data-reveal") ?? ""}] ${el.textContent.slice(0, 30)}`,
      ),
  );

/** Every marked block is at opacity 1 with no transform (a transition may still need up to ~1.2 s to end). */
async function expectAllShown(page: Page): Promise<void> {
  expect(await page.locator(TARGETS).count()).toBeGreaterThan(0);
  await expect.poll(() => notShown(page), { timeout: 4000 }).toEqual([]);
}

/** Every marked block above the viewport is at opacity 1 with no transform once its transition has ended. */
async function expectAllShownAbove(page: Page): Promise<void> {
  await expect
    .poll(() =>
      page.$$eval(
        TARGETS,
        (els) =>
          els.filter((el) => {
            const style = getComputedStyle(el);
            return el.getBoundingClientRect().bottom <= 0 && (style.opacity !== "1" || style.transform !== "none");
          }).length,
      ),
    )
    .toBe(0);
}

async function toggleTheme(page: Page): Promise<void> {
  if (page.viewportSize()?.width !== DESKTOP.width) {
    await page.getByRole("button", { name: "Open menu" }).click();
  }
  await page.getByRole("button", { name: "Switch light or dark theme" }).filter({ visible: true }).first().click();
}

async function switchToSpanish(page: Page): Promise<void> {
  if (page.viewportSize()?.width === DESKTOP.width) {
    await page.getByRole("button", { name: "Language" }).click();
    await page.getByRole("option", { name: "Español" }).click();
  } else {
    await page.getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("combobox", { name: "Language" }).selectOption("es");
  }
  await expect(page).toHaveURL(/\/es$/);
}

async function openLanding(page: Page, size: { width: number; height: number }, path = "/en"): Promise<void> {
  await page.setViewportSize(size);
  await page.goto(path);
  await expect(page.locator("html")).toHaveClass(/rv-ready/);
}

async function freshPage(browser: Browser, options: Parameters<Browser["newContext"]>[0]): Promise<Page> {
  const context = await browser.newContext({
    baseURL: `http://127.0.0.1:${process.env["E2E_PORT"] ?? "4310"}`,
    ...options,
  });
  return context.newPage();
}

test.describe("the end state, reached by scrolling (nothing forced)", () => {
  for (const size of [PHONE, DESKTOP]) {
    const label = `${String(size.width)}x${String(size.height)}`;

    test(`${label}: after a scroll through the page every block is shown`, async ({ page }) => {
      await openLanding(page, size);
      await scrollThrough(page);
      await expectAllShown(page);
    });

    test(`${label}: a theme switch hides nothing again`, async ({ page }) => {
      await openLanding(page, size);
      await scrollThrough(page);
      await expectAllShown(page);
      await toggleTheme(page);
      await expectAllShown(page);
      await expect(page.locator(".rv-in")).toHaveCount(await page.locator(TARGETS).count());
    });

    test(`${label}: a language switch ends with every block shown`, async ({ page }) => {
      await openLanding(page, size);
      await scrollThrough(page);
      await switchToSpanish(page);
      await expect(page.locator("html")).toHaveClass(/rv-ready/);
      await scrollThrough(page);
      await expectAllShown(page);
    });
  }
});

test.describe("never hidden without the client", () => {
  test(
    "JavaScript off: every block is shown and the page hides nothing by itself (FR-006)",
    { tag: "@js-off-desktop" },
    async ({ browser }) => {
      const page = await freshPage(browser, { javaScriptEnabled: false, viewport: DESKTOP });
      await page.goto("/en");
      await expectAllShown(page);
      await expect(page.locator("html")).not.toHaveClass(/rv-ready/);
      const html = await (await page.request.get("/en")).text();
      const tags = [...html.matchAll(/<[^<>]+>/g)].map((m) => m[0]);
      expect(tags.filter((tag) => tag.includes("data-reveal") && tag.includes("opacity"))).toEqual([]);
      expect(html).not.toContain("rv-ready");
      await page.context().close();
    },
  );

  test("reduced motion: shown at once, no transition, before and after scrolling (FR-007)", async ({ browser }) => {
    const page = await freshPage(browser, { reducedMotion: "reduce", viewport: PHONE });
    await page.goto("/en");
    const quiet = async (): Promise<void> => {
      await expectAllShown(page);
      await expect(page.locator("html")).not.toHaveClass(/rv-ready/);
      const running = await page.evaluate(() => document.getAnimations().filter((a) => a instanceof CSSTransition));
      expect(running).toHaveLength(0);
    };
    await quiet();
    await scrollThrough(page, quiet);
    await page.context().close();
  });

  test("a jump to the bottom leaves no block hidden above the viewport (fast scroll)", async ({ page }) => {
    await openLanding(page, PHONE);
    await page.evaluate(() => {
      window.scrollTo(0, document.documentElement.scrollHeight);
    });
    await expect
      .poll(() =>
        page.$$eval(
          TARGETS,
          (els) => els.filter((el) => el.getBoundingClientRect().bottom <= 0 && !el.classList.contains("rv-in")).length,
        ),
      )
      .toBe(0);
  });

  // A block that is below the viewport when the observer starts reports "not intersecting"; a jump past it keeps it
  // "not intersecting", and an IntersectionObserver sends nothing for that, so only the observer's own scroll check
  // reveals it. Waiting for the first reveal means the observer has started and recorded every block's state.
  test("a jump to the bottom after the observer has started leaves no block hidden above the viewport", async ({
    page,
  }) => {
    await openLanding(page, PHONE);
    await expect(page.locator(`${TARGETS}.rv-in`)).not.toHaveCount(0);
    await page.evaluate(() => {
      window.scrollTo(0, document.documentElement.scrollHeight);
    });
    await expect
      .poll(() =>
        page.$$eval(
          TARGETS,
          (els) => els.filter((el) => el.getBoundingClientRect().bottom <= 0 && !el.classList.contains("rv-in")).length,
        ),
      )
      .toBe(0);
    await expectAllShownAbove(page);
  });

  test("a landing at /en#countries shows what is above at once and reveals what is in view (FR-008)", async ({
    page,
  }) => {
    await openLanding(page, DESKTOP, "/en#countries");
    await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(1000);
    // The observer marks what is above in its own task after the jump: wait for that, then read at once, so a block
    // that came in with a transition (not at once) still fails the check below.
    // Poll faster than the 0.6 s transition (the default intervals grow to 1 s), so a fading block cannot slip past.
    await expect
      .poll(
        () =>
          page.$$eval(
            TARGETS,
            (els) =>
              els.filter((el) => el.getBoundingClientRect().bottom <= 0 && !el.classList.contains("rv-in")).length,
          ),
        { intervals: [50] },
      )
      .toBe(0);
    const above = await page.$$eval(TARGETS, (els) =>
      els
        .filter((el) => el.getBoundingClientRect().bottom <= 0)
        .map((el) => ({
          shown: el.classList.contains("rv-in") && getComputedStyle(el).opacity === "1",
          moving: el.getAnimations().length,
        })),
    );
    expect(above.length).toBeGreaterThan(5);
    expect(above.every((a) => a.shown && a.moving === 0)).toBe(true);
    await expect
      .poll(() => page.locator("#countries [data-reveal]:not(.rv-in)").count())
      .toBeLessThan(await page.locator("#countries [data-reveal]").count());
    await expect(page.locator("#countries [data-reveal='right']")).toHaveClass(/rv-in/);
  });
});

test.describe("scroll reveal", () => {
  test("the hero comes in on load, with the delays of the design (FR-004)", async ({ page }) => {
    await openLanding(page, DESKTOP);
    const hero = page.locator("main section").first().locator(TARGETS);
    await expect(hero).toHaveCount(6);
    await expect(page.locator(`${TARGETS}.rv-in`)).not.toHaveCount(0, { timeout: 1500 });
    await expect(hero.first()).toHaveClass(/rv-in/, { timeout: 1500 });
    const marks = await hero.evaluateAll((els) =>
      els.map(
        (el) =>
          `${el.getAttribute("data-reveal") ?? ""}:${getComputedStyle(el).getPropertyValue("--reveal-delay").trim()}`,
      ),
    );
    expect(marks).toEqual(["up:0ms", "up:100ms", "up:200ms", "up:300ms", "up:400ms", "fade:250ms"]);
    await expect(page.locator("header, footer").locator(TARGETS)).toHaveCount(0);
    await expect(page.locator("#countries > svg").locator("xpath=ancestor-or-self::*[@data-reveal]")).toHaveCount(0);
  });

  for (const { size, up, right, duration } of [
    { size: PHONE, up: "matrix(1, 0, 0, 1, 0, 24)", right: "matrix(1, 0, 0, 1, -24, 0)", duration: "0.5s" },
    { size: DESKTOP, up: "matrix(1, 0, 0, 1, 0, 40)", right: "matrix(1, 0, 0, 1, -48, 0)", duration: "0.6s, 0.6s" },
  ]) {
    test(`${String(size.width)}px: a block below the fold waits hidden, comes in once and stays (FR-001..003)`, async ({
      page,
    }) => {
      await openLanding(page, size);
      const card = page.locator("#faq details").last();
      const heading = page.locator("#faq h2");
      await expect(card).toHaveCSS("opacity", "0");
      await expect(card).toHaveCSS("transform", up);
      await expect(heading).toHaveCSS("transform", right);
      await expect(card).toHaveCSS("transition-duration", duration);
      await card.scrollIntoViewIfNeeded();
      await expect(card).toHaveClass(/rv-in/);
      await expect(card).toHaveCSS("opacity", "1");
      await expect(card).toHaveCSS("transform", "none");
      // Away and back: it stays shown, sampled on the way.
      const stillShown = async (): Promise<void> => {
        expect(
          await card.evaluate((el) => `${String(el.classList.contains("rv-in"))} ${getComputedStyle(el).opacity}`),
        ).toBe("true 1");
      };
      await page.evaluate(() => {
        window.scrollTo(0, 0);
      });
      await stillShown();
      await scrollThrough(page, stillShown);
      await stillShown();
    });
  }

  test("at 390 px no reveal delay is above 150 ms, although some are declared longer (FR-007)", async ({ page }) => {
    await openLanding(page, PHONE);
    // The computed delay is a list ("0.15s, 0.15s": one per transitioned property); the declared one is the custom property.
    // Polled, not read once: the page's styles and the reveal's own class settle after the load.
    await expect
      .poll(() =>
        page.evaluate((selector) => {
          const ms = (value: string): number[] =>
            value.split(",").map((part) => (part.includes("ms") ? parseFloat(part) : parseFloat(part) * 1000));
          const targets = [...document.querySelectorAll<HTMLElement>(selector)];
          const declared = targets.map((el) => parseFloat(getComputedStyle(el).getPropertyValue("--reveal-delay")));
          const computed = targets.flatMap((el) => ms(getComputedStyle(el).transitionDelay));
          // Not vacuous: the cap, and not the markup, is what keeps the phone at 150 ms.
          return { declaredAbove150: Math.max(...declared) > 150, computedAtMost150: Math.max(...computed) <= 150 };
        }, TARGETS),
      )
      .toEqual({ declaredAbove150: true, computedAtMost150: true });
  });

  test("the sticky header keeps sticking after a long scroll (FR-010)", async ({ page }) => {
    await openLanding(page, DESKTOP);
    await page.evaluate(() => {
      window.scrollBy(0, 1500);
    });
    await expect
      .poll(() =>
        page
          .locator("header")
          .first()
          .evaluate((el) => el.getBoundingClientRect().top),
      )
      .toBe(0);
  });
});

test.describe("no sideways scroll (NFR-001)", () => {
  for (const width of [360, 390, 768, 1280]) {
    test(`${String(width)} px wide: the page is never wider than the window while it is scrolled`, async ({ page }) => {
      await openLanding(page, { width, height: 844 });
      const fits = async (): Promise<void> => {
        const [scrollWidth, inner] = await page.evaluate(() => [
          document.documentElement.scrollWidth,
          window.innerWidth,
        ]);
        expect(scrollWidth).toBe(inner);
      };
      await fits();
      await scrollThrough(page, fits);
      await fits();
      await expectAllShown(page);
      await expect(page.locator(".rv-in")).toHaveCount(await page.locator(TARGETS).count());
    });
  }
});

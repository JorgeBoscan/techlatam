// v1-67 (after v1-64): the countries index, the landing countries strip and the Coverage page ship with their
// build-time HTML and, after hydration, draw again from the same-origin `/v1/public/countries` and
// `/v1/public/coverage` when the answer is valid and strictly newer than the document the build used. The e2e static
// server has neither path (404), so every test mocks them with page.route; the 404 itself is the "no answer" case.
// Runs at 390x844 and 1440x900 (the two projects).
import { type Browser, expect, type Page, type Route, test, type TestInfo } from "@playwright/test";

import { lowContrast } from "../design/lib/contrast";
import { expectTouchTargets } from "../helpers";
import {
  COUNTRIES,
  COUNTRIES_PATH,
  COVERAGE,
  COVERAGE_PATH,
  moreCountries,
  newerCountries,
  newerCoverage,
  noNumbers,
  numbersOnly,
  reshaped,
  serve,
} from "../helpers/live-answers";

const json = (route: Route, body: string): Promise<void> =>
  route.fulfill({ status: 200, contentType: "application/json", body });

/** The answers that must leave the page as built; `body` is a valid, newer answer for the same path. */
const failing = (body: string, invalid: string): Record<string, (route: Route) => Promise<void>> => ({
  "404": (route) => route.fulfill({ status: 404, contentType: "text/html", body: "<html>not found</html>" }),
  "500": (route) => route.fulfill({ status: 500, contentType: "application/json", body: "{}" }),
  aborted: (route) => route.abort("failed"),
  "not JSON": (route) => json(route, "<html>"),
  "invalid document": (route) => json(route, invalid),
  // A valid and newer answer that arrives after the page's 3 seconds is thrown away.
  "slower than 3 s": async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 3500));
    await json(route, body).catch(() => undefined);
  },
});

const LAYOUT_SHIFT = `
  window.__cls = 0;
  new PerformanceObserver((list) => {
    for (const e of list.getEntries()) { if (!e.hadRecentInput) window.__cls += e.value; }
  }).observe({ type: "layout-shift", buffered: true });
`;
const HYDRATION = /hydrat|did not match|#418|#419|#422|#423|#425/i;

/** Gives late layout shifts and a late answer time to show up. */
const settle = (page: Page, ms = 600): Promise<unknown> =>
  page.evaluate(`new Promise((resolve) => setTimeout(resolve, ${String(ms)}))`);
const cls = (page: Page): Promise<number> => page.evaluate<number>("window.__cls");

/**
 * The three collapses the maintainer accepted a CLS above 0.1 for (2026-12-24, DECISIONS "v1-67 ... layout shift"): a
 * whole part of the page vanishes or a row appears, so what is below it moves by the part's own height. Every other
 * shape-changing swap stays under 0.1.
 */
const COLLAPSES = [
  "coverage empties",
  "coverage drops its countries card and stat",
  "landing strip gains a row",
] as const;

// A loose ceiling (measured 0.17 to 0.20 on 2026-12-24): a collapse that gets much worse still fails.
const MAX_COLLAPSE_CLS = 0.3;

/** Measures the shift of a named collapse, reports it (annotation and console) and checks the case is one of the three. */
async function expectCollapse(page: Page, testInfo: TestInfo, kind: (typeof COLLAPSES)[number]): Promise<number> {
  expect(COLLAPSES).toContain(kind);
  const shift = await cls(page);
  const text = `${kind} ${String(page.viewportSize()?.width)}px: ${String(shift)}`;
  testInfo.annotations.push({ type: "cls", description: text });
  console.warn(`CLS (accepted collapse) ${text}`);
  expect(Number.isFinite(shift)).toBe(true);
  expect(shift).toBeLessThan(MAX_COLLAPSE_CLS);
  return shift;
}

/** Console errors and warnings that look like a hydration mismatch. */
function watchHydration(page: Page): string[] {
  const found: string[] = [];
  page.on("console", (m) => {
    if ((m.type() === "error" || m.type() === "warning") && HYDRATION.test(m.text())) found.push(m.text());
  });
  page.on("pageerror", (e) => {
    if (HYDRATION.test(e.message)) found.push(e.message);
  });
  return found;
}

async function noScriptHtml(browser: Browser, url: string): Promise<string> {
  const context = await browser.newContext({ javaScriptEnabled: false });
  try {
    const page = await context.newPage();
    await page.goto(url);
    return await page.locator("main").innerHTML();
  } finally {
    await context.close();
  }
}

/** Marks every node matching `selector` so a later `kept` can tell a remount (the mark is gone) from an update. */
const mark = (page: Page, selector: string): Promise<number> =>
  page.locator(selector).evaluateAll((els) => {
    for (const el of els) (el as unknown as { __kept: boolean }).__kept = true;
    return els.length;
  });
const kept = (page: Page, selector: string): Promise<number> =>
  page
    .locator(selector)
    .evaluateAll((els) => els.filter((el) => (el as unknown as { __kept?: boolean }).__kept === true).length);

/** `[top, height]` of each element matching `selector`, in document coordinates (layout, so a reveal's transform doesn't count). */
const boxes = (page: Page, selector: string): Promise<number[][]> =>
  page.locator(selector).evaluateAll((els) =>
    els.map((el) => {
      const r = el.getBoundingClientRect();
      return [r.y + window.scrollY, r.height].map(Math.round);
    }),
  );

/** Which of `before` moved or changed height: `[index, dy, dheight]`. */
async function moved(page: Page, selector: string, before: number[][]): Promise<number[][]> {
  const after = await boxes(page, selector);
  return before.flatMap(([y, h], i) => {
    // eslint-disable-next-line security/detect-object-injection -- i indexes the array being mapped
    const [y2, h2] = after[i] ?? [y, h];
    const [dy, dh] = [(y2 ?? 0) - (y ?? 0), (h2 ?? 0) - (h ?? 0)];
    return dy === 0 && dh === 0 ? [] : [[i, dy, dh]];
  });
}

/** Holds the answer until `release()`; counts the requests to `path`. */
async function hold(page: Page, path: string, body: string): Promise<{ release: () => void; asked: () => number }> {
  let release: () => void = () => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  let asked = 0;
  await page.route(`**${path}`, async (route) => {
    asked += 1;
    await gate;
    await json(route, body);
  });
  return { release, asked: () => asked };
}

// The index and the landing strip: where the cards are, their links, and what is below them.
const PAGES = [
  {
    name: "index",
    path: "/en/countries",
    scope: "main",
    cards: "main a[href^='/en/tech-jobs/']",
    blocks: "main > div > *",
  },
  {
    name: "landing",
    path: "/en",
    scope: "#countries",
    cards: "#countries a[href^='/en/tech-jobs/']",
    blocks: "#countries, #countries ~ *",
  },
] as const;

/** The landing's cards are marked for the scroll reveal: bring them in, as a visitor scrolling would, before measuring. */
async function reveal(page: Page, name: string): Promise<void> {
  if (name === "landing") {
    await page.locator("#countries").scrollIntoViewIfNeeded();
    await expect(page.locator("#countries [data-reveal]:not(.rv-in)")).toHaveCount(0);
  }
}

for (const { name, path, scope, cards, blocks } of PAGES) {
  test.describe(`${name} live answer`, () => {
    test("a numbers-only answer updates the figures in place: same nodes, nothing moves, one request", async ({
      page,
    }) => {
      await page.addInitScript(LAYOUT_SHIFT);
      const hydration = watchHydration(page);
      const answer = await hold(page, COUNTRIES_PATH, newerCountries(numbersOnly));
      await page.goto(path);
      await reveal(page, name);
      const before = await page.locator(scope).innerText();
      const marked = await mark(page, cards);
      expect(marked).toBe(4);
      const top = await boxes(page, blocks);
      const below = await boxes(page, cards);
      await page.evaluate("window.__cls = 0");
      answer.release();
      await expect(page.locator(cards).first()).toContainText("204");
      await settle(page);
      expect(await page.locator(scope).innerText()).not.toBe(before);
      expect(await kept(page, cards)).toBe(marked); // the same nodes, updated in place
      expect(await moved(page, blocks, top)).toEqual([]);
      expect(await moved(page, cards, below)).toEqual([]);
      expect(await cls(page)).toBeLessThan(0.01);
      expect(answer.asked()).toBe(1);
      expect(hydration).toEqual([]);
    });

    test("a reshaped answer changes membership and order, and shows a country with no page as text", async ({
      page,
    }) => {
      await page.addInitScript(LAYOUT_SHIFT);
      const hydration = watchHydration(page);
      const answer = await hold(page, COUNTRIES_PATH, newerCountries(reshaped));
      await page.goto(path);
      await reveal(page, name);
      await page.evaluate("window.__cls = 0");
      answer.release();
      const area = page.locator(scope);
      await expect(area).toContainText("Atlantis");
      await settle(page);
      // Atlantis (300, no page: text), Mexico (142), Chile (25), Argentina (21); Brazil and Colombia are gone.
      const hrefs = await page.locator(cards).evaluateAll((els) => els.map((el) => el.getAttribute("href")));
      expect(hrefs).toEqual(["/en/tech-jobs/mexico", "/en/tech-jobs/chile", "/en/tech-jobs/argentina"]);
      const atlantis = area.getByText("Atlantis", { exact: true });
      await expect(atlantis).toHaveCount(1);
      expect(await atlantis.evaluate((el) => (el.closest("a") === null ? el.closest("div")?.tagName : "A"))).toBe(
        "DIV",
      );
      await expect(area.getByText("Brazil")).toHaveCount(0);
      expect(await cls(page)).toBeLessThan(0.1);
      expect(answer.asked()).toBe(1);
      expect(hydration).toEqual([]);
    });

    test("an answer without numbers swaps the cards for the 'no numbers' card (index) or removes the band (landing)", async ({
      page,
    }) => {
      await page.addInitScript(LAYOUT_SHIFT);
      await page.route(`**${COUNTRIES_PATH}`, (route) => json(route, newerCountries(noNumbers)));
      await page.goto(path);
      if (name === "index") {
        await expect(page.locator("main")).toContainText("No numbers yet");
        await expect(page.locator(cards)).toHaveCount(0);
      } else {
        await expect(page.locator("#countries")).toHaveCount(0);
      }
      await settle(page);
      // Not one of the three accepted collapses: the swap stays under the 0.1 limit.
      expect(await cls(page)).toBeLessThan(0.1);
    });

    test("an answer that adds countries swaps the cards in place; the landing strip gaining a row is an accepted collapse", async ({
      page,
    }, testInfo) => {
      await page.addInitScript(LAYOUT_SHIFT);
      const answer = await hold(page, COUNTRIES_PATH, newerCountries(moreCountries));
      await page.goto(path);
      await reveal(page, name);
      await page.evaluate("window.__cls = 0");
      answer.release();
      await expect(page.locator(scope)).toContainText("Atlantis");
      await settle(page);
      if (name === "landing") {
        await expectCollapse(page, testInfo, "landing strip gains a row");
      } else {
        expect(await cls(page)).toBeLessThan(0.1);
      }
    });

    for (const [kind, response] of Object.entries({
      ...failing(newerCountries(numbersOnly), JSON.stringify({ version: 1 })),
      "equal date": (route: Route) => json(route, JSON.stringify(COUNTRIES)),
      "older date": (route: Route) => json(route, newerCountries(numbersOnly, "2026-10-01")),
    })) {
      test(`an answer that does not apply (${kind}) leaves the page as built`, async ({ page, browser, baseURL }) => {
        await page.addInitScript(LAYOUT_SHIFT);
        const hydration = watchHydration(page);
        let asked = 0;
        await page.route(`**${COUNTRIES_PATH}`, async (route) => {
          asked += 1;
          await response(route);
        });
        await page.goto(path);
        await expect.poll(() => asked).toBe(1);
        const mutations = await page.evaluate((sel) => {
          const scope = document.querySelector(sel) ?? document.body;
          const log: string[] = [];
          new MutationObserver((list) => {
            for (const m of list) if (m.attributeName !== "class") log.push(m.type);
          }).observe(scope, { childList: true, characterData: true, attributes: true, subtree: true });
          (window as unknown as { __mutations: string[] }).__mutations = log;
          return log.length;
        }, scope);
        expect(mutations).toBe(0);
        await settle(page, kind === "slower than 3 s" ? 4000 : 600);
        expect(await page.evaluate(() => (window as unknown as { __mutations: string[] }).__mutations)).toEqual([]);
        if (name === "index") {
          const built = await noScriptHtml(browser, new URL(path, baseURL).href);
          expect(await page.locator("main").innerHTML()).toBe(built);
        }
        expect(await cls(page)).toBeLessThan(0.1);
        expect(hydration).toEqual([]);
        await expect(page.locator('main [role="alert"], main .animate-spin')).toHaveCount(0);
      });
    }
  });
}

test.describe("coverage live answers", () => {
  const PATH = "/en/coverage";

  test("a numbers-only coverage answer updates the date, total, boards and companies in place, nothing moves", async ({
    page,
  }) => {
    await page.addInitScript(LAYOUT_SHIFT);
    const hydration = watchHydration(page);
    const coverage = await hold(
      page,
      COVERAGE_PATH,
      newerCoverage((f) => {
        f.total_open_jobs += 9;
        for (const b of f.boards) b.open_jobs += 1;
        for (const c of f.companies) c.open_jobs += 1;
      }),
    );
    const countries = await hold(page, COUNTRIES_PATH, newerCountries(numbersOnly));
    await page.goto(PATH);
    await expect.poll(() => [coverage.asked(), countries.asked()]).toEqual([1, 1]);
    const selector = "main li, main [class*='rounded-[18px]'], main > div > *";
    const marked = await mark(page, selector);
    const top = await boxes(page, selector);
    await page.evaluate("window.__cls = 0");
    coverage.release();
    countries.release();
    await expect(page.locator("main")).toContainText("Last update 12/1/2026");
    await expect(page.locator("main")).toContainText("560");
    await expect(page.locator("main")).toContainText("204 jobs");
    await settle(page);
    expect(await kept(page, selector)).toBe(marked);
    expect(await moved(page, selector, top)).toEqual([]);
    expect(await cls(page)).toBeLessThan(0.01);
    expect([coverage.asked(), countries.asked()]).toEqual([1, 1]);
    expect(hydration).toEqual([]);
  });

  test("a coverage answer with a new company and one board fewer changes the rows; the layout shift stays under 0.1", async ({
    page,
  }) => {
    await page.addInitScript(LAYOUT_SHIFT);
    const hydration = watchHydration(page);
    const answer = await hold(
      page,
      COVERAGE_PATH,
      newerCoverage((f) => {
        f.companies.unshift({ name: "Zephyr Test Co", open_jobs: 99 });
        f.boards = f.boards.filter((b) => b.key !== "gem");
      }),
    );
    await page.goto(PATH);
    await expect.poll(() => answer.asked()).toBe(1);
    await page.evaluate("window.__cls = 0");
    answer.release();
    await expect(page.locator("main")).toContainText("Zephyr Test Co");
    await expect(page.locator("main")).not.toContainText("Gem");
    await settle(page);
    expect(await cls(page)).toBeLessThan(0.1);
    expect(hydration).toEqual([]);
  });

  test("a countries answer without numbers removes the countries card and stat", async ({ page }, testInfo) => {
    await page.addInitScript(LAYOUT_SHIFT);
    await page.route(`**${COUNTRIES_PATH}`, (route) => json(route, newerCountries(noNumbers)));
    await page.goto(PATH);
    await expect(page.locator("main")).not.toContainText("By country");
    await expect(page.locator("main h2")).toHaveCount(2 + 1); // boards, companies and the call to action
    await settle(page);
    await expectCollapse(page, testInfo, "coverage drops its countries card and stat");
  });

  test("an empty coverage answer shows the empty state", async ({ page }, testInfo) => {
    await page.addInitScript(LAYOUT_SHIFT);
    await page.route(`**${COVERAGE_PATH}`, (route) =>
      json(
        route,
        newerCoverage((f) => {
          Object.assign(f, { total_open_jobs: 0, boards: [], companies: [] });
        }),
      ),
    );
    await page.goto(PATH);
    await expect(page.locator("main")).toContainText("We're still gathering coverage");
    await expect(page.locator("main")).not.toContainText("By source");
    await settle(page);
    await expectCollapse(page, testInfo, "coverage empties");
  });

  for (const [kind, response] of Object.entries({
    ...failing(
      newerCoverage(() => undefined),
      JSON.stringify({ version: 1 }),
    ),
    "equal date": (route: Route) => json(route, JSON.stringify(COVERAGE)),
    "older date": (route: Route) =>
      json(
        route,
        newerCoverage(() => undefined, "2026-10-01"),
      ),
  })) {
    test(`an answer that does not apply to either part (${kind}) leaves the page as built`, async ({
      page,
      browser,
      baseURL,
    }) => {
      await page.addInitScript(LAYOUT_SHIFT);
      const hydration = watchHydration(page);
      const asked = { coverage: 0, countries: 0 };
      await page.route(`**${COVERAGE_PATH}`, async (route) => {
        asked.coverage += 1;
        await response(route);
      });
      await page.route(`**${COUNTRIES_PATH}`, async (route) => {
        asked.countries += 1;
        await response(route);
      });
      await page.goto(PATH);
      await expect.poll(() => [asked.coverage, asked.countries]).toEqual([1, 1]);
      await settle(page, kind === "slower than 3 s" ? 4000 : 600);
      expect(await page.locator("main").innerHTML()).toBe(await noScriptHtml(browser, new URL(PATH, baseURL).href));
      expect(await cls(page)).toBeLessThan(0.1);
      expect(hydration).toEqual([]);
    });
  }
});

test("a countries answer that is newer than the countries build applies although the coverage answer does not", async ({
  page,
}) => {
  // Each part is gated on its own build date: the coverage answer here is the build's own day (ignored), the countries
  // answer is newer (applied).
  await page.route(`**${COVERAGE_PATH}`, (route) => json(route, JSON.stringify(COVERAGE)));
  await page.route(`**${COUNTRIES_PATH}`, (route) => json(route, newerCountries(numbersOnly)));
  await page.goto("/en/coverage");
  await expect(page.locator("main")).toContainText("204 jobs");
  await expect(page.locator("main")).toContainText("Last update 11/30/2026");
});

// Full rigour (accessibility): a country this build has no page for is the same card as text. It has to look and measure
// like a linked card (same classes, so same colours, borders and box), carry no link semantics, and keep AA contrast in
// both themes; the linked cards beside it keep their 44 px targets.
const STYLE_PROPS = [
  "color",
  "backgroundColor",
  "borderTopColor",
  "borderTopWidth",
  "borderTopStyle",
  "borderRadius",
  "padding",
  "display",
  "height",
] as const;

for (const { name, path, scope } of PAGES) {
  test(`${name}: the plain-text card matches a linked card, keeps contrast in both themes and no target is undersized`, async ({
    page,
  }) => {
    await serve(page, COUNTRIES_PATH, newerCountries(reshaped));
    await page.goto(path);
    await expect(page.locator(scope)).toContainText("Atlantis");
    await reveal(page, name);
    const cards = page.locator(`${scope} .grid > *`);
    const plain = cards.filter({ hasText: "Atlantis" });
    const linked = cards.filter({ hasText: "Mexico" });
    const look = (card: typeof plain): Promise<Record<string, string>> =>
      card.evaluate((el, props) => {
        const style = getComputedStyle(el);
        const kids = [...el.children];
        // eslint-disable-next-line security/detect-object-injection -- n is 0 or 1, the card's two children
        const text = (n: number): CSSStyleDeclaration => getComputedStyle(kids[n] ?? el);
        return {
          ...Object.fromEntries(
            props.map((p) => [p, style.getPropertyValue(p.replaceAll(/[A-Z]/g, (c) => `-${c.toLowerCase()}`))]),
          ),
          nameColor: text(0).color,
          nameSize: text(0).fontSize,
          nameWeight: text(0).fontWeight,
          infoColor: text(1).color,
          infoSize: text(1).fontSize,
        };
      }, STYLE_PROPS);
    expect(await look(plain)).toEqual(await look(linked));
    expect(
      await plain.evaluate((el) => [
        el.tagName,
        el.getAttribute("href"),
        el.getAttribute("tabindex"),
        el.getAttribute("role"),
      ]),
    ).toEqual(["DIV", null, null, null]);
    for (const scheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: scheme });
      expect(await lowContrast(page, scope), `contrast in ${scheme}`).toEqual([]);
    }
    await expectTouchTargets(page, `${scope} a`);
  });
}

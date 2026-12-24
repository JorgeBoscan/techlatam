// v1-64 (maintainer, 2026-12-24: everything on the page is dynamic): the country page and the country by job type
// page ship with their build-time HTML, and after hydration draw themselves again from the same-origin
// `/v1/public/countries` when the answer is valid, strictly newer than the build and has the page's own country (and
// job type): numbers, which rows and companies, their order, which sections show, and the date. The e2e static server
// has no such path (404), so every test mocks it with page.route; the 404 itself is the "no answer" case. Runs at
// 390x844 and 1440x900 (the two projects).
//
// Evidence: with EVIDENCE_DIR set, each test also writes its screenshots there (before the answer, after a newer
// answer, with the answer failing).
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { type Browser, expect, type Page, type Route, test } from "@playwright/test";

type Json = Record<string, unknown>;

// eslint-disable-next-line security/detect-non-literal-fs-filename -- a fixed path inside this repo
const BUILD = JSON.parse(readFileSync(new URL("../../fixtures/countries.json", import.meta.url), "utf8")) as Json;

interface Role {
  eligible_jobs: number;
  by_work_mode: { remote?: number };
  top_companies: { name: string; count: number }[];
  usd_salaried_jobs: number;
  usd_salary_range?: { p25: number; p50: number; p75: number };
  usd_salary_bands?: Record<string, { jobs: number; p25: number; p50: number; p75: number }>;
}
interface Country {
  iso2: string;
  updated: string;
  eligible_jobs: number;
  salaried_jobs: number;
  by_work_mode: { remote?: number };
  by_role_family: Record<string, number>;
  salary_ranges?: { currency: string; p25: number; p50: number; p75: number };
  top_companies: { name: string; count: number }[];
  roles: Record<string, Role>;
}
interface File {
  generated: string;
  role_families: { key: string }[];
  countries: Country[];
}

const without = <T>(record: Record<string, T>, key: string): Record<string, T> =>
  Object.fromEntries(Object.entries(record).filter(([k]) => k !== key));

/** The fixture a day later, edited by `change`: a valid countries.v1 document the pages draw from. */
function newerAnswer(change: (file: File) => void): string {
  const file = structuredClone(BUILD) as unknown as File;
  file.generated = "2026-12-01";
  for (const c of file.countries) {
    c.updated = "2026-12-01";
  }
  change(file);
  return JSON.stringify(file);
}

function country(file: File, iso2: string): Country {
  const found = file.countries.find((c) => c.iso2 === iso2);
  if (found === undefined) {
    throw new Error(`fixture is missing ${iso2}`);
  }
  return found;
}

/** Adds `n` eligible remote jobs of the job type `key` to a country, keeping the document consistent. */
function addJobs(file: File, iso2: string, key: string, n: number): Role {
  const c = country(file, iso2);
  // eslint-disable-next-line security/detect-object-injection -- key is a literal job type of the fixture
  const role = c.roles[key];
  if (role === undefined) {
    throw new Error(`fixture is missing ${iso2} ${key}`);
  }
  role.eligible_jobs += n;
  role.by_work_mode.remote = (role.by_work_mode.remote ?? 0) + n;
  // eslint-disable-next-line security/detect-object-injection -- same
  c.by_role_family[key] = (c.by_role_family[key] ?? 0) + n;
  c.eligible_jobs += n;
  c.by_work_mode.remote = (c.by_work_mode.remote ?? 0) + n;
  return role;
}

/**
 * Argentina's country page. At build it has no salary range, two companies' worth of rows and Chile (19 jobs, under
 * the 20 of `min_jobs`) is no chip. The answer: Data overtakes Engineering (order), Design appears with jobs
 * (membership), a new company leads the list, Chile has 25 jobs and joins the other-countries chips, and Argentina
 * now has 12 salaried jobs, so the salary card shows (visibility).
 */
function argentina(file: File): void {
  addJobs(file, "AR", "data", 30);
  addJobs(file, "AR", "design", 10);
  addJobs(file, "CL", "engineering", 6);
  const ar = country(file, "AR");
  ar.salaried_jobs = 12;
  ar.salary_ranges = { currency: "USD", p25: 1100, p50: 1800, p75: 2900 };
  ar.top_companies.unshift({ name: "Zephyr Test Co", count: 9 });
}

/**
 * Brazil's design page. At build it has no salary bands (6 salaries in US$). The answer: bands (visibility), a new
 * leading company (membership), Argentina with 99 design jobs becomes the first "design jobs in other countries"
 * chip (membership and order), and the date.
 */
function brazilDesign(file: File): void {
  const design = addJobs(file, "BR", "design", 2);
  design.usd_salaried_jobs = 12;
  design.usd_salary_range = { p25: 800, p50: 1000, p75: 1200 };
  design.usd_salary_bands = {
    junior: { jobs: 6, p25: 800, p50: 900, p75: 1000 },
    senior: { jobs: 6, p25: 1000, p50: 1100, p75: 1200 },
  };
  design.top_companies.unshift({ name: "Zephyr Test Co", count: 20 });
  addJobs(file, "AR", "design", 99);
}

/** Argentina with only its numbers changed: the same companies, job types and chips in the same order, the same cards. */
function argentinaNumbers(file: File): void {
  addJobs(file, "AR", "engineering", 1);
  for (const c of country(file, "AR").top_companies) {
    c.count += 1;
  }
}

/** Brazil x design with only its numbers changed. */
function brazilDesignNumbers(file: File): void {
  const design = addJobs(file, "BR", "design", 2);
  for (const c of design.top_companies) {
    c.count += 1;
  }
}

const PAGES = [
  {
    name: "country",
    path: "/en/tech-jobs/argentina",
    iso2: "AR",
    role: undefined,
    change: argentina,
    numbersOnly: argentinaNumbers,
    // What the answer makes appear; none of it is in the HTML as built.
    appears: [/Typical range: USD 1,100–2,900/, /Zephyr Test Co/, /12\/1\/2026/],
    gone: [/Not enough salaried postings yet/],
  },
  {
    name: "country-role",
    path: "/en/tech-jobs/brazil/design",
    iso2: "BR",
    role: "design",
    change: brazilDesign,
    numbersOnly: brazilDesignNumbers,
    appears: [/US\$800–1,000/, /US\$1,000–1,200/, /Zephyr Test Co/, /12\/1\/2026/],
    gone: [/Not enough salaries yet/],
  },
] as const;

const LAYOUT_SHIFT = `
  window.__cls = 0;
  new PerformanceObserver((list) => {
    for (const e of list.getEntries()) { if (!e.hadRecentInput) window.__cls += e.value; }
  }).observe({ type: "layout-shift", buffered: true });
`;

const json = (route: Route, body: string): Promise<void> =>
  route.fulfill({ status: 200, contentType: "application/json", body });

/** The answers that must leave the page as built. `iso2` and `role` are the page's own country and job type. */
const failing = (iso2: string, role: string | undefined): Record<string, (route: Route) => Promise<void>> => ({
  "404": (route) => route.fulfill({ status: 404, contentType: "text/html", body: "<html>not found</html>" }),
  "500": (route) => route.fulfill({ status: 500, contentType: "application/json", body: "{}" }),
  "429": (route) => route.fulfill({ status: 429, contentType: "application/json", body: "{}" }),
  aborted: (route) => route.abort("failed"),
  "not JSON": (route) => json(route, "<html>"),
  "invalid document": (route) => json(route, JSON.stringify({ version: 1 })),
  "equal date": (route) => json(route, JSON.stringify(BUILD)),
  "newer but without the country": (route) =>
    json(
      route,
      newerAnswer((f) => {
        f.countries = f.countries.filter((c) => c.iso2 !== iso2);
      }),
    ),
  ...(role === undefined
    ? {}
    : {
        "newer but without the job type": (route: Route) =>
          json(
            route,
            newerAnswer((f) => {
              f.role_families = f.role_families.filter((r) => r.key !== role);
              for (const c of f.countries) {
                c.roles = without(c.roles, role);
                c.by_role_family = without(c.by_role_family, role);
              }
            }),
          ),
      }),
});

async function noScriptText(browser: Browser, url: string): Promise<{ text: string; html: string }> {
  const context = await browser.newContext({ javaScriptEnabled: false });
  try {
    const page = await context.newPage();
    await page.goto(url);
    return { text: await page.locator("main").innerText(), html: await page.locator("main").innerHTML() };
  } finally {
    await context.close();
  }
}

/** The vertical box (top, height) of each block of the page's column (breadcrumbs, title block, cards, chips), in document coordinates. */
const topBoxes = (page: Page): Promise<number[][]> =>
  page.locator("main > div > *").evaluateAll((els) =>
    els.map((el) => {
      const r = el.getBoundingClientRect();
      return [r.y + window.scrollY, r.height].map(Math.round);
    }),
  );

/** Tags the heading and the breadcrumbs, and on the country page opens "more job types", to see they stay the same nodes. */
async function markNodes(page: Page): Promise<boolean> {
  const details = page.locator("main details");
  const hasDetails = (await details.count()) > 0;
  if (hasDetails) {
    await details.locator("summary").click();
    await expect(details).toHaveAttribute("open", "");
  }
  for (const selector of ["main h1", "main nav"]) {
    await page
      .locator(selector)
      .first()
      .evaluate((el) => {
        (el as unknown as { __kept: boolean }).__kept = true;
      });
  }
  return hasDetails;
}

/** Whether the tagged nodes are still the page's nodes (a remount would drop the tag) and "more job types" is still open. */
async function markedNodesKept(page: Page, hasDetails: boolean): Promise<boolean> {
  const tagged = await Promise.all(
    ["main h1", "main nav"].map((selector) =>
      page
        .locator(selector)
        .first()
        .evaluate((el) => (el as unknown as { __kept?: boolean }).__kept === true),
    ),
  );
  const open = hasDetails ? await page.locator("main details").evaluate((el) => (el as HTMLDetailsElement).open) : true;
  return tagged.every(Boolean) && open;
}

/** Which of the blocks that were there before moved or changed height at all: `[index, dy, dheight]` (px). */
async function moved(page: Page, before: number[][]): Promise<number[][]> {
  const after = await topBoxes(page);
  return before.flatMap(([y, h], i) => {
    // eslint-disable-next-line security/detect-object-injection -- i indexes the array being mapped
    const [y2, h2] = after[i] ?? [y, h];
    const [dy, dh] = [(y2 ?? 0) - (y ?? 0), (h2 ?? 0) - (h ?? 0)];
    return dy === 0 && dh === 0 ? [] : [[i, dy, dh]];
  });
}

/** The order and the membership the answer decided, read from the links the page now draws. */
async function expectOrderAndMembership(page: Page, name: string): Promise<void> {
  if (name === "country") {
    const rows = page.locator('main a[href^="/en/tech-jobs/argentina/"]');
    await expect(rows.first()).toHaveAttribute("href", "/en/tech-jobs/argentina/data"); // was engineering
    await expect(page.locator("main").getByRole("navigation", { name: "Other countries" })).toContainText("Chile"); // joined
  } else {
    const chips = page
      .locator("main")
      .getByRole("navigation", { name: /in other countries/ })
      .getByRole("link");
    await expect(chips).toHaveText(["Argentina", "Mexico", "Chile"]); // Argentina was not in the list, now first
  }
}

async function shot(page: Page, name: string, state: string): Promise<void> {
  const dir = process.env["EVIDENCE_DIR"];
  if (dir !== undefined && dir !== "") {
    await page.evaluate("window.scrollTo(0, 0)");
    const width = page.viewportSize()?.width ?? 0;
    await page.screenshot({ path: `${dir}/${name}-${state}-${String(width)}.png`, fullPage: true });
  }
}

/** Gives late layout shifts 600 ms (in the page's own clock) to show up. */
const settle = (page: Page): Promise<unknown> => page.evaluate("new Promise((resolve) => setTimeout(resolve, 600))");

const cls = (page: Page): Promise<number> => page.evaluate<number>("window.__cls");

for (const { name, path, iso2, role, change, numbersOnly, appears, gone } of PAGES) {
  test.describe(`${name} page live answer`, () => {
    test("a newer answer with changed membership, order and visibility draws the page from it", async ({ page }) => {
      await page.addInitScript(LAYOUT_SHIFT);
      let release: () => void = () => undefined;
      const gate = new Promise<void>((resolve) => {
        release = resolve;
      });
      let asked = 0;
      await page.route("**/v1/public/countries", async (route) => {
        asked += 1;
        await gate;
        await json(route, newerAnswer(change));
      });
      await page.goto(path);
      await expect.poll(() => asked).toBe(1);
      const main = page.locator("main");
      const before = await main.innerText();
      for (const text of gone) {
        await expect(main).toContainText(text);
      }
      await shot(page, name, "before");
      const kept = await markNodes(page);
      const top = await topBoxes(page);

      release();
      for (const text of appears) {
        await expect(main).toContainText(text);
      }
      for (const text of gone) {
        await expect(main).not.toContainText(text);
      }
      expect(await main.innerText()).not.toBe(before);
      await settle(page);
      await shot(page, name, "after-newer");
      await expectOrderAndMembership(page, name);
      expect(await markedNodesKept(page, kept)).toBe(true); // the same nodes, updated in place
      const shift = await cls(page);
      const displaced = await moved(page, top);
      console.warn(
        `CLS ${name} ${String(page.viewportSize()?.width)}px: ${String(shift)}; blocks moved [index, dy, dheight]: ${JSON.stringify(displaced)}`,
      );
      // A swap that changes the shape (a card appears, a row is added) may move what is below it; it must stay a small shift.
      expect(shift).toBeLessThan(0.1);
      expect(asked).toBe(1);
    });

    test("a newer answer that changes only numbers moves nothing and keeps the nodes", async ({ page }) => {
      await page.addInitScript(LAYOUT_SHIFT);
      let release: () => void = () => undefined;
      const gate = new Promise<void>((resolve) => {
        release = resolve;
      });
      await page.route("**/v1/public/countries", async (route) => {
        await gate;
        await json(route, newerAnswer(numbersOnly));
      });
      await page.goto(path);
      const main = page.locator("main");
      const before = await main.innerText();
      const kept = await markNodes(page);
      const top = await topBoxes(page);
      release();
      await expect(main).toContainText(/Last update 12\/1\/2026/);
      await settle(page);
      expect(await main.innerText()).not.toBe(before);
      expect(await markedNodesKept(page, kept)).toBe(true);
      expect(await moved(page, top)).toEqual([]); // dy = 0 and no height change, for every block
      expect(await cls(page)).toBeLessThan(0.05);
    });

    test("a newer answer with the very same content draws the very same DOM (one implementation)", async ({
      page,
      browser,
      baseURL,
    }) => {
      let asked = 0;
      await page.route("**/v1/public/countries", async (route) => {
        asked += 1;
        await json(route, JSON.stringify({ ...BUILD, generated: "2026-12-01" }));
      });
      await page.goto(path);
      await expect.poll(() => asked).toBe(1);
      await settle(page);
      const built = await noScriptText(browser, new URL(path, baseURL).href);
      // The browser writes a style attribute as `width: 5%;` and the server as `width:5%`; Suspense marks are comments.
      const same = (html: string): string =>
        html.replaceAll(/<!--.*?-->/g, "").replaceAll(/style="width: ([\d.]+%);"/g, 'style="width:$1"');
      expect(same(await page.locator("main").innerHTML())).toBe(same(built.html));
    });

    for (const [kind, answer] of Object.entries(failing(iso2, role))) {
      test(`an answer that does not apply (${kind}) leaves the DOM as the no-script page`, async ({
        page,
        browser,
        baseURL,
      }) => {
        await page.addInitScript(LAYOUT_SHIFT);
        let asked = 0;
        await page.route("**/v1/public/countries", async (route) => {
          asked += 1;
          await answer(route);
        });
        await page.goto(path);
        await expect.poll(() => asked).toBe(1);
        await settle(page);
        const built = await noScriptText(browser, new URL(path, baseURL).href);
        const main = page.locator("main");
        expect(await main.innerText()).toBe(built.text);
        expect(await main.innerHTML()).toBe(built.html);
        await expect(page.locator('main [role="alert"], main [role="progressbar"], main .animate-spin')).toHaveCount(0);
        expect(await cls(page)).toBeLessThan(0.1);
        if (kind === "404") {
          await shot(page, name, "answer-failing");
        }
      });
    }
  });
}

// The introduction does not follow the answer (LIVE_INTRO_FOLLOWS_ANSWER is false in page-data.ts, pending the
// maintainer): Chile has 19 eligible jobs at build (min_jobs is 20), so its page has no introduction, and the answer
// saying 25 leaves it that way. With the switch on, the two paragraphs would lead the page and push everything down
// by 540 px at 390 and 241 px at 1440 (measured before the switch was added).
test("an answer that takes Chile over min_jobs leaves the page without an introduction, and nothing moves", async ({
  page,
}) => {
  await page.addInitScript(LAYOUT_SHIFT);
  let asked = 0;
  await page.route("**/v1/public/countries", async (route) => {
    asked += 1;
    await json(
      route,
      newerAnswer((f) => addJobs(f, "CL", "engineering", 6)),
    );
  });
  await page.goto("/en/tech-jobs/chile");
  const before = await topBoxes(page);
  await expect.poll(() => asked).toBe(1);
  await expect(page.locator("main")).toContainText(/Last update 12\/1\/2026/);
  await settle(page);
  await expect(page.locator("main header p")).toHaveCount(1); // the date line only
  expect(await moved(page, before)).toEqual([]);
  expect(await cls(page)).toBeLessThan(0.05);
});

/** Names that are in the fixture only: no client chunk may carry one (they come from the answer at run time, never the bundle). */
test("no client chunk carries a company name (the answer is the only source of names)", () => {
  const countries = (BUILD as unknown as File).countries;
  const names = [...new Set(countries.flatMap((c) => c.top_companies.map((t) => t.name)))];
  const chunks = new URL("../../out/_next/static/chunks", import.meta.url).pathname;
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- the export folder of this build
  const files = readdirSync(chunks, { recursive: true, encoding: "utf8" }).filter((f) => f.endsWith(".js"));
  expect(files.length).toBeGreaterThan(0);
  for (const file of files) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- same
    const text = readFileSync(join(chunks, file), "utf8");
    for (const name of names) {
      expect(text.includes(name), `${file} carries "${name}"`).toBe(false);
    }
  }
});

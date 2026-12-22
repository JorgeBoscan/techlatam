// The site is served with `script-src 'self'`: no inline script runs. These
// specs prove the built site still works under that policy, in a real browser
// and at both viewports.
//
// The server (e2e/checks/static-server.ts) sends the policy read from
// Terraform on every response, and `npm run build:e2e` moves every inline
// script into `_next/static/inline/<hash>.js`. If that step is skipped, or a
// script is left inline, the browser blocks it and the page does not come up:
// that is what the first spec looks for, on every page the build made.
import { readdirSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { type BrowserContext, expect, type Page, test } from "@playwright/test";

const OUT_DIR = resolve(dirname(fileURLToPath(import.meta.url)), "../../out");
const THEME_INIT = "/theme-init.js";
const POOL_SIZE = 6;

/**
 * Pages that send the visitor elsewhere, on purpose, and where. The root page
 * picks the visitor's language (`window.location.replace`, a new document);
 * the onboarding pages send an already-onboarded user to Today (a client-side
 * guard). Both are settled before the page is checked, so the checks never
 * race a redirect; violations are still collected from the first document
 * (see collectViolations). Any other page that moves is reported.
 */
function redirectOf(file: string): string | null {
  if (file === "index.html") return "/en";
  if (file === "oauth.html") return "/en/oauth"; // the consent redirect: picks the language, forwards the request id
  const onboarding = /^(en|es|pt)\/onboarding(?:\/preferences)?\.html$/.exec(file);
  return onboarding === null ? null : `/${onboarding[1] ?? ""}/today`;
}

/** Every `.html` file in the build (relative to `out/`), read when the test runs. */
function builtPages(dir = OUT_DIR): string[] {
  const pages: string[] = [];
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is out/ or a folder found under it.
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) pages.push(...builtPages(join(dir, entry.name)));
    else if (entry.name.endsWith(".html")) pages.push(relative(OUT_DIR, join(dir, entry.name)));
  }
  return pages.sort((a, b) => a.localeCompare(b));
}

/** The address a visitor opens for a built file. The 404 page is reached the way a visitor reaches it: a missing address. */
function addressOf(file: string): string {
  if (file === "index.html") return "/";
  if (file === "404.html") return "/__no-such-page__";
  return `/${file.slice(0, -".html".length)}`;
}

async function inPool<T>(items: readonly string[], work: (item: string) => Promise<T>): Promise<T[]> {
  const results: T[] = [];
  let next = 0;
  const worker = async (): Promise<void> => {
    while (next < items.length) {
      const item = items[next++];
      if (item !== undefined) results.push(await work(item));
    }
  };
  await Promise.all(Array.from({ length: Math.min(POOL_SIZE, items.length) }, worker));
  return results;
}

/** Reports every policy violation of every document a page opens, as it happens (so a redirect cannot lose one). */
async function collectViolations(context: BrowserContext): Promise<Map<Page, string[]>> {
  const violations = new Map<Page, string[]>();
  await context.exposeBinding("__reportViolation", ({ page }, detail: string) => {
    violations.get(page)?.push(detail);
  });
  await context.addInitScript(() => {
    document.addEventListener("securitypolicyviolation", (event) => {
      const report = (window as unknown as { __reportViolation: (detail: string) => void }).__reportViolation;
      report(`${event.violatedDirective} blocked ${event.blockedURI || "an inline script"} (${event.sourceFile})`);
    });
  });
  return violations;
}

/** True once React has attached to the page: hydrated elements carry a `__reactFiber$…` key. */
function reactAttached(): boolean {
  return [...document.body.querySelectorAll("*")].some((el) =>
    Object.keys(el).some((k) => k.startsWith("__reactFiber$")),
  );
}

/** What the page's own document says about its scripts, run in the browser. */
function scriptFacts(): {
  moved: number;
  movedNotBlocking: number;
  inlineLeft: string[];
  themeInit: { inHead: boolean; asyncOrDefer: boolean } | null;
} {
  const scripts = [...document.querySelectorAll("script")];
  const moved = scripts.filter((s) => (s.getAttribute("src") ?? "").startsWith("/_next/static/inline/"));
  const themeInit = scripts.find((s) => s.getAttribute("src") === "/theme-init.js");
  return {
    moved: moved.length,
    movedNotBlocking: moved.filter((s) => s.hasAttribute("async") || s.hasAttribute("defer") || s.type === "module")
      .length,
    inlineLeft: scripts
      .filter((s) => !s.hasAttribute("src") && !["application/ld+json", "application/json"].includes(s.type))
      .map((s) => s.textContent.slice(0, 60)),
    themeInit: themeInit
      ? {
          inHead: themeInit.parentElement === document.head,
          asyncOrDefer: themeInit.hasAttribute("async") || themeInit.hasAttribute("defer"),
        }
      : null,
  };
}

async function problemsOf(context: BrowserContext, violations: Map<Page, string[]>, file: string): Promise<string[]> {
  const page = await context.newPage();
  const seen: string[] = [];
  violations.set(page, seen);
  page.on("pageerror", (error) => seen.push(`page error: ${error.message}`));
  page.on("console", (message) => {
    if (message.type() === "error" && /Content Security Policy|Refused to/.test(message.text())) {
      seen.push(`console: ${message.text().slice(0, 160)}`);
    }
  });
  try {
    const response = await page.goto(addressOf(file), { waitUntil: "load" });
    const target = redirectOf(file);
    // A page that already has a problem (a blocked script) will not redirect: do not wait for it.
    if (target !== null && seen.length === 0)
      await page.waitForURL((url) => url.pathname === target, { timeout: 10_000 });
    // Without the header every other check below would pass for the wrong reason.
    if (!(response?.headers()["content-security-policy"] ?? "").includes("script-src 'self'")) {
      seen.push("the response has no script-src 'self' policy");
    }
    // Up to 10 s for React to attach. A page that already has a problem (a blocked script) never will:
    // do not wait for it, so a broken build fails in seconds instead of after every page has timed out.
    if (seen.length === 0)
      await page.waitForFunction(reactAttached, undefined, { timeout: 10_000 }).catch(() => undefined);
    const facts = await page.evaluate(scriptFacts);
    if (!(await page.evaluate(reactAttached))) seen.push("React never attached to the page");
    if (facts.moved === 0) seen.push("no script was moved into _next/static/inline/");
    if (facts.movedNotBlocking > 0)
      seen.push(`${String(facts.movedNotBlocking)} moved script(s) are async, defer or a module`);
    if (facts.inlineLeft.length > 0) seen.push(`inline scripts left: ${facts.inlineLeft.join(" | ")}`);
    if (facts.themeInit === null || !facts.themeInit.inHead || facts.themeInit.asyncOrDefer) {
      seen.push(`theme-init.js is not a blocking script in <head>: ${JSON.stringify(facts.themeInit)}`);
    }
    const ended = new URL(page.url()).pathname;
    const expected = redirectOf(file) ?? addressOf(file);
    if (ended !== expected) seen.push(`ended at ${ended}, expected ${expected}`);
  } catch (error) {
    seen.push(`could not check the page: ${error instanceof Error ? error.message : String(error)}`);
  }
  await page.close();
  return seen.map((problem) => `${file}: ${problem}`);
}

test("every built page loads under the policy: no violation, no page error, React attached, scripts in blocking order", async ({
  context,
}) => {
  test.setTimeout(180_000);
  const expected = builtPages();
  // A fixed list, so a page list that quietly shrinks (for example one that stops looking inside folders)
  // cannot agree with itself: the two error pages, the root, a language page and a nested page.
  const known = [
    "404.html",
    "_not-found.html",
    "index.html",
    "en.html",
    "en/tech-jobs/mexico.html",
    "en/tech-jobs/mexico/design.html",
  ];
  expect(expected, "the build has these known pages").toEqual(expect.arrayContaining(known));
  const violations = await collectViolations(context);
  const visited: string[] = [];
  const problems = (
    await inPool(expected, async (file) => {
      visited.push(file);
      return problemsOf(context, violations, file);
    })
  ).flat();
  // The pages visited are compared with the build, so the known pages checked above were all visited.
  const visitedSorted = [...visited];
  visitedSorted.sort((a, b) => a.localeCompare(b));
  expect(visitedSorted).toEqual(expected);
  expect(problems).toEqual([]);
});

/* eslint-disable sonarjs/no-skipped-tests -- Playwright's own conditional skip, as in helpers.spec.ts: it reports as skipped, not passed. */
test("a real tap on the phone's menu button opens the menu, so page scripts run under the policy", async ({
  page,
}, testInfo) => {
  test.skip(testInfo.project.name !== "phone", "the menu button is a phone control");
  await page.goto("/en");
  const menu = page.getByRole("navigation", { name: "Menu" });
  await expect(menu).toHaveCount(0);
  await page.getByRole("button", { name: "Open menu" }).click();
  await expect(menu).toBeVisible();
});
/* eslint-enable sonarjs/no-skipped-tests -- end of the conditional skip above. */

test("theme-init.js is a plain blocking script in <head>", async ({ page }) => {
  await page.goto("/en");
  const tag = await page.evaluate(() => {
    const el = document.head.querySelector('script[src="/theme-init.js"]');
    return el === null
      ? null
      : { async: el.hasAttribute("async"), defer: el.hasAttribute("defer"), type: el.getAttribute("type") };
  });
  expect(tag).toEqual({ async: false, defer: false, type: null });
});

test("nothing paints until theme-init.js arrives, and a stored dark choice is on the page by the first paint", async ({
  page,
}) => {
  let release: () => void = () => undefined;
  const held = new Promise<void>((resolveHeld) => {
    release = resolveHeld;
  });
  let requested = false;
  await page.route(`**${THEME_INIT}`, async (route) => {
    requested = true;
    await held;
    await route.continue();
  });
  await page.addInitScript(() => {
    window.localStorage.setItem("tl.theme", "dark");
  });
  const navigation = page.goto("/en", { waitUntil: "load" });
  await expect.poll(() => requested).toBe(true);
  // Hold the script for a while and look, a few times, for any paint.
  for (let sample = 0; sample < 5; sample += 1) {
    // eslint-disable-next-line sonarjs/no-fixed-wait-in-tests -- holding the script for a fixed time is the test: nothing may paint meanwhile.
    await page.waitForTimeout(250);
    expect(
      await page.evaluate(() => performance.getEntriesByType("paint").length),
      `paint while held (sample ${String(sample)})`,
    ).toBe(0);
  }
  const releasedAt = Date.now();
  release();
  await navigation;
  // The paint entry can be reported a moment after the load event.
  const firstPaint = (): Promise<number | null> =>
    page.evaluate(() => {
      const first = performance.getEntriesByType("paint")[0];
      return first ? performance.timeOrigin + first.startTime : null;
    });
  await expect.poll(firstPaint, { message: "a first paint happened" }).not.toBeNull();
  const paint = {
    at: await firstPaint(),
    dark: await page.evaluate(() => document.documentElement.classList.contains("dark")),
  };
  expect(paint.at ?? 0, "the first paint came after theme-init.js was let through").toBeGreaterThanOrEqual(releasedAt);
  expect(paint.dark).toBe(true);
});

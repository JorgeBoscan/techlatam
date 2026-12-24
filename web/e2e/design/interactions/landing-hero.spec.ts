import { expect, type Locator, type Page, test } from "@playwright/test";

import { scanTextForJobContent } from "../../../scripts/check-no-job-text";
import { blockWebGL } from "../rows/landing-hero";

// Interactions of the hero in docs/design/pages/Main.dc.html (and the behaviour list in
// docs/design/hero-animation/README.md), on the built landing page: play/pause, the chapter
// buttons, the keyboard, pausing when hidden or off screen, reduced motion, no WebGL, and the
// public-page rule that the stage names no real job.
//
// Time is Playwright's clock: it stands still until `runFor`, so "five seconds later" and
// "nothing moved for six seconds" are exact, with no real waiting.
const ROUTE = "/en";
const SCENE_MS = 5000;

const stage = (page: Page): Locator => page.getByRole("region", { name: "Animated demo of how techlatam works" });
const counter = (page: Page, n: number): Locator => stage(page).getByText(`${String(n)} / 5`);
const chapter = (page: Page, n: number): Locator => stage(page).getByRole("button", { name: `Scene ${String(n)}:` });
// One fixed name for both states: the state is `aria-pressed`, not the label (WCAG 4.1.2 for toggles).
const toggleButton = (page: Page): Locator => stage(page).getByRole("button", { name: "Pause demo" });

/** Stage lines with a " · " that name no company: the rank summary, the CV contact and languages, the source note. */
const NOT_A_JOB_LINE = /^(3 new|Name|Spanish|source:)/;

/** What each scene shows, to tell the scenes apart by content and not only by the counter. */
const SCENE_MARKERS = ["via Greenhouse", "Eligible from", "CV.pdf", "Today", "What’s new for me on techlatam today?"];

/** Number of CSS animations of the stage that are running right now. */
// The demo's own keyframe animations: the stage's one-off reveal transition (opacity and transform on the stage
// itself, landing-reveal) is not part of the demo and may still be running when the page has just loaded.
const runningAnimations = (page: Page): Promise<number> =>
  stage(page).evaluate(
    (el) =>
      el.getAnimations({ subtree: true }).filter((a) => a.playState === "running" && !(a instanceof CSSTransition))
        .length,
  );

/** The globe's WebGL context exists and has not been lost (a lost one paints a blank, broken canvas). */
const staticGlobe = (page: Page): Locator => stage(page).locator('svg circle[r="230"]');

/**
 * The globe starts when the page has loaded and the browser is idle, a slice of its points per idle moment. Playwright's
 * fake requestIdleCallback waits its whole 2 s timeout each time, so this runs the clock until the picture is replaced.
 */
async function startGlobe(page: Page): Promise<void> {
  for (let i = 0; i < 20 && (await staticGlobe(page).count()) > 0; i++) {
    await page.clock.runFor(2000);
  }
}

const globeIsAlive = (page: Page): Promise<boolean> =>
  stage(page)
    .locator("canvas")
    .evaluate((canvas: HTMLCanvasElement) => {
      const gl = canvas.getContext("webgl");
      return gl !== null && !gl.isContextLost();
    });

/**
 * A box once it has stopped moving: the same box on three reads, with the page clock run 100 ms before each. The stage
 * fades and scales in (the reveal, landing-reveal) once the page's frames run, and the page clock is paused, so a box
 * read straight after the page shows is the hidden state (the stage 2% smaller) or the final one, depending on how
 * far the reveal has got under load (v1-28).
 */
async function settledBox(
  page: Page,
  locator: Locator,
): Promise<{ x: number; y: number; width: number; height: number } | null> {
  let last = "";
  let same = 0;
  let box: Awaited<ReturnType<Locator["boundingBox"]>> = null;
  await expect
    .poll(
      async () => {
        await page.clock.runFor(100);
        box = await locator.boundingBox();
        const key = JSON.stringify(box);
        same = key === last ? same + 1 : 0;
        last = key;
        return same;
      },
      { timeout: 15_000, intervals: [50] },
    )
    .toBeGreaterThanOrEqual(3);
  return box;
}

/**
 * Waits until the stage's own reveal (`data-reveal="fade"`: 98% to 100% size and opacity after a 250 ms delay, a 0.6 s
 * transition) is over, so a box read afterwards is the final one. The three halves run on different clocks: the
 * observer that adds `rv-in` is set up in a requestAnimationFrame, which the paused page clock freezes (so it needs one
 * frame of fake time); the observer's own report then arrives in real time; and the transition runs in real time too.
 * So the clock runs once, by REVEAL_CLOCK_CAP_MS, after the observer's effect has run (`rv-ready`), and everything else
 * is waited for with the clock stopped. v1-40, the flake's cause: this used to run the clock 100 ms at a time until
 * `rv-in` landed, so under load (the report arriving late in real time) it spent real latency as fake time, up to 1.5 s,
 * while the globe is built in 750 ms of fake time (the fake requestIdleCallback fires 50 ms after each request, not at
 * its 2 s timeout, and the globe takes 15 slices). The static globe was then gone before the test looked for it.
 */
const REVEAL_CLOCK_CAP_MS = 100;

async function revealDone(page: Page): Promise<void> {
  await expect(page.locator("html"), "the reveal's observer never started (class rv-ready)").toHaveClass(/rv-ready/);
  await page.clock.runFor(REVEAL_CLOCK_CAP_MS);
  await expect
    .poll(() => stage(page).evaluate((el) => el.classList.contains("rv-in")), {
      timeout: 10_000,
      intervals: [50],
      message: `the stage's reveal (class rv-in) never landed within ${String(REVEAL_CLOCK_CAP_MS)} ms of fake time`,
    })
    .toBe(true);
  await expect
    .poll(() => stage(page).evaluate((el) => el.getAnimations().filter((a) => a instanceof CSSTransition).length), {
      timeout: 10_000,
      intervals: [50],
    })
    .toBe(0);
}

/**
 * Opens the landing page with its clock paused. The tests that do not look at the globe get no WebGL context (`globe`
 * false, the default): headless Chromium draws the globe's 14,000 antialiased points on the CPU (SwiftShader), and with
 * many such pages in parallel each goes seconds without a frame, so its CSS transitions stall and 25 s of fake clock
 * (about 1,500 software draws) overruns the 30 s timeout (v1-67). The tests that start the globe or read its context
 * pass `globe: true` and keep WebGL.
 */
async function open(page: Page, { globe = false }: { globe?: boolean } = {}): Promise<void> {
  if (!globe) {
    await blockWebGL(page);
  }
  // The clock is paused before the page loads, so every scene starts at its first second.
  // A paused clock also freezes requestAnimationFrame, so the hero's stage may sit at opacity 0 until the clock runs.
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(ROUTE);
  await expect(stage(page)).toBeVisible();
  // The static page is there before React is; React marks the DOM nodes it has taken over.
  await expect
    .poll(() => toggleButton(page).evaluate((el) => Object.keys(el).some((k) => k.startsWith("__reactProps"))))
    .toBe(true);
}

test("the stage plays from scene 1, 5 s each, and loops", async ({ page }) => {
  await open(page);
  await expect(counter(page, 1)).toBeVisible();
  await expect(toggleButton(page)).toHaveAttribute("aria-pressed", "true");
  await page.clock.runFor(SCENE_MS - 200);
  await expect(counter(page, 1)).toBeVisible();
  await page.clock.runFor(200);
  await expect(counter(page, 2)).toBeVisible();
  await expect(stage(page).getByText(SCENE_MARKERS[1] ?? "")).toBeVisible();
  await page.clock.runFor(4 * SCENE_MS);
  await expect(counter(page, 1)).toBeVisible();
});

test("pause stops the counter and the animation; play resumes", async ({ page }) => {
  await open(page);
  await toggleButton(page).click();
  await expect(toggleButton(page)).toHaveAttribute("aria-pressed", "false");
  expect(await runningAnimations(page)).toBe(0);
  await page.clock.runFor(SCENE_MS + 1000);
  await expect(counter(page, 1)).toBeVisible();
  await toggleButton(page).click();
  await page.clock.runFor(SCENE_MS);
  await expect(counter(page, 2)).toBeVisible();
  expect(await runningAnimations(page)).toBeGreaterThan(0);
});

test("each chapter button jumps to its scene and marks it current", async ({ page }) => {
  await open(page);
  for (let n = 1; n <= 5; n++) {
    await chapter(page, n).click();
    await expect(counter(page, n)).toBeVisible();
    await expect(chapter(page, n)).toHaveAttribute("aria-current", "step");
    await expect(
      stage(page)
        .getByText(SCENE_MARKERS[n - 1] ?? "")
        .first(),
    ).toBeVisible();
    for (const other of [1, 2, 3, 4, 5].filter((o) => o !== n)) {
      await expect(chapter(page, other)).toHaveAttribute("aria-current", "false");
    }
  }
});

test("a chapter click restarts the 5 seconds", async ({ page }) => {
  await open(page);
  await page.clock.runFor(3000);
  await chapter(page, 3).click();
  await page.clock.runFor(SCENE_MS - 200);
  await expect(counter(page, 3)).toBeVisible();
  await page.clock.runFor(200);
  await expect(counter(page, 4)).toBeVisible();
});

test("the controls work from the keyboard", async ({ page }) => {
  await open(page);
  await toggleButton(page).focus();
  await page.keyboard.press("Space");
  await expect(toggleButton(page)).toHaveAttribute("aria-pressed", "false");
  // Tab goes from the play button through the chapters, in order.
  await page.keyboard.press("Tab");
  await expect(chapter(page, 1)).toBeFocused();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await expect(chapter(page, 3)).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(counter(page, 3)).toBeVisible();
  await page.keyboard.press("Tab");
  await page.keyboard.press("Space");
  await expect(counter(page, 4)).toBeVisible();
  await expect(chapter(page, 4)).toHaveAttribute("aria-current", "step");
  // Space on the play button plays again.
  await toggleButton(page).focus();
  await page.keyboard.press("Space");
  await expect(toggleButton(page)).toHaveAttribute("aria-pressed", "true");
});

test("a hidden tab pauses the scenes; a visible one resumes them", async ({ page }) => {
  await open(page);
  const setHidden = (hidden: boolean): Promise<void> =>
    page.evaluate((h) => {
      Object.defineProperty(document, "hidden", { configurable: true, get: () => h });
      document.dispatchEvent(new Event("visibilitychange"));
    }, hidden);
  await setHidden(true);
  await expect.poll(() => runningAnimations(page)).toBe(0);
  await page.clock.runFor(SCENE_MS + 1000);
  await expect(counter(page, 1)).toBeVisible();
  await setHidden(false);
  await page.clock.runFor(SCENE_MS);
  await expect(counter(page, 2)).toBeVisible();
});

test("scrolled off screen, the scenes pause; back on screen, they resume", async ({ page }) => {
  await open(page);
  await page.evaluate(() => {
    window.scrollTo(0, document.documentElement.scrollHeight);
  });
  await expect(stage(page)).not.toBeInViewport();
  await expect.poll(() => runningAnimations(page)).toBe(0);
  await page.clock.runFor(SCENE_MS + 1000);
  await stage(page).scrollIntoViewIfNeeded();
  await expect(stage(page)).toBeInViewport();
  await expect(counter(page, 1)).toBeVisible();
  await expect.poll(() => runningAnimations(page)).toBeGreaterThan(0);
  await page.clock.runFor(SCENE_MS);
  await expect(counter(page, 2)).toBeVisible();
});

test.describe("reduced motion", () => {
  test.use({ reducedMotion: "reduce" });

  test("shows scene 4 still: not playing, nothing animates, two shots 6 s apart are identical", async ({ page }) => {
    await open(page, { globe: true });
    await expect(counter(page, 4)).toBeVisible();
    await expect(toggleButton(page)).toHaveAttribute("aria-pressed", "false");
    expect(await stage(page).evaluate((el) => el.getAnimations({ subtree: true }).length)).toBe(0);
    await startGlobe(page);
    await expect(staticGlobe(page)).toHaveCount(0);
    expect(await globeIsAlive(page)).toBe(true);
    const first = await stage(page).screenshot();
    await page.clock.runFor(6000);
    const second = await stage(page).screenshot();
    expect(second.equals(first)).toBe(true);
    await expect(counter(page, 4)).toBeVisible();
  });
});

test("without WebGL the static globe shows and the scenes still play", async ({ page }) => {
  await open(page);
  await startGlobe(page); // never replaced: the browser has been idle for 40 s
  await expect(staticGlobe(page)).toHaveCount(1);
  await chapter(page, 1).click();
  await page.clock.runFor(SCENE_MS);
  await expect(counter(page, 2)).toBeVisible();
});

test("with WebGL the static globe does not show", async ({ page }) => {
  await open(page, { globe: true });
  await startGlobe(page);
  await expect(stage(page).locator("canvas")).toHaveCount(1);
  await expect(staticGlobe(page)).toHaveCount(0);
  expect(await globeIsAlive(page)).toBe(true);
});

test("until the browser is idle the static globe fills the stage, and the globe replaces it without a shift", async ({
  page,
}) => {
  await open(page, { globe: true });
  // Time stands still, so the idle moment has not come: the picture is there and no WebGL context exists yet.
  await expect(staticGlobe(page)).toHaveCount(1);
  await revealDone(page);
  await expect(staticGlobe(page)).toHaveCount(1); // the reveal took one frame of fake time, not the idle start (the globe needs 750 ms)
  const before = await stage(page).boundingBox();
  const staticBox = await staticGlobe(page).evaluate((el): { width: number; height: number } => {
    const { width, height } = (el.closest("svg") ?? el).getBoundingClientRect();
    return { width, height };
  });
  expect(staticBox.width).toBeGreaterThan(0);
  await startGlobe(page);
  await expect(staticGlobe(page)).toHaveCount(0);
  expect(await stage(page).boundingBox()).toEqual(before);
  const canvas = await stage(page).locator("canvas").boundingBox();
  expect(canvas?.width).toBeCloseTo(staticBox.width, 0);
  expect(canvas?.height).toBeCloseTo(staticBox.height, 0);
});

test("public page: no scene names a real job and the stage has no link", async ({ page }) => {
  await open(page);
  for (let n = 1; n <= 5; n++) {
    await chapter(page, n).click();
    await expect(counter(page, n)).toBeVisible();
    const html = await stage(page).evaluate((el) => el.innerHTML);
    expect(scanTextForJobContent(html, `scene ${String(n)}`)).toEqual([]);
    expect(html).not.toMatch(/<a[\s>]|href=/);
    const text = await stage(page).innerText();
    expect(text).not.toMatch(/Senior Backend Engineer|Tech Lead|Staff Engineer|Data Engineer/);
    // A company is only ever a lettered placeholder: whatever stands before the first " · " of a line
    // (after the example title, in the chat answer) is "Company A".."D". Lines that are not about a job are skipped.
    for (const line of text.split("\n").filter((l) => l.includes(" · ") && !NOT_A_JOB_LINE.test(l))) {
      expect(line.split(" · ")[0], line).toMatch(/(^|\(example\), )Company [A-D]$/);
    }
  }
});

test("the layout follows the source: h1 size and tracking, order, grid, 44 px controls", async ({ page }) => {
  await open(page);
  const width = page.viewportSize()?.width ?? 0;
  const h1 = page.getByRole("heading", { level: 1 });
  const style = await h1.evaluate((el) => {
    const s = getComputedStyle(el);
    return { size: parseFloat(s.fontSize), spacing: parseFloat(s.letterSpacing), line: parseFloat(s.lineHeight) };
  });
  // clamp(38px, 9vw, 46px) on a phone, 60px on desktop; always -0.03em and 1.02.
  expect(style.size).toBeCloseTo(width <= 640 ? Math.max(38, Math.min(46, width * 0.09)) : 60, 0);
  expect(style.spacing).toBeCloseTo(-0.03 * style.size, 1);
  expect(style.line).toBeCloseTo(1.02 * style.size, 0);
  const stageBox = await settledBox(page, stage(page));
  const h1Box = await settledBox(page, h1);
  if (stageBox === null || h1Box === null) {
    throw new Error("hero not laid out");
  }
  if (width <= 640) {
    expect(stageBox.y).toBeLessThan(h1Box.y);
    expect(stageBox.height).toBeCloseTo(500, 0);
  } else {
    expect(stageBox.x).toBeGreaterThan(h1Box.x);
    expect(stageBox.height).toBeGreaterThanOrEqual(600);
    // The text column is the h1's grandparent: the h1 sits in the column's middle wrapper (MainBg.dc.html .tl-hmid).
    const text = await h1.evaluate((el) => el.parentElement?.parentElement?.getBoundingClientRect().width ?? 0);
    expect(text / stageBox.width).toBeCloseTo(1.05, 1);
  }
  const play = await toggleButton(page).boundingBox();
  expect(play?.width).toBeCloseTo(44, 0);
  expect(play?.height).toBeCloseTo(44, 0);
  for (let n = 1; n <= 5; n++) {
    const box = await chapter(page, n).boundingBox();
    expect(box?.height).toBeGreaterThanOrEqual(44);
    expect(box?.width).toBeGreaterThanOrEqual(44);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});

test("the globe and the scenes recolour with the theme", async ({ page }) => {
  await open(page, { globe: true });
  await toggleButton(page).click();
  await startGlobe(page);
  const light = await stage(page).screenshot();
  await page.emulateMedia({ colorScheme: "dark" });
  await page.clock.runFor(3000);
  const dark = await stage(page).screenshot();
  expect(dark.equals(light)).toBe(false);
});

// v1-23 FR-004 / v1-26 FR-014 / v1-57 FR-002, FR-003: the signed-in header lays out once. Signed in (the e2e build's
// in-memory stand-in API resolves a session for a stored refresh token) with every script arriving late, the page is
// painted from its markup first and hydrates after. A node React replaces at hydration produces no layout-shift entry,
// and a fixed collection window decides nothing, so the spec measures by box: an init script records every control of
// the visible header in every animation frame from the start of the page (a frame is kept when a box changed), and the
// first frame is compared with the boxes after hydration. Any control that moved by more than 1 px, went missing or
// is new fails, and the failure lists the frames, so it shows which control moved and when.
import { expect, type Page, test } from "@playwright/test";

/** The pages that carry the signed-in header in the built markup since v1-28 (`app-shell.tsx`), and the public one. */
const PAGES_WITH_MARKUP_HEADER = ["/en/today", "/en/settings", "/en/sources"];
const REFRESH_KEY = "techlatam.refresh_token";

/** Control name to `x, y, width, height`, as entries (a Map does not cross from the page). */
type Entries = [string, number[]][];
type Boxes = Map<string, number[]>;

interface Frame {
  readonly boxes: Entries;
  readonly dataJs: boolean;
  readonly at: number;
}

interface Measuring {
  __headerBoxes: () => Entries;
  __frames: Frame[];
  /** When the last animation frame was looked at; the recorder keeps going until the test sets `__tlStopFrames`. */
  __lastTick: number;
  __tlStopFrames?: boolean;
}

/**
 * Runs in the page before any of its scripts: defines `window.__headerBoxes` (every link and button of the visible
 * header with a box, by name, as `x, y, width, height`) and keeps `window.__frames`, the header's boxes in every
 * animation frame from the start whose boxes differ from the frame before. A public page carries both headers (v1-27),
 * one of them display:none.
 */
function installFrameRecorder(): void {
  const w = window as unknown as Measuring;
  w.__headerBoxes = () => {
    const found: Entries = [];
    const headers = Array.from(document.querySelectorAll("header")).filter((h) => h.checkVisibility());
    for (const control of headers.flatMap((h) => Array.from(h.querySelectorAll("a, button")))) {
      const box = control.getBoundingClientRect();
      // The account button is named by its content (v1-32), which differs before and after hydration: key it by role.
      const name =
        control.getAttribute("aria-label") ??
        (control.hasAttribute("data-account-menu") ? "Account menu" : control.textContent.trim());
      if (box.width === 0 || box.height === 0 || name === "" || found.some(([known]) => known === name)) continue;
      found.push([name, [box.x, box.y, box.width, box.height]]);
    }
    return found;
  };
  w.__frames = [];
  const tick = (): void => {
    const boxes = w.__headerBoxes();
    const last = w.__frames.at(-1);
    if (boxes.length > 0 && (!last || JSON.stringify(last.boxes) !== JSON.stringify(boxes))) {
      const dataJs = document.documentElement.hasAttribute("data-js");
      w.__frames.push({ boxes, dataJs, at: Math.round(performance.now()) });
    }
    w.__lastTick = performance.now();
    // Runs until the test has reached its own condition and says so (`stopFrames`); the test's timeout bounds it.
    if (!w.__tlStopFrames) requestAnimationFrame(tick);
  };
  requestAnimationFrame(tick);
}

/** The controls present in only one of the two sets, or whose box differs by more than 1 px, one line each. */
function differences(first: Entries, last: Entries, labels: [string, string] = ["first paint", "after"]): string[] {
  const before: Boxes = new Map(first);
  const after: Boxes = new Map(last);
  return [...new Set([...before.keys(), ...after.keys()])].flatMap((name) => {
    const was = before.get(name);
    const now = after.get(name);
    if (!was) return [`${name}: new after (${labels[1]}) ${String(now)}`];
    if (!now) return [`${name}: missing after (${labels[1]}); was ${was.join(",")}`];
    return was.some((value, i) => Math.abs(value - (now.at(i) ?? 0)) > 1)
      ? [`${name}: ${labels[0]} ${was.join(",")} -> ${labels[1]} ${now.join(",")}`]
      : [];
  });
}

const describeFrames = (frames: readonly Frame[]): string =>
  frames
    .map((f) => `${String(f.at)} ms (data-js ${String(f.dataJs)}): ${JSON.stringify(Object.fromEntries(f.boxes))}`)
    .join("\n");

/** Every script arrives 800 ms late, so the markup is painted and sits there for a while before hydration. */
async function delayScripts(page: Page, ms = 800): Promise<void> {
  await page.route("**/*.js", async (route) => {
    await new Promise((resolve) => setTimeout(resolve, ms));
    await route.continue();
  });
}

async function seed(page: Page, items: [string, string][]): Promise<void> {
  await page.addInitScript((entries) => {
    for (const [key, value] of entries) window.localStorage.setItem(key, value);
  }, items);
}

interface Loaded {
  /** The header's boxes the moment the page is fully parsed (DOMContentLoaded), with the scripts still arriving. */
  readonly parsed: Entries;
  readonly frames: Frame[];
  readonly after: Entries;
}

/** Stops the recorder once the page is in the state the test waited for, after its last frame has been looked at. */
async function stopFrames(page: Page): Promise<void> {
  await page.evaluate(
    () =>
      new Promise<void>((done) => {
        (window as unknown as Measuring).__tlStopFrames = true;
        requestAnimationFrame(() => {
          requestAnimationFrame(() => {
            done();
          });
        });
      }),
  );
}

/** Loads `path` with scripts arriving late; every frame until the page is hydrated, then the hydrated boxes. */
async function load(page: Page, path: string, scriptDelayMs = 800): Promise<Loaded> {
  await page.addInitScript(installFrameRecorder);
  await delayScripts(page, scriptDelayMs);
  await page.goto(path, { waitUntil: "domcontentloaded" });
  // Fully parsed, and the app's scripts are held (delayScripts): the header here is the markup's own.
  const parsed = await page.evaluate(() => (window as unknown as Measuring).__headerBoxes());
  await page.waitForLoadState("networkidle");
  // The scripts have arrived and run: hydration marks the page (`data-js`).
  await page.waitForFunction(() => document.documentElement.hasAttribute("data-js"));
  await stopFrames(page);
  return {
    parsed,
    frames: await page.evaluate(() => (window as unknown as Measuring).__frames),
    after: await page.evaluate(() => (window as unknown as Measuring).__headerBoxes()),
  };
}

const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) < 641;
/** The signed-in header's own controls: the logo, and the avatar (desktop) or the menu button (phone). */
const signedInControls = (page: Page): string[] => ["techlatam home", isPhone(page) ? "Open menu" : "Account menu"];

/**
 * The header's boxes in the parsed markup (before hydration) against the hydrated header. The markup must carry the
 * whole signed-in header itself: a control that only mounts later has no box here and fails.
 */
async function expectKeepsBoxes(page: Page, path: string): Promise<void> {
  await seed(page, [[REFRESH_KEY, "e2e-refresh-token"]]);
  const { parsed, frames, after } = await load(page, path);
  const names = parsed.map(([name]) => name);
  for (const control of signedInControls(page)) {
    expect(names, `${control} is in the markup before hydration`).toContain(control);
  }
  expect(differences(parsed, after), `header controls that moved, frames:\n${describeFrames(frames)}`).toEqual([]);
}

for (const path of PAGES_WITH_MARKUP_HEADER) {
  test(`signed in, ${path}: the header's controls keep their first-paint boxes after hydration`, async ({ page }) => {
    await expectKeepsBoxes(page, path);
  });
}

test("the frame recorder keeps recording until the test stops it, however late the scripts arrive", async ({
  page,
}) => {
  await seed(page, [[REFRESH_KEY, "e2e-refresh-token"]]);
  // The page paints nothing until its scripts arrive, later than the fixed 5 s the recorder used to stop at.
  await load(page, "/en/today", 5600);
  const { lastTick, now } = await page.evaluate(() => ({
    lastTick: (window as unknown as Measuring).__lastTick,
    now: performance.now(),
  }));
  expect(now - lastTick, "ms between the recorder's last frame and the end of the test's wait").toBeLessThan(500);
});

test("signed in, /en: the public page shows the signed-in header from first paint and it keeps its boxes", async ({
  page,
}) => {
  await expectKeepsBoxes(page, "/en");
});

test("expired session, /en: the page ends with the public header, in the boxes of a signed-out visit", async ({
  browser,
  page,
}) => {
  // The stand-in API refuses the refresh for this browser (`tl.e2eSignedOut`): the signed-in header shown from first
  // paint gives way to the public one, which then sits where a signed-out visit's does.
  await seed(page, [
    [REFRESH_KEY, "e2e-refresh-token"],
    ["tl.e2eSignedOut", "1"],
  ]);
  const { frames, after } = await load(page, "/en");
  const own = signedInControls(page)[1];
  expect(
    frames[0]?.boxes.map(([name]) => name),
    "the signed-in header is the one painted first",
  ).toContain(own);
  await expect(page.locator("html")).not.toHaveAttribute("data-session");

  const context = await browser.newContext({ viewport: page.viewportSize() });
  const out = await context.newPage();
  await out.addInitScript(installFrameRecorder);
  await out.goto("/en");
  await out.waitForLoadState("networkidle");
  await stopFrames(out);
  const signedOut = await out.evaluate(() => (window as unknown as Measuring).__headerBoxes());
  await context.close();
  expect(signedOut.length, "controls in a signed-out visit's header").toBeGreaterThan(1);
  expect(differences(signedOut, after, ["signed out", "expired session"]), "controls off their public place").toEqual(
    [],
  );
});

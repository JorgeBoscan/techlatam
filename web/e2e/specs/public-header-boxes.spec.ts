// v1-27 FR-005, FR-008: on every public page a visible header control never changes place, and a signed-in visitor sees
// the whole signed-in bar (Today.dc.html, plus the phone tab bar) in the first painted frame, never a blank or hidden one.
// An init script samples every link and button in the top bar, and the tab bar's links, on each animation frame from
// document start; the static page paints first because the app's scripts (not the pre-paint theme-init.js) arrive
// 800 ms late. Run at phone (390) and desktop (1440) by the two projects. The e2e build's stand-in API resolves a
// session for a stored refresh token; `tl.e2eSignedOut` makes `GET /v1/me` refuse it.
import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { skipWhen } from "../design/lib/skip";
import { ROUTES } from "../routes";

const REFRESH_KEY = "techlatam.refresh_token";
const HINT_KEY = "techlatam.session_hint";
const HINT = JSON.stringify({ signedIn: true, initial: "U", role: "user" });
/** Pages with their own plain header (no session read), not SiteChrome's. */
const OTHER_FRAMES = new Set(["/maintenance", "/account-deleted", "/account-suspended"]);
const PATHS = [
  ...ROUTES.filter((r) => r.access === "public" && !OTHER_FRAMES.has(r.path)).map((r) =>
    r.path === "/" ? "/en" : `/en${r.path}`,
  ),
  "/en/this-page-does-not-exist",
];

/** The signed-in bar's controls (a control's key; a leading "…" means "ends with"), as Today.dc.html draws it at each width. */
const SIGNED_IN_BAR = {
  desktop: [
    "techlatam home",
    "Today",
    "My applications",
    "Profile",
    "Connect your AI",
    "…Language",
    "Switch light or dark theme",
    "…Account menu",
  ],
  phone: [
    "techlatam home",
    "Switch light or dark theme",
    "Open menu",
    "tab:/en/today",
    "tab:/en/applications",
    "tab:/en/profile",
    "tab:/en/connect",
  ],
};

interface Seen {
  minX: number;
  maxX: number;
  minY: number;
  maxY: number;
  /** performance.now() when first visible, in ms since navigation start. */
  first: number;
}
interface Frame {
  keys: string[];
  /** The avatar's letter as drawn: its text, or the `::before` content while the text is empty. */
  avatar: string | undefined;
  avatarBox: { w: number; h: number } | undefined;
  /** The profile icon inside the avatar (the neutral avatar, shown only while there is no initial) is visible. */
  avatarIcon: boolean;
}
interface SamplerWindow {
  __seen: Map<string, Seen>;
  /** The first sampled frame after the page is parsed in which the header exists. */
  __first: Frame | undefined;
  /** Frames (after the first) in which a control of the expected bar was not visible. */
  __gaps: string[];
  /** The kind of bar on each frame, one entry per change: "in" (signed-in controls), "out" (Sign in) or "none". */
  __variants: string[];
  /** True once the sampler has run out its time. */
  __idle: boolean;
  /** Forget what was seen and keep sampling for `ms` more. */
  __again: (ms: number) => void;
}
interface SamplerOptions {
  ms: number;
  /** Keys that must be visible in every frame (the signed-in bar). */
  expect: string[];
}

function installSampler({ ms, expect: expected }: SamplerOptions): void {
  const w = window as unknown as SamplerWindow;
  w.__seen = new Map();
  w.__first = undefined;
  w.__gaps = [];
  w.__variants = [];
  w.__idle = false;
  let until = 0;
  const frame = (): Frame | undefined => {
    // A frame counts only once the parser has finished: under load a frame can land with half the header parsed.
    if (document.readyState === "loading") return undefined;
    // Both variants' headers are in the page; the one CSS hides has no visible control.
    const headers = [...document.querySelectorAll("header")];
    if (headers.length === 0) return undefined;
    const keys: string[] = [];
    let avatar: string | undefined;
    let avatarBox: Frame["avatarBox"];
    let avatarIcon = false;
    const controls = [
      ...document.querySelectorAll("header a, header button"),
      ...document.querySelectorAll('nav[aria-label="Primary"] a'),
    ];
    for (const el of controls) {
      const rect = el.getBoundingClientRect();
      // The skip link (1 px, clipped), the drawer and a menu panel are not the bar's controls.
      if (rect.width < 8 || el.closest('[role="dialog"], [role="listbox"]')) continue;
      if (!el.checkVisibility({ visibilityProperty: true, opacityProperty: true })) continue;
      const inHeader = el.closest("header") !== null;
      if (inHeader && rect.top > 100) continue;
      // The account button is named by its content (v1-32), which differs before and after hydration: key it by role.
      const headerKey = el.hasAttribute("data-account-menu") ? "Account menu" : el.textContent.trim();
      const key = inHeader ? (el.getAttribute("aria-label") ?? headerKey) : `tab:${el.getAttribute("href") ?? ""}`;
      keys.push(key);
      if (key.endsWith("Account menu")) {
        const drawn = getComputedStyle(el.querySelector(".tl-avatar-initial") ?? el, "::before").content;
        avatar =
          (el.querySelector(".tl-avatar-initial")?.textContent ?? "").trim() ||
          (drawn === "none" || drawn === "normal" ? "" : drawn.replace(/^"|"$/g, ""));
        avatarBox = { w: Math.round(rect.width), h: Math.round(rect.height) };
        const icon = el.querySelector(".tl-avatar-icon");
        avatarIcon =
          icon !== null && icon.checkVisibility({ visibilityProperty: true }) && icon.getBoundingClientRect().width > 0;
      }
      const seen = w.__seen.get(key);
      if (seen === undefined) {
        w.__seen.set(key, { minX: rect.x, maxX: rect.x, minY: rect.y, maxY: rect.y, first: performance.now() });
      } else {
        seen.minX = Math.min(seen.minX, rect.x);
        seen.maxX = Math.max(seen.maxX, rect.x);
        seen.minY = Math.min(seen.minY, rect.y);
        seen.maxY = Math.max(seen.maxY, rect.y);
      }
    }
    return { keys, avatar, avatarBox, avatarIcon };
  };
  const sample = (): void => {
    const f = frame();
    if (f !== undefined) {
      let kind = "none";
      if (f.keys.includes("Sign in")) kind = "out";
      else if (f.keys.some((k) => k.endsWith("Account menu") || k.startsWith("tab:"))) kind = "in";
      if (w.__variants[w.__variants.length - 1] !== kind) w.__variants.push(kind);
      if (w.__first === undefined) w.__first = f;
      else {
        const missing = expected.filter(
          (p) => !f.keys.some((k) => (p.startsWith("…") ? k.endsWith(p.slice(1)) : k === p)),
        );
        if (missing.length > 0 && w.__gaps.length < 20) w.__gaps.push(missing.join(", "));
      }
    }
    if (performance.now() < until) requestAnimationFrame(sample);
    else w.__idle = true;
  };
  w.__again = (more) => {
    w.__seen = new Map();
    w.__variants = [];
    const wasIdle = w.__idle;
    w.__idle = false;
    until = performance.now() + more;
    if (wasIdle) requestAnimationFrame(sample);
  };
  until = performance.now() + ms;
  requestAnimationFrame(sample);
}

type Visitor = "out" | "in" | "token-only" | "hint-only" | "refused" | "blocked";

/** Stored in the page before any script runs. */
function seed(visitor: Visitor): [string, string][] {
  const token: [string, string] = [REFRESH_KEY, "e2e-refresh-token"];
  const hint: [string, string] = [HINT_KEY, HINT];
  if (visitor === "in" || visitor === "blocked") return [token, hint];
  if (visitor === "token-only") return [token];
  if (visitor === "hint-only") return [hint];
  if (visitor === "refused") return [token, ["tl.e2eSignedOut", "1"]];
  return [];
}

const bar = (page: Page): string[] => SIGNED_IN_BAR[(page.viewportSize()?.width ?? 0) < 641 ? "phone" : "desktop"];

async function open(page: Page, path: string, visitor: Visitor, ms = 2600): Promise<void> {
  const signedInBar = visitor === "in" || visitor === "token-only" || visitor === "blocked" || visitor === "refused";
  await page.addInitScript(installSampler, { ms, expect: signedInBar ? bar(page) : [] });
  await page.addInitScript((items: [string, string][]) => {
    for (const [key, value] of items) window.localStorage.setItem(key, value);
  }, seed(visitor));
  if (visitor === "blocked") await page.route("**/_next/**/*.js", (route) => route.abort());
  else {
    await page.route("**/_next/**/*.js", async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 800));
      await route.continue();
    });
  }
  await page.goto(path);
}

interface Result {
  boxes: Record<string, Seen>;
  first: Frame | undefined;
  gaps: string[];
  variants: string[];
}

/** What the sampler saw once it has run out its time. */
async function result(page: Page): Promise<Result> {
  await page.waitForFunction(() => (window as unknown as SamplerWindow).__idle);
  return page.evaluate(() => {
    const w = window as unknown as SamplerWindow;
    return { boxes: Object.fromEntries(w.__seen), first: w.__first, gaps: w.__gaps, variants: w.__variants };
  });
}

function moved(boxes: Record<string, Seen>): string[] {
  return Object.entries(boxes)
    .filter(([, b]) => b.maxX - b.minX > 1 || b.maxY - b.minY > 1)
    .map(([key, b]) => `"${key}" x ${String(b.minX)}..${String(b.maxX)}, y ${String(b.minY)}..${String(b.maxY)}`);
}

/** The signed-in bar is whole in the first frame and in every frame after it. */
function expectWholeBar(r: Result, page: Page): void {
  const keys = r.first?.keys ?? [];
  for (const pattern of bar(page)) {
    expect(
      keys.some((k) => (pattern.startsWith("…") ? k.endsWith(pattern.slice(1)) : k === pattern)),
      `first frame shows ${pattern} (it shows: ${keys.join(" | ") || "nothing"})`,
    ).toBe(true);
  }
  expect(r.gaps, "frames with a control of the bar missing").toEqual([]);
  expect(Object.keys(r.boxes), "Sign in never shows").not.toContain("Sign in");
}

for (const path of PATHS) {
  for (const visitor of ["out", "in"] as const) {
    test(`${visitor}, ${path}: no header control is seen in two places`, async ({ page }) => {
      await open(page, path, visitor);
      const r = await result(page);
      expect(Object.keys(r.boxes).length, "some control was seen").toBeGreaterThan(0);
      expect(moved(r.boxes), "controls seen at two positions").toEqual([]);
      if (visitor === "in") {
        expectWholeBar(r, page);
        expect(r.variants, "one kind of bar throughout").toEqual(["in"]);
        if (bar(page) === SIGNED_IN_BAR.desktop) {
          expect(r.first?.avatar, "the hint's initial is the avatar").toBe("U");
          expect(r.first?.avatarIcon, "no profile icon with an initial").toBe(false);
        }
      } else {
        expect(Object.keys(r.boxes), "Sign in shows").toContain("Sign in");
        expect(r.variants).toEqual(["out"]);
      }
    });
  }
}

// FR-008, NFR-005: the first painted frame is already the whole signed-in bar, with the page's scripts late or never.
for (const visitor of ["in", "token-only", "blocked"] as const) {
  for (const path of ["/en/sources", "/en"]) {
    test(`${visitor}, ${path}: the first frame is the whole signed-in bar`, async ({ page }) => {
      await open(page, path, visitor);
      const r = await result(page);
      expectWholeBar(r, page);
      expect(r.variants).toEqual(["in"]);
      expect(moved(r.boxes), "controls seen at two positions").toEqual([]);
      if (bar(page) === SIGNED_IN_BAR.desktop) {
        // The hint's initial, or the neutral avatar (the profile icon in the same circle) with no hint: never empty.
        expect(r.first?.avatar).toBe(visitor === "token-only" ? "" : "U");
        expect(r.first?.avatarBox).toEqual({ w: 44, h: 44 });
        // The neutral avatar is the profile icon in the circle, only while there is no initial.
        expect(r.first?.avatarIcon, "the profile icon shows exactly when there is no initial").toBe(
          visitor === "token-only",
        );
      }
    });
  }
}

test("signed in, reduced motion: the whole bar is still there from the first frame", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await open(page, "/en/sources", "in");
  expectWholeBar(await result(page), page);
});

// FR-003: a stored session the server refuses. The signed-in bar shows first, then Sign in, once.
test("refused token: the signed-in bar, then Sign in once the read fails, and it stays", async ({ page }) => {
  await open(page, "/en/sources", "refused");
  const r = await result(page);
  expect(r.variants, "one swap").toEqual(["in", "out"]);
  expect(r.boxes["Sign in"], "Sign in was seen").toBeDefined();
  await expect(page.getByRole("banner").getByRole("link", { name: "Sign in", exact: true })).toBeVisible();
});

// A hint without a stored session (signed out in another tab): signed out from the first frame, no swap.
test("hint only: the signed-out bar from the first frame, no signed-in control ever", async ({ page }) => {
  await open(page, "/en/sources", "hint-only");
  const r = await result(page);
  expect(r.first?.keys, "Sign in in the first frame").toContain("Sign in");
  expect(r.variants).toEqual(["out"]);
  expect(moved(r.boxes)).toEqual([]);
});

// /maintenance (v1-44): its header is built from the saved sign-in, a stored session AND a valid hint. The first frame
// follows the same rule as the mounted header, so a stored session without a hint never paints the avatar first.
test("maintenance: a stored session without a hint shows Sign in from the first frame, never the avatar", async ({
  page,
}) => {
  await open(page, "/en/maintenance", "token-only");
  const r = await result(page);
  expect(r.first?.keys, "Sign in in the first frame").toContain("Sign in");
  expect(
    r.first?.keys.some((k) => k.endsWith("Account menu")),
    "no avatar in the first frame",
  ).toBe(false);
  expect(r.variants, "Sign in throughout, never the avatar").toEqual(["out"]);
  expect(moved(r.boxes)).toEqual([]);
});

test("maintenance: a stored session with a hint shows the avatar from the first frame, never Sign in", async ({
  page,
}) => {
  await open(page, "/en/maintenance", "in");
  const r = await result(page);
  expect(
    r.first?.keys.some((k) => k.endsWith("Account menu")),
    "the avatar in the first frame",
  ).toBe(true);
  expect(r.first?.avatar, "the hint's initial is the avatar").toBe("U");
  expect(r.variants, "the avatar throughout").toEqual(["in"]);
  expect(Object.keys(r.boxes), "Sign in never shows").not.toContain("Sign in");
  expect(moved(r.boxes)).toEqual([]);
});

// NFR-003: both headers are in the page for everyone, but the sign-in and API code is not in a signed-out visitor's first
// load; it loads only for a browser holding a session (and the provider's code only on sign-out).
test("signed out: the first-load scripts carry no sign-in or API code", async ({ page }) => {
  const bodies: Promise<string>[] = [];
  page.on("response", (response) => {
    if (response.url().endsWith(".js")) bodies.push(response.text());
  });
  await page.goto("/en/sources");
  await page.waitForLoadState("networkidle");
  const scripts = (await Promise.all(bodies)).join("\n");
  expect(scripts, "session-tokens").not.toContain("token request failed");
  expect(scripts, "api-client (stand-in)").not.toContain("tl.e2eSignedOut");
  expect(scripts, "session provider").not.toContain("account_suspended");
});

// With JavaScript off nothing marks the page, so the signed-out bar shows whatever is stored (v1-23 is unchanged).
// Each width is its own test (a test with scripts off builds its own context and runs once, on the project of its
// width; v1-26 FR-015). The phone one is the <noscript> menu row's width.
for (const { name, viewport, tag } of [
  { name: "desktop", viewport: { width: 1440, height: 900 }, tag: "@js-off-desktop" },
  { name: "phone", viewport: { width: 390, height: 844 }, tag: "@js-off-phone" },
]) {
  test.describe(`scripts off, ${name}`, () => {
    test.use({ javaScriptEnabled: false, viewport });
    test(`a stored session changes nothing: the signed-out bar (${name})`, { tag }, async ({ page }) => {
      await page.goto("/en/sources");
      const header = page.getByRole("banner");
      await expect(header.getByRole("link", { name: "Sign in", exact: true })).toBeVisible();
      await expect(header.getByRole("link", { name: "Today", exact: true })).toBeHidden();
    });
  });
}

test("signed in, desktop: switching language keeps the bar still and Sign in unseen", async ({ page }, testInfo) => {
  skipWhen(testInfo.project.name !== "desktop", "the bar's language control is the desktop one");
  await open(page, "/en/sources", "in");
  const header = page.getByRole("banner");
  await header.getByRole("button", { name: /English/ }).waitFor();
  await header.getByRole("button", { name: /English/ }).click();
  // From here on only the new locale's page is measured.
  await page.evaluate(() => {
    (window as unknown as SamplerWindow).__again(3500);
  });
  await page.getByRole("option", { name: "Español" }).click();
  await page.waitForURL("**/es/sources");
  const r = await result(page);
  expect(Object.keys(r.boxes).length, "some control was seen").toBeGreaterThan(0);
  expect(moved(r.boxes), "controls seen at two positions").toEqual([]);
  expect(Object.keys(r.boxes), "Iniciar sesión never shows").not.toContain("Iniciar sesión");
});

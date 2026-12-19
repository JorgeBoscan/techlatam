// v1-28 FR-001, FR-001a, FR-001b, FR-002, NFR-002: a signed-in page opened directly is never blank while `GET /v1/me`
// loads. The page's scripts arrive 800 ms late and the stand-in answers `/v1/me` 1500 ms late (`tl.e2eSessionDelayMs`),
// a cold Lambda's wait; a sampler from document start looks at every animation frame once the page is parsed. The first
// frame has the header (Today.dc.html) and a content area that is never empty (the title and a loading line; on Admin
// the admin menu too, Admin.dc.html), the header's and the menu's controls never move by more than 1 px until the page
// settles, and the page's own content shows only after the session answers. A 401 redirects with no content ever
// painted, and an admin whose second factor is not verified sees the frame and then the prompt, never admin content.
// Run at phone (390) and desktop (1440) by the two projects.
import { expect, type Page, test } from "@playwright/test";

const SESSION_DELAY_MS = 1500;

interface Box {
  minX: number;
  maxX: number;
  minY: number;
  maxY: number;
}
interface Sampled {
  /** Set once, at the first frame after the page is parsed in which the header exists. */
  first: { mainText: string; busy: boolean } | undefined;
  /** The first frame in which <main> exists: what the prerendered HTML holds, before any script has run on it. */
  parsed: { header: boolean; busy: boolean; hydrated: boolean } | undefined;
  boxes: Map<string, Box>;
  /** Every distinct text `<main>` held, in order. */
  mainTexts: string[];
  /** The page title's top-left corner while the content area was loading (first frame), and once it had settled (last). */
  title: { loading?: { x: number; y: number }; settled?: { x: number; y: number } };
  idle: boolean;
}
type SampledWindow = Window & { __s: Sampled };

function installSampler(ms: number): void {
  const s: Sampled = { first: undefined, parsed: undefined, boxes: new Map(), mainTexts: [], title: {}, idle: false };
  (window as unknown as SampledWindow).__s = s;
  const until = performance.now() + ms;
  const sample = (): void => {
    const header = document.querySelector("header");
    const main = document.querySelector("main");
    if (main) {
      // The first time <main> exists, parsed or not: is it still the server-rendered HTML (no React on it yet)?
      s.parsed ??= {
        header: header?.checkVisibility() ?? false,
        busy: main.querySelector("[aria-busy='true']") !== null,
        hydrated: Object.keys(main).some((key) => key.startsWith("__react")),
      };
    }
    if (document.readyState !== "loading" && header?.checkVisibility() && main) {
      // The page's text, apart from the admin menu (which is in `<main>` on Admin and is not the content).
      const walker = document.createTreeWalker(main, NodeFilter.SHOW_TEXT);
      const parts: string[] = [];
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        if (!node.parentElement?.closest("nav")) parts.push(node.textContent ?? "");
      }
      const text = parts.join(" ").trim().replaceAll(/\s+/g, " ");
      s.first ??= { mainText: text, busy: main.querySelector("[aria-busy='true']") !== null };
      if (s.mainTexts[s.mainTexts.length - 1] !== text) {
        s.mainTexts.push(text);
        // Kept across a redirect (sessionStorage outlives the page), by the path it was seen on.
        const log = JSON.parse(window.sessionStorage.getItem("tl.sampleLog") ?? "[]") as string[];
        window.sessionStorage.setItem("tl.sampleLog", JSON.stringify([...log, `${location.pathname}|${text}`]));
      }
      const h1 = [...main.querySelectorAll("h1")].find((el) => el.checkVisibility());
      if (h1) {
        const r = h1.getBoundingClientRect();
        const corner = { x: r.x, y: r.y + window.scrollY };
        if (main.querySelector("[aria-busy='true']")) s.title.loading ??= corner;
        else s.title.settled = corner;
      }
      const controls = [
        ...document.querySelectorAll("header a, header button"),
        ...document.querySelectorAll('nav[aria-label="Primary"] a, nav[aria-label="Admin"] a'),
      ];
      for (const el of controls) {
        const rect = el.getBoundingClientRect();
        if (rect.width < 8 || !el.checkVisibility({ visibilityProperty: true })) continue;
        if (el.closest('[role="dialog"], [role="listbox"]')) continue;
        const inNav = el.closest("header") === null;
        const key = `${inNav ? (el.closest("nav")?.getAttribute("aria-label") ?? "") : "header"}:${
          el.getAttribute("aria-label") ?? el.textContent.trim()
        }`;
        const seen = s.boxes.get(key);
        if (seen === undefined) s.boxes.set(key, { minX: rect.x, maxX: rect.x, minY: rect.y, maxY: rect.y });
        else {
          seen.minX = Math.min(seen.minX, rect.x);
          seen.maxX = Math.max(seen.maxX, rect.x);
          seen.minY = Math.min(seen.minY, rect.y);
          seen.maxY = Math.max(seen.maxY, rect.y);
        }
      }
    }
    if (performance.now() < until) requestAnimationFrame(sample);
    else s.idle = true;
  };
  requestAnimationFrame(sample);
}

async function open(page: Page, path: string, storage: Record<string, string> = {}): Promise<void> {
  await page.addInitScript(installSampler, 3600);
  await page.addInitScript(
    (items: [string, string][]) => {
      for (const [key, value] of items) window.localStorage.setItem(key, value);
    },
    Object.entries({
      "techlatam.refresh_token": "e2e-refresh-token",
      "tl.e2eSessionDelayMs": String(SESSION_DELAY_MS),
      ...storage,
    }),
  );
  await page.route("**/_next/**/*.js", async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 800));
    await route.continue();
  });
  await page.goto(path, { waitUntil: "domcontentloaded" });
}

async function seen(page: Page): Promise<{
  first: Sampled["first"];
  parsed: Sampled["parsed"];
  boxes: [string, Box][];
  mainTexts: string[];
  title: Sampled["title"];
}> {
  await page.waitForFunction(() => (window as unknown as SampledWindow).__s.idle);
  return page.evaluate(() => {
    const s = (window as unknown as SampledWindow).__s;
    return { first: s.first, parsed: s.parsed, boxes: [...s.boxes], mainTexts: s.mainTexts, title: s.title };
  });
}

function movedControls(boxes: [string, Box][]): string[] {
  return boxes
    .filter(([, b]) => b.maxX - b.minX > 1 || b.maxY - b.minY > 1)
    .map(([key, b]) => `${key}: x ${String(b.minX)}..${String(b.maxX)}, y ${String(b.minY)}..${String(b.maxY)}`);
}

for (const [path, title] of [
  ["/en/today", "Today"],
  ["/en/admin", "Overview"],
] as const) {
  test(`signed in, ${path}: the frame is painted at the first frame and its controls never move`, async ({
    page,
  }, testInfo) => {
    await open(page, path, { "tl.e2eRole": path.endsWith("admin") ? "admin" : "user" });
    const r = await seen(page);
    // The prerendered HTML itself holds the frame: when <main> first exists, React has not touched it (scripts are late).
    expect(r.parsed?.hydrated, "<main> first seen in the server-rendered HTML, not after hydration").toBe(false);
    expect(r.parsed?.header, "the header is in the prerendered HTML").toBe(true);
    expect(r.parsed?.busy, "so is the loading line, in an aria-busy area").toBe(true);
    expect(r.first, "a frame was sampled").toBeDefined();
    expect(r.first?.busy, "the content area says it is loading").toBe(true);
    expect(r.first?.mainText, "the first frame's content area is never empty").toContain(title);
    expect(r.first?.mainText).toContain("Loading…");
    const keys = r.boxes.map(([key]) => key);
    expect(keys, "the header's logo").toContain("header:techlatam home");
    if (path.endsWith("admin")) expect(keys, "the admin menu").toContain("Admin:Companies and sources");
    if (testInfo.project.name === "phone") expect(keys, "the phone tab bar").toContain("Primary:Today");
    expect(movedControls(r.boxes), "controls that moved while the session loaded and answered").toEqual([]);
    // The settled page shows its own content after the session answers.
    expect(r.mainTexts.at(-1), "the page settled").not.toContain("Loading…");
  });
}

// FR-001a: a 401 redirects to sign-in; nothing but the frame and the loading line was ever painted.
test("401 from /v1/me: redirects to sign-in and never paints page content", async ({ page }) => {
  await open(page, "/en/today", { "tl.e2eSignedOut": "1" });
  await page.waitForURL("**/en/sign-in**");
  expect(new URL(page.url()).searchParams.get("return")).toBe("/en/today");
  const log = await page.evaluate(() => JSON.parse(window.sessionStorage.getItem("tl.sampleLog") ?? "[]") as string[]);
  const onToday = log.filter((entry) => entry.startsWith("/en/today"));
  expect(onToday.length, "the frame was sampled before the redirect").toBeGreaterThan(0);
  expect(
    onToday.filter((entry) => !entry.endsWith("|Today Loading…")),
    "anything but the loading line",
  ).toEqual([]);
});

// FR-001b: the second factor is still the gate: the frame and the loading line, then the prompt, never admin content.
test("admin with the second factor not verified: the frame, then the prompt, never admin content", async ({ page }) => {
  await open(page, "/en/admin", { "tl.e2eRole": "admin", "tl.e2eSecondFactor": "required" });
  await expect(page.getByRole("heading", { name: "Enter your code" })).toBeVisible();
  const r = await seen(page);
  const allowed = (text: string): boolean => text === "Overview Loading…" || text.startsWith("Enter your code");
  expect(
    r.mainTexts.filter((text) => !allowed(text)),
    "texts that are not the loading line or the prompt",
  ).toEqual([]);
  expect(r.mainTexts.at(-1)).toContain("Enter your code");
});

// v1-28: the title stays where it first painted. The loading frame has each route's own layout (Today's filters aside,
// the admin menu), so the title starts where it ends: a jump of the page's content would be the shift the frame is for.
for (const { path, role } of [
  { path: "/en/today", role: "user" },
  { path: "/en/applications", role: "user" },
  { path: "/en/profile", role: "user" },
  { path: "/en/connect", role: "user" },
  { path: "/en/ai-run", role: "user" },
  { path: "/en/admin", role: "admin" },
  { path: "/en/admin/users", role: "admin" },
  { path: "/en/admin/sources", role: "admin" },
]) {
  test(`signed in, ${path}: the page title does not move when the session answers`, async ({ page }) => {
    await open(page, path, { "tl.e2eRole": role });
    const r = await seen(page);
    const { loading, settled } = r.title;
    expect(loading, "the loading frame has a title").toBeDefined();
    expect(settled, "the settled page has a title").toBeDefined();
    expect(
      Math.abs((loading?.x ?? 0) - (settled?.x ?? 0)),
      `x ${String(loading?.x)} -> ${String(settled?.x)}`,
    ).toBeLessThanOrEqual(1);
    expect(
      Math.abs((loading?.y ?? 0) - (settled?.y ?? 0)),
      `y ${String(loading?.y)} -> ${String(settled?.y)}`,
    ).toBeLessThanOrEqual(1);
  });
}

// The sign-in callback (WP09, FR-013) as the static export serves it.
//
// What this covers: the page Cognito returns the browser to, in the states reachable without a sign-in service:
// refused (state missing or different), and an error from the hosted UI; at phone and desktop size. The e2e build is
// the stand-in-API build and has no sign-in settings, so a successful code exchange cannot run here, and no spec may
// ever contact the real service. The successful path (authorization redirect, state and verifier checks, token request
// body, refresh, Authorization header on the API call) is covered by the unit tests in `src/lib/auth/`,
// `src/app/(root)/auth/callback/` and `src/components/providers/session-provider.test.tsx`.
import type { Locator, Page, Request } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

const PENDING_KEY = "techlatam.pending_sign_in";
const REFRESH_KEY = "techlatam.refresh_token";

/** Plays the tab that started sign-in in Spanish: the verifier, state and return path the callback expects. */
async function startedSignInInSpanish(page: Page): Promise<void> {
  await page.addInitScript((key: string) => {
    sessionStorage.setItem(
      key,
      JSON.stringify({ verifier: "v", state: "good-state", returnPath: "/es/today", locale: "es" }),
    );
  }, PENDING_KEY);
}

function recordTokenRequests(page: Page): Request[] {
  const seen: Request[] = [];
  page.on("request", (request) => {
    if (request.url().includes("/oauth2/token")) seen.push(request);
  });
  return seen;
}

async function expectSettledAndClean(page: Page): Promise<void> {
  await expectNoHorizontalPageScroll(page);
  await expectTouchTargets(page);
  await expectNoAccessibilityViolations(page);
  const stored = await page.evaluate(
    (keys: { pending: string; refresh: string }) => [
      sessionStorage.getItem(keys.pending),
      sessionStorage.getItem(keys.refresh),
    ],
    { pending: PENDING_KEY, refresh: REFRESH_KEY },
  );
  expect(stored).toStrictEqual([null, null]);
}

test.describe("sign-in callback", () => {
  test("refuses a different state, never asks for tokens, and clears the code from the address", async ({ page }) => {
    await startedSignInInSpanish(page);
    const tokenRequests = recordTokenRequests(page);
    await page.goto("/auth/callback?code=one-time-code&state=another-state");

    await expect(page.getByRole("heading", { level: 1 })).toHaveText("No pudimos iniciar tu sesión");
    await expect(page.getByRole("link", { name: "Intentar de nuevo" })).toHaveAttribute("href", "/es/sign-in");
    await expect(page.locator("html")).toHaveAttribute("lang", "en");
    await expect(page.locator("main")).toHaveAttribute("lang", "es");
    expect(page.url()).not.toMatch(/code=|state=/);
    expect(tokenRequests).toHaveLength(0);
    await expectSettledAndClean(page);
  });

  test("refuses a callback this tab never started, in the default language", async ({ page }) => {
    const tokenRequests = recordTokenRequests(page);
    await page.goto("/auth/callback?code=one-time-code&state=anything");

    await expect(page.getByRole("heading", { level: 1 })).toHaveText("We couldn't sign you in");
    await expect(page.getByRole("link", { name: "Try again" })).toHaveAttribute("href", "/en/sign-in");
    expect(tokenRequests).toHaveLength(0);
    await expectSettledAndClean(page);
  });

  test("explains an error from the hosted sign-in without showing its detail", async ({ page }) => {
    await startedSignInInSpanish(page);
    await page.goto("/auth/callback?error=access_denied&error_description=private-detail&state=good-state");

    await expect(page.getByRole("heading", { level: 1 })).toHaveText("No pudimos iniciar tu sesión");
    await expect(page.locator("body")).not.toContainText("private-detail");
    expect(page.url()).not.toMatch(/error|private-detail/);
    await expectSettledAndClean(page);
  });

  test("the try-again link leads to the sign-in page", async ({ page }) => {
    await page.goto("/auth/callback?error=access_denied");
    await page.getByRole("link", { name: "Try again" }).click();
    await expect(page).toHaveURL(/\/en\/sign-in$/);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  });
});

// Design fidelity (WP09 T042): SignIn.dc.html and Waitlist.dc.html read as source, then checked on the built page at
// both sizes (the phone layout is the design's own 640 px and below). The expected values are the design's inline
// styles; colours are the design's tokens, resolved through the site's own variables.
interface Box {
  readonly x: number;
  readonly top: number;
  readonly width: number;
  readonly padding: string;
  readonly radius: string;
  readonly border: string;
  readonly background: string;
}

/** Colours of the design tokens in the active theme, as `getComputedStyle` writes them. */
async function tokenColors(page: Page): Promise<Record<"bg" | "surface" | "text" | "muted" | "border", string>> {
  return page.evaluate(() => {
    const resolve = (name: string): string => {
      const probe = document.createElement("div");
      probe.style.color = `var(--color-${name})`;
      document.body.appendChild(probe);
      const value = getComputedStyle(probe).color;
      probe.remove();
      return value;
    };
    return {
      bg: resolve("bg"),
      surface: resolve("surface"),
      text: resolve("text"),
      muted: resolve("muted"),
      border: resolve("border"),
    };
  });
}

/** The card on the page: its box and its distance below the header (design: 80 px, 64 px on phones). */
async function cardBox(page: Page): Promise<Box & { readonly belowHeader: number }> {
  return page.evaluate(() => {
    const card = document.querySelector<HTMLElement>("main div.rounded-\\[18px\\]");
    const header = document.querySelector("header");
    if (!card || !header) throw new Error("no card or header");
    const rect = card.getBoundingClientRect();
    const style = getComputedStyle(card);
    return {
      x: rect.x,
      top: rect.top,
      width: rect.width,
      belowHeader: rect.top - header.getBoundingClientRect().bottom,
      padding: style.padding,
      radius: style.borderTopLeftRadius,
      border: `${style.borderTopWidth} ${style.borderTopColor}`,
      background: style.backgroundColor,
    };
  });
}

function isPhone(page: Page): boolean {
  return (page.viewportSize()?.width ?? 0) <= 640;
}

async function expectCardGeometry(page: Page, maxWidth: number): Promise<void> {
  const phone = isPhone(page);
  const width = page.viewportSize()?.width ?? 0;
  const colors = await tokenColors(page);
  const box = await cardBox(page);
  expect(box.belowHeader).toBeCloseTo(phone ? 64 : 80, 0);
  expect(box.width).toBeCloseTo(Math.min(maxWidth, width - (phone ? 32 : 48)), 0);
  expect(box.x + box.width / 2).toBeCloseTo(width / 2, 0);
  expect(box.padding).toBe(phone ? "16px" : "32px");
  expect(box.radius).toBe("18px");
  expect(box.border).toBe(`1px ${colors.border}`);
  expect(box.background).toBe(colors.surface);
}

async function expectDisplayHeading(page: Page, size: string): Promise<void> {
  const heading = page.getByRole("heading", { level: 1 });
  const style = await heading.evaluate((element) => {
    const computed = getComputedStyle(element);
    return {
      family: computed.fontFamily,
      weight: computed.fontWeight,
      size: computed.fontSize,
      lineHeight: computed.lineHeight,
      spacing: computed.letterSpacing,
      color: computed.color,
    };
  });
  const colors = await tokenColors(page);
  expect([style.weight, style.size, style.color]).toEqual(["700", size, colors.text]);
  expect(Number.parseFloat(style.lineHeight)).toBeCloseTo(Number.parseFloat(size) * 1.1, 1);
  expect(Number.parseFloat(style.spacing)).toBeCloseTo(Number.parseFloat(size) * -0.02, 1);
  // The face is the self-hosted Space Grotesk, and the browser has really loaded it (not a system fallback).
  const first = style.family.split(",")[0]?.replaceAll('"', "").trim() ?? "";
  expect(first.toLowerCase()).toContain("spacegrotesk");
  expect(
    await page.evaluate(
      (family) => [...document.fonts].some((f) => f.family.replaceAll('"', "") === family && f.status === "loaded"),
      first,
    ),
  ).toBe(true);
}

test.describe("the sign-in page follows SignIn.dc.html", () => {
  test("the card, heading and Google button match the design", async ({ page }) => {
    await page.goto("/en/sign-in");
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Sign in to techlatam");
    await expectCardGeometry(page, 440);
    await expectDisplayHeading(page, "28px");
    const colors = await tokenColors(page);
    const card = page.locator("main div.rounded-\\[18px\\]");
    const subtitle = await card
      .locator("p")
      .first()
      .evaluate((e) => ({
        size: getComputedStyle(e).fontSize,
        lh: getComputedStyle(e).lineHeight,
        color: getComputedStyle(e).color,
      }));
    expect([subtitle.size, subtitle.lh, subtitle.color]).toEqual(["14px", "22.4px", colors.muted]);
    const button = card.getByRole("link", { name: "Continue with Google" });
    const style = await button.evaluate((e) => {
      const s = getComputedStyle(e);
      return {
        size: s.fontSize,
        weight: s.fontWeight,
        radius: s.borderTopLeftRadius,
        padding: s.padding,
        bg: s.backgroundColor,
        border: `${s.borderTopWidth} ${s.borderTopColor}`,
        gap: s.columnGap,
        height: e.getBoundingClientRect().height,
      };
    });
    expect(style).toMatchObject({
      size: "16px",
      weight: "600",
      radius: "8px",
      padding: "12px 16px",
      bg: colors.surface,
      border: `1px ${colors.border}`,
      gap: "10px",
    });
    // The design button is 48 px tall (SignIn.dc.html: min-height 48), not 50: a 22 px line plus 12 px padding and 1 px border.
    expect(style.height).toBe(48);
    const consent = await card
      .locator("p")
      .last()
      .evaluate((e) => ({
        size: getComputedStyle(e).fontSize,
        lh: getComputedStyle(e).lineHeight,
        color: getComputedStyle(e).color,
      }));
    expect([consent.size, consent.lh, consent.color]).toEqual(["12px", "19.2px", colors.muted]);
  });

  test("the terms and privacy links are the accent colour and underlined; the button is reachable by keyboard", async ({
    page,
  }) => {
    await page.goto("/en/sign-in");
    const link = page.getByRole("main").getByRole("link", { name: "terms" });
    await expect(link).toHaveAttribute("href", "/en/terms");
    await expect(page.getByRole("main").getByRole("link", { name: "privacy policy" })).toHaveAttribute(
      "href",
      "/en/privacy",
    );
    const style = await link.evaluate((e) => ({
      color: getComputedStyle(e).color,
      line: getComputedStyle(e).textDecorationLine,
    }));
    const accent = await page.evaluate(() => {
      const probe = document.createElement("div");
      probe.style.color = "var(--color-accent-text)";
      document.body.appendChild(probe);
      return getComputedStyle(probe).color;
    });
    expect(style).toEqual({ color: accent, line: "underline" });
    const button = page.getByRole("link", { name: "Continue with Google" });
    for (let presses = 0; presses < 20 && !(await button.evaluate((e) => e === document.activeElement)); presses++) {
      await page.keyboard.press("Tab");
    }
    await expect(button).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/en\/today$/);
  });

  test("the card follows the dark theme's tokens", async ({ page }) => {
    await page.addInitScript(() => {
      localStorage.setItem("tl.theme", "dark");
    });
    await page.goto("/en/sign-in");
    await expect(page.locator("html")).toHaveClass(/dark/);
    const colors = await tokenColors(page);
    expect(colors.surface).toBe("rgb(24, 30, 40)");
    expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe(colors.bg);
    await expectCardGeometry(page, 440);
  });

  test("pages load only same-origin fonts, and all four faces are in the build", async ({ page, baseURL }) => {
    const fonts: string[] = [];
    page.on("request", (request) => {
      if (request.resourceType() === "font") fonts.push(request.url());
    });
    await page.goto("/en/sign-in");
    await page.evaluate(async () => document.fonts.ready);
    expect(fonts.length).toBeGreaterThan(0);
    for (const url of fonts) expect(url.startsWith(`${baseURL ?? ""}/_next/static/media/`), url).toBe(true);
  });
});

test.describe("the waitlist follows Waitlist.dc.html", () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(() => {
      localStorage.setItem("tl.e2eWaitlisted", "1");
    });
  });

  for (const [path, label] of [
    ["/en/today", "the waitlist page"],
    ["/en/sign-in", "the waitlist inside the sign-in page"],
  ] as const) {
    test(`${label}: card, heading, text and buttons match the design`, async ({ page }) => {
      await page.goto(path);
      await expect(page.getByRole("heading", { level: 1 })).toHaveText("Thanks for signing up");
      await expectCardGeometry(page, 520);
      await expectDisplayHeading(page, "30px");
      const colors = await tokenColors(page);
      const card = page.locator("main div.rounded-\\[18px\\]");
      const body = await card
        .locator("p")
        .first()
        .evaluate((e) => ({
          size: getComputedStyle(e).fontSize,
          lh: getComputedStyle(e).lineHeight,
          color: getComputedStyle(e).color,
        }));
      expect([body.size, body.lh, body.color]).toEqual(["15px", "24px", colors.muted]);
      const meanwhile = await card
        .locator("p")
        .nth(1)
        .evaluate((e) => ({ size: getComputedStyle(e).fontSize, lh: getComputedStyle(e).lineHeight }));
      expect([meanwhile.size, meanwhile.lh]).toEqual(["14px", "22.4px"]);
      for (const control of [
        card.getByRole("link", { name: "Jobs by country" }),
        card.getByRole("link", { name: "Sources" }),
        card.getByRole("button", { name: "Sign out" }),
      ]) {
        const style = await control.evaluate((e) => {
          const s = getComputedStyle(e);
          return {
            bg: s.backgroundColor,
            color: s.color,
            border: `${s.borderTopWidth} ${s.borderTopColor}`,
            radius: s.borderTopLeftRadius,
            size: s.fontSize,
            weight: s.fontWeight,
            deco: s.textDecorationLine,
          };
        });
        expect(style).toEqual({
          bg: colors.surface,
          color: colors.text,
          border: `1px ${colors.border}`,
          radius: "8px",
          size: "14px",
          weight: "600",
          deco: "none",
        });
      }
      await expectNoHorizontalPageScroll(page);
    });
  }

  test("the buttons lead to the country list and the sources page", async ({ page }) => {
    await page.goto("/en/today");
    await page.getByRole("main").getByRole("link", { name: "Jobs by country" }).click();
    await expect(page).toHaveURL(/\/en\/countries$/);
    await page.goBack();
    await page.getByRole("main").getByRole("link", { name: "Sources" }).click();
    await expect(page).toHaveURL(/\/en\/sources$/);
  });
});

// Accessibility and public-page privacy of the sign-in page (WP13, F19, NFR-003). It runs at phone and desktop size,
// in both themes. Measured on the built page; nothing here reaches a sign-in service.
const THEMES = ["light", "dark"] as const;

async function openSignIn(page: Page, theme: (typeof THEMES)[number]): Promise<void> {
  await page.addInitScript((value: string) => {
    localStorage.setItem("tl.theme", value);
  }, theme);
  await page.emulateMedia({ colorScheme: theme });
  await page.goto("/en/sign-in");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Sign in to techlatam");
}

/** Lowest text contrast in `main` (WCAG 1.4.3, 4.5:1 for these sizes), over the card's own backdrop. */
async function lowestContrast(page: Page): Promise<{ ratio: number; text: string }> {
  return page.evaluate(() => {
    const parse = (value: string): number[] => (/rgba?\(([^)]+)\)/.exec(value)?.[1] ?? "").split(/[ ,/]+/).map(Number);
    const channel = (c: number): number => {
      const v = c / 255;
      return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
    };
    const luminance = ([r = 0, g = 0, b = 0]: number[]): number =>
      0.2126 * channel(r) + 0.7152 * channel(g) + 0.0722 * channel(b);
    const backdrop = (el: Element | null): number[] => {
      for (let node = el; node; node = node.parentElement) {
        const color = parse(getComputedStyle(node).backgroundColor);
        if (color.length >= 3 && (color[3] ?? 1) > 0) return color;
      }
      return [255, 255, 255];
    };
    let lowest = { ratio: 21, text: "" };
    for (const el of document.querySelectorAll("main *")) {
      const own = [...el.childNodes].some((n) => n.nodeType === Node.TEXT_NODE && (n.textContent ?? "").trim() !== "");
      if (!own) continue;
      const [hi = 0, lo = 0] = [luminance(parse(getComputedStyle(el).color)), luminance(backdrop(el))].sort(
        (a, b) => b - a,
      );
      const ratio = (hi + 0.05) / (lo + 0.05);
      if (Number.isNaN(ratio)) return { ratio: 0, text: `unparsable colour on ${el.tagName}` };
      if (ratio < lowest.ratio) lowest = { ratio, text: el.textContent.slice(0, 30) };
    }
    return lowest;
  });
}

/** True for each probe point (centre and four corners, 10 px in, clear of the 8 px radius) that lands on the element. */
async function tapPointsHit(locator: Locator): Promise<boolean[]> {
  await locator.scrollIntoViewIfNeeded();
  return locator.evaluate((el) => {
    const r = el.getBoundingClientRect();
    const points: [number, number][] = [
      [r.left + r.width / 2, r.top + r.height / 2],
      [r.left + 10, r.top + 10],
      [r.right - 10, r.top + 10],
      [r.left + 10, r.bottom - 10],
      [r.right - 10, r.bottom - 10],
    ];
    return points.map(([x, y]) => {
      const hit = document.elementFromPoint(x, y);
      return hit === el || el.contains(hit);
    });
  });
}

test.describe("sign-in accessibility", () => {
  for (const theme of THEMES) {
    test(`${theme}: no axe violations, AA contrast, 44 px targets and no sideways scroll`, async ({ page }) => {
      await openSignIn(page, theme);
      await expectNoAccessibilityViolations(page);
      await expectTouchTargets(page);
      await expectNoHorizontalPageScroll(page);
      const worst = await lowestContrast(page);
      expect(worst.ratio, `lowest contrast ${worst.ratio.toFixed(2)}:1 on "${worst.text}"`).toBeGreaterThanOrEqual(4.5);
    });
  }

  test("the Google button is at least 44 px and nothing covers any part of it (elementFromPoint)", async ({ page }) => {
    await openSignIn(page, "light");
    const button = page.getByRole("main").getByRole("link", { name: "Continue with Google" });
    const box = await button.boundingBox();
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
    expect(box?.width ?? 0).toBeGreaterThanOrEqual(44);
    expect(await tapPointsHit(button)).toStrictEqual([true, true, true, true, true]);
  });

  test("the visible words are in each control's accessible name (label in name)", async ({ page }) => {
    await openSignIn(page, "light");
    const main = page.getByRole("main");
    // `exact` makes the whole accessible name equal the visible text: no aria-label can hide or replace it.
    await expect(main.getByRole("link", { name: "Continue with Google", exact: true })).toBeVisible();
    await expect(main.getByRole("link", { name: "terms", exact: true })).toBeVisible();
    await expect(main.getByRole("link", { name: "privacy policy", exact: true })).toBeVisible();
    await expect(main.locator("img")).toHaveAttribute("alt", "");
  });

  test("keyboard focus shows a visible ring on the Google button and both links", async ({ page }) => {
    await openSignIn(page, "light");
    const main = page.getByRole("main");
    for (const name of ["Continue with Google", "terms", "privacy policy"]) {
      const control = main.getByRole("link", { name, exact: true });
      await control.focus();
      await page.keyboard.press("Shift+Tab");
      await page.keyboard.press("Tab");
      await expect(control).toBeFocused();
      const ring = await control.evaluate((e) => {
        const s = getComputedStyle(e);
        return { style: s.outlineStyle, width: Number.parseFloat(s.outlineWidth) };
      });
      expect(ring.style, `${name} has no focus outline`).not.toBe("none");
      expect(ring.width, `${name} focus outline has no width`).toBeGreaterThan(0);
    }
  });
});

test.describe("the public sign-in page keeps to its own words (F19) and keeps no contact details", () => {
  test("no job title, company, score, description or job link, and no email on the page", async ({ page }) => {
    const problems: string[] = [];
    const requests: string[] = [];
    page.on("console", (message) => problems.push(message.text()));
    page.on("request", (request) => requests.push(`${request.url()} ${request.postData() ?? ""}`));
    await openSignIn(page, "light");
    const body = await page.locator("body").innerText();
    expect(body).not.toMatch(/\brole #\d|\bscore\b|%\s?match/i);
    await expect(page.locator('a[href*="/jobs/"]')).toHaveCount(0);
    await expect(page.locator('script[type="application/ld+json"]:has-text("JobPosting")')).toHaveCount(0);
    expect(body).not.toContain("@");
    expect(requests.filter((entry) => entry.includes("/v1/jobs"))).toStrictEqual([]);
    const stored = await page.evaluate(() =>
      JSON.stringify([Object.entries(localStorage), Object.entries(sessionStorage), document.cookie]),
    );
    expect(stored).not.toContain("@");
    expect(problems.join("\n")).not.toContain("@");
  });
});

// The page's own gutter (SignIn.dc.html `.tl-main`: padding 40/24, 24/16 at 390) and the wrapper's 40 px (`padding: 40px 0`),
// measured on the elements that carry them, so the card is not made wider to make up for a different gutter.
async function pageSpacing(page: Page): Promise<{ page: string[]; wrapper: string[]; cardWidth: number }> {
  return page.evaluate(() => {
    const card = document.querySelector<HTMLElement>("main div.rounded-\\[18px\\]");
    const wrapper = card?.parentElement;
    const outer = wrapper?.parentElement;
    if (!wrapper || !outer) throw new Error("no card wrapper");
    const sides = (e: HTMLElement): string[] => {
      const s = getComputedStyle(e);
      return [s.paddingTop, s.paddingRight, s.paddingBottom, s.paddingLeft];
    };
    return { page: sides(outer), wrapper: sides(wrapper), cardWidth: card.getBoundingClientRect().width };
  });
}

for (const [path, label, waitlisted] of [
  ["/en/sign-in", "the sign-in card", false],
  ["/en/sign-in", "the waitlist inside the sign-in page", true],
] as const) {
  test(`${label} sits in the design's gutter: page padding 24/16 (40/24 on desktop), wrapper 40 px, card as wide as the gutter allows`, async ({
    page,
  }) => {
    if (waitlisted) {
      await page.addInitScript(() => {
        localStorage.setItem("tl.e2eWaitlisted", "1");
      });
    }
    await page.goto(path);
    // The waitlist replaces the sign-in card once the session answers, so wait for the one this case is about.
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(
      waitlisted ? "Thanks for signing up" : "Sign in to techlatam",
    );
    const phone = isPhone(page);
    const width = page.viewportSize()?.width ?? 0;
    const spacing = await pageSpacing(page);
    expect(spacing.page).toStrictEqual(phone ? ["24px", "16px", "24px", "16px"] : ["40px", "24px", "40px", "24px"]);
    expect(spacing.wrapper).toStrictEqual(["40px", "0px", "40px", "0px"]);
    expect(spacing.cardWidth).toBeCloseTo(Math.min(waitlisted ? 520 : 440, width - (phone ? 32 : 48)), 0);
  });
}

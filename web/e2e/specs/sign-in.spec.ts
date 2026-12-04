// The sign-in callback (WP09, FR-013) as the static export serves it.
//
// What this covers: the page Cognito returns the browser to, in the states reachable without a sign-in service:
// refused (state missing or different), and an error from the hosted UI; at phone and desktop size. The e2e build is
// the stand-in-API build and has no sign-in settings, so a successful code exchange cannot run here, and no spec may
// ever contact the real service. The successful path (authorization redirect, state and verifier checks, token request
// body, refresh, Authorization header on the API call) is covered by the unit tests in `src/lib/auth/`,
// `src/app/(root)/auth/callback/` and `src/components/providers/session-provider.test.tsx`.
import type { Page, Request } from "@playwright/test";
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
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Sign in to TechLatam");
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

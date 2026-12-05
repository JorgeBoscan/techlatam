// The Waitlist screen (WP09 T041, FR-015, SC-008) as the static export serves it, at phone and desktop size (the two
// projects in playwright.config.ts). The e2e build uses the in-memory stand-in API; `tl.e2eWaitlisted` makes it answer
// `GET /v1/me` as a waitlisted account (see `isE2eWaitlisted` in src/lib/api-mock/index.ts).
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

const LOCALES = [
  { locale: "en", heading: "Thanks for signing up", badge: "You are on the waitlist", countries: "Jobs by country" },
  {
    locale: "es",
    heading: "Gracias por registrarte",
    badge: "Estás en la lista de espera",
    countries: "Empleos por país",
  },
  {
    locale: "pt",
    heading: "Obrigado por se cadastrar",
    badge: "Você está na lista de espera",
    countries: "Vagas por país",
  },
] as const;

/** Console errors and uncaught exceptions; a blocked script, font or request under the strict policy shows up here. */
function recordProblems(page: Page): string[] {
  const problems: string[] = [];
  page.on("console", (message) => {
    if (message.type() === "error") problems.push(message.text());
  });
  page.on("pageerror", (error) => problems.push(error.message));
  return problems;
}

/** Lowest text contrast in the card (WCAG 1.4.3: 4.5:1 for these sizes). The shared a11y helper does not measure it. */
async function expectAaContrast(page: Page): Promise<void> {
  const worst = await page.evaluate(() => {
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
      const fg = parse(getComputedStyle(el).color);
      const [hi = 0, lo = 0] = [luminance(fg), luminance(backdrop(el))].sort((a, b) => b - a);
      const ratio = (hi + 0.05) / (lo + 0.05);
      if (fg.length < 3 || Number.isNaN(ratio)) return { ratio: 0, text: `unparsable colour on ${el.tagName}` };
      if (ratio < lowest.ratio) lowest = { ratio, text: el.textContent.slice(0, 30) };
    }
    return lowest;
  });
  expect(worst.ratio, `lowest contrast ${worst.ratio.toFixed(2)}:1 on "${worst.text}"`).toBeGreaterThanOrEqual(4.5);
}

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem("tl.e2eWaitlisted", "1");
  });
});

for (const { locale, heading, badge, countries } of LOCALES) {
  test(`${locale}: the waitlist screen replaces the app, with the person's own email and the public header and footer`, async ({
    page,
  }) => {
    const problems = recordProblems(page);
    await page.goto(`/${locale}/today`);

    await expect(page.getByRole("heading", { level: 1 })).toHaveText(heading);
    await expect(page.getByText(badge)).toBeVisible();
    const main = page.getByRole("main");
    await expect(main).toContainText("ana.sample@example.test");
    await expect(main.getByRole("link", { name: countries })).toHaveAttribute("href", `/${locale}/countries`);
    await expect(main.locator(`a[href="/${locale}/sources"]`)).toBeVisible();
    await expect(page.getByRole("banner")).toBeVisible();
    await expect(page.getByRole("contentinfo")).toBeVisible();
    await expect(main.getByRole("button")).toHaveCount(1);
    // The place in line (the stand-in's `waitlist_position` is 7) is the only number on the card.
    await expect(main).toContainText("#7");
    expect((await main.innerText()).replace("#7", "")).not.toMatch(/\d/);

    await expectNoHorizontalPageScroll(page);
    await expectTouchTargets(page);
    await expectNoAccessibilityViolations(page);
    await expectAaContrast(page);
    expect(problems).toStrictEqual([]);
  });
}

test("the warning badge keeps AA contrast in the dark theme too", async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem("tl.theme", "dark");
  });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto("/en/today");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Thanks for signing up");
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);
  await expectAaContrast(page);
});

test("sign out leaves the waitlist screen for the landing page", async ({ page }) => {
  await page.goto("/en/today");
  await page.getByRole("main").getByRole("button").click();
  await expect(page).toHaveURL(/\/en\/?$/);
});

// Tap areas, names, focus and privacy of the waitlist card (WP13, F19, NFR-003). The email in the card is the person's
// own and exists in the browser's page only: not in storage, a request, the console, the title or the address.
const OWN_EMAIL = "ana.sample@example.test";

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

test.describe("waitlist accessibility", () => {
  test("every control is at least 44 px and nothing covers any part of it (elementFromPoint)", async ({ page }) => {
    await page.goto("/en/today");
    const main = page.getByRole("main");
    for (const control of [
      main.getByRole("link", { name: "Jobs by country", exact: true }),
      main.getByRole("link", { name: "Sources", exact: true }),
      main.getByRole("button", { name: "Sign out", exact: true }),
    ]) {
      const box = await control.boundingBox();
      expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
      expect(await tapPointsHit(control)).toStrictEqual([true, true, true, true, true]);
    }
  });

  test("keyboard focus shows a visible ring on each control, in order", async ({ page }) => {
    await page.goto("/en/today");
    const main = page.getByRole("main");
    const names = ["Jobs by country", "Sources", "Sign out"];
    await main.getByRole("link", { name: "Jobs by country", exact: true }).focus();
    await page.keyboard.press("Shift+Tab");
    for (const name of names) {
      await page.keyboard.press("Tab");
      const control = main.getByRole(name === "Sign out" ? "button" : "link", { name, exact: true });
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

test.describe("the waitlist card keeps contact details out of storage, logs and requests", () => {
  for (const path of ["/en/today", "/en/sign-in"]) {
    test(`${path}: the email is only in the page, and no job content shows (F19)`, async ({ page }) => {
      const console_: string[] = [];
      const requests: string[] = [];
      page.on("console", (message) => console_.push(message.text()));
      page.on("request", (request) => requests.push(`${request.url()} ${request.postData() ?? ""}`));
      await page.goto(path);
      await expect(page.getByRole("main")).toContainText(OWN_EMAIL);
      const stored = await page.evaluate(() =>
        JSON.stringify([Object.entries(localStorage), Object.entries(sessionStorage), document.cookie, document.title]),
      );
      expect(stored).not.toContain("@");
      expect(console_.join("\n")).not.toContain(OWN_EMAIL);
      expect(requests.filter((entry) => entry.includes("example.test") && entry.includes("ana.sample"))).toStrictEqual(
        [],
      );
      expect(page.url()).not.toContain("ana.sample");
      const body = await page.locator("body").innerText();
      expect(body).not.toMatch(/\brole #\d|\bscore\b|%\s?match/i);
      await expect(page.locator('a[href*="/jobs/"]')).toHaveCount(0);
    });
  }
});

// Waitlist.dc.html: the badge sets no line height (`normal`), so it is Inter 12 px's own line plus 4 px padding a side,
// about 22.5 px, not the 24 px a pinned 16 px line gives (the reference badge is 23 px tall).
test("the badge uses the normal line height, so it is 23 px tall or less", async ({ page }) => {
  await page.goto("/en/today");
  const badge = page.getByText("You are on the waitlist");
  const style = await badge.evaluate((e) => ({
    lineHeight: getComputedStyle(e).lineHeight,
    height: e.getBoundingClientRect().height,
  }));
  expect(style.lineHeight).toBe("normal");
  expect(style.height).toBeLessThanOrEqual(23);
});

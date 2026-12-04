// The Waitlist screen (WP09 T041, FR-015, SC-008) as the static export serves it, at phone and desktop size (the two
// projects in playwright.config.ts). The e2e build uses the in-memory stand-in API; `tl.e2eWaitlisted` makes it answer
// `GET /v1/me` as a waitlisted account (see `isE2eWaitlisted` in src/lib/api-mock/index.ts).
import type { Page } from "@playwright/test";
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
    // No place in line: the API has no queue position.
    expect(await main.innerText()).not.toMatch(/#\s*\d|\d/);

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

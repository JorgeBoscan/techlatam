import { expect, type Locator, type Page, test } from "@playwright/test";

import { expectTouchTargets } from "../../helpers";

// Interactions and accessibility of docs/design/pages/Main.dc.html below the hero (the hero has its own
// spec). The source defines: the four FAQ <details>, the header's anchors with `[id]{scroll-margin-top:84px}`,
// and the links of each section. It defines no hover or focus style for these sections.
const ROUTE = "/en";

test.beforeEach(async ({ page }) => {
  await page.goto(ROUTE);
});

test.describe("FAQ details", () => {
  for (const index of [0, 1, 2, 3]) {
    test(`item ${String(index + 1)} opens and closes with a click`, async ({ page }) => {
      const item = page.locator("#faq details").nth(index);
      await expect(item).not.toHaveAttribute("open", "");
      await expect(item.locator("p")).toBeHidden();
      await item.locator("summary").click();
      await expect(item).toHaveAttribute("open", "");
      await expect(item.locator("p")).toBeVisible();
      await item.locator("summary").click();
      await expect(item).not.toHaveAttribute("open", "");
      await expect(item.locator("p")).toBeHidden();
    });
  }

  test("items open independently and the keyboard works", async ({ page }) => {
    const items = page.locator("#faq details");
    await items.nth(0).locator("summary").click();
    await items.nth(2).locator("summary").focus();
    await page.keyboard.press("Enter");
    await expect(items.nth(0)).toHaveAttribute("open", "");
    await expect(items.nth(2)).toHaveAttribute("open", "");
    await expect(items.nth(1)).not.toHaveAttribute("open", "");
    await page.keyboard.press("Space");
    await expect(items.nth(2)).not.toHaveAttribute("open", "");
  });

  test("the summary shows no disclosure marker, as in the source", async ({ page }) => {
    const style = await page
      .locator("#faq summary")
      .first()
      .evaluate((el) => getComputedStyle(el).listStyleType);
    expect(style).toBe("none");
  });
});

const ANCHORS = ["how", "ai", "countries", "faq"] as const;

async function expectSectionBelowHeader(page: Page, id: string): Promise<void> {
  const section = page.locator(`#${id}`);
  await expect.poll(() => section.evaluate((el) => el.getBoundingClientRect().top)).toBeGreaterThanOrEqual(83);
  expect(await section.evaluate((el) => getComputedStyle(el).scrollMarginTop)).toBe("84px");
}

test.describe("header anchors scroll to their sections, 84 px below the top", () => {
  for (const id of ANCHORS) {
    test(`#${id} from the URL`, async ({ page }) => {
      await page.goto(`${ROUTE}#${id}`);
      await expectSectionBelowHeader(page, id);
    });

    test(`#${id} from the header link`, async ({ page }) => {
      // The header is WP02's: on the phone its links sit in the menu drawer.
      const phone = (page.viewportSize()?.width ?? 0) <= 640;
      if (phone) {
        await page.getByRole("button", { name: "Open menu" }).click();
      }
      const link = page.locator(`a[href$="#${id}"]:visible`).first();
      await link.click();
      await expectSectionBelowHeader(page, id);
    });
  }
});

test.describe("calls to action navigate", () => {
  const LINKS: readonly { name: string; scope: string; href: string }[] = [
    { name: "How we credit them", scope: '[aria-label="Where jobs come from"]', href: "/en/sources" },
    { name: "Connect your AI", scope: "#ai", href: "/en/connect" },
    { name: "View posting", scope: '[aria-label="Why techlatam"]', href: "/en/sign-in" },
    { name: "All countries", scope: "#countries", href: "/en/countries" },
    { name: "Get started free", scope: "section:last-of-type", href: "/en/sign-in" },
  ];
  for (const { name, scope, href } of LINKS) {
    test(`"${name}" goes to ${href}`, async ({ page }) => {
      const link = page.locator(scope).getByRole("link", { name });
      await expect(link).toHaveAttribute("href", href);
      await link.click();
      await expect(page).toHaveURL((url) => url.pathname.replace(/\/$/, "") === href);
    });
  }

  test("a country card goes to that country's page, with its aggregate count", async ({ page }) => {
    const cards = page.locator("#countries a[href*='/tech-jobs/']");
    expect(await cards.count()).toBeGreaterThan(0);
    await expect(cards.first()).toContainText(/\d jobs →/);
    await cards.first().click();
    await expect(page).toHaveURL(/\/en\/tech-jobs\/[a-z-]+\/?$/);
  });
});

test("every link and summary below the hero is a 44 px target", async ({ page }) => {
  await expectTouchTargets(
    page,
    [
      '[aria-label="Where jobs come from"] a',
      "#how a",
      "#ai a",
      '[aria-label="Why techlatam"] a',
      "#countries a",
      "#faq summary",
      "section:last-of-type a",
    ].join(", "),
  );
});

// WCAG 2.2 AA (1.4.3) measured on the rendered colours in both themes (the site follows the system theme),
// on the elements the maintainer named plus every other text on a band whose colours differ from the page's.
function contrastOf(locator: Locator): Promise<number> {
  return locator.evaluate((el) => {
    const parse = (value: string): [number, number, number, number] => {
      const m = /rgba?\(([^)]+)\)/.exec(value);
      const [r = 0, g = 0, b = 0, a = 1] = (m?.[1] ?? "0,0,0,0")
        .split(/[ ,/]+/)
        .filter(Boolean)
        .map(Number);
      return [r, g, b, a];
    };
    const lum = ([r, g, b]: number[]): number => {
      const [lr = 0, lg = 0, lb = 0] = [r, g, b].map((c) => {
        const s = (c ?? 0) / 255;
        return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * lr + 0.7152 * lg + 0.0722 * lb;
    };
    let node: Element | null = el;
    let bg = parse("rgba(0,0,0,0)");
    while (node !== null) {
      bg = parse(getComputedStyle(node).backgroundColor);
      if (bg[3] > 0) {
        break;
      }
      node = node.parentElement;
    }
    const fg = parse(getComputedStyle(el).color);
    const [hi, lo] = [lum(fg), lum(bg)].sort((x, y) => y - x);
    return ((hi ?? 0) + 0.05) / ((lo ?? 0) + 0.05);
  });
}

for (const scheme of ["light", "dark"] as const) {
  test(`text contrast is at least 4.5:1 in the ${scheme} theme`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: scheme });
    const targets: Record<string, Locator> = {
      "final CTA sign-in link": page.locator("section:last-of-type").getByRole("link", { name: "Get started free" }),
      "final CTA heading": page.locator("section:last-of-type h2"),
      "Connect your AI button": page.locator("#ai").getByRole("link", { name: "Connect your AI" }),
      "Connect your AI heading": page.locator("#ai h2"),
      "Connect your AI eyebrow": page.locator("#ai span").first(),
      "chat command": page.locator("#ai .font-mono").last(),
      "How we credit them": page.getByRole("link", { name: "How we credit them" }),
      "How it works eyebrow": page.locator("#how span").first(),
      "All countries": page.locator("#countries").getByRole("link", { name: "All countries" }),
      "country card count": page.locator("#countries a span").nth(1),
      "FAQ question": page.locator("#faq summary").first(),
      "View posting": page.getByRole("link", { name: "View posting" }),
    };
    for (const [name, locator] of Object.entries(targets)) {
      const ratio = await contrastOf(locator);
      expect(ratio, `${name} in ${scheme}`).toBeGreaterThanOrEqual(4.5);
    }
  });
}

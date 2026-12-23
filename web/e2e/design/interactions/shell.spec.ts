import { join } from "node:path";

import { expect, type Locator, type Page, test } from "@playwright/test";

import { expectNoHorizontalPageScroll, expectTouchTargets } from "../../helpers";
import { lowContrast } from "../lib/contrast";
import { OUT_DIR } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// Interactions of the shell every page shares (docs/design/checklists/Shell.md):
// NotFound.dc.html (public header, drawer, language list, footer), Main.dc.html
// (the landing's own header and menu) and Today.dc.html (app header, account
// menu, drawer, bottom tab bar), on the built pages at 390 and 1440 px.
const PUBLIC = "/en/sources";
const APP = "/en/today";
const DARK_PAGE_BACKGROUND = "rgb(14, 17, 22)";

function phone(page: Page): boolean {
  return (page.viewportSize()?.width ?? 0) <= 640;
}

async function theme(page: Page): Promise<string> {
  return page.evaluate(() => {
    const root = document.documentElement.classList;
    if (root.contains("dark")) return "dark";
    return root.contains("light") ? "light" : "system";
  });
}

async function bodyBackground(page: Page): Promise<string> {
  return page.evaluate(() => getComputedStyle(document.body).backgroundColor);
}

async function box(locator: Locator): Promise<{ x: number; y: number; width: number; height: number }> {
  const found = await locator.boundingBox();
  expect(found).not.toBeNull();
  return found as { x: number; y: number; width: number; height: number };
}

// A click on the scrim, left of the 340 px drawer. Radix arms its outside-click
// listener on the next tick after the drawer mounts, so retry until it closes.
// The rectangle of a link's text itself, not of its box: a footer link's box is
// 20 px wider than its text so that it keeps a 44 px target.
async function textBox(locator: Locator): Promise<{ x: number; y: number; width: number; height: number }> {
  return locator.evaluate((el) => {
    const range = document.createRange();
    range.selectNodeContents(el);
    const { x, y, width, height } = range.getBoundingClientRect();
    return { x, y, width, height };
  });
}

// The language select keeps its own width (about 125 px) and the theme button
// (where the panel has one) follows it, as in the design: the span around the select is a flex item that
// does not grow (`flex: 0 1 auto`, no `flex` in the source).
async function expectSelectKeepsItsWidth(select: Locator, toggle?: Locator): Promise<void> {
  const field = await box(select);
  expect(field.width).toBeGreaterThan(90);
  expect(field.width).toBeLessThan(170);
  if (toggle === undefined) return;
  const button = await box(toggle);
  expect(button.x).toBeGreaterThanOrEqual(field.x + field.width);
  expect(Math.abs(button.y + button.height / 2 - (field.y + field.height / 2))).toBeLessThan(2);
}

async function clickScrim(page: Page): Promise<void> {
  await expect(async () => {
    await page.mouse.click(20, 400);
    await expect(page.getByRole("dialog")).toHaveCount(0, { timeout: 500 });
  }).toPass();
}

// ---- theme toggle (both widths) ---------------------------------------------

test.describe("theme toggle", () => {
  for (const scheme of ["light", "dark"] as const) {
    test(`starts from a ${scheme} system and flips on every click`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(PUBLIC);
      const toggle = page.getByRole("button", { name: "Switch light or dark theme" }).first();
      const first = scheme === "light" ? "dark" : "light";
      await toggle.click();
      expect(await theme(page)).toBe(first);
      expect(await bodyBackground(page)).toBe(first === "dark" ? DARK_PAGE_BACKGROUND : "rgb(251, 250, 247)");
      await toggle.click();
      expect(await theme(page)).toBe(scheme);
      expect(await page.evaluate(() => window.localStorage.getItem("tl.theme"))).toBe(scheme);
    });
  }

  test("is one button, not a menu: no popup, a 44 px square with one visible icon (sun in light, moon in dark)", async ({
    page,
  }) => {
    await page.goto(PUBLIC);
    const toggle = page.getByRole("button", { name: "Switch light or dark theme" }).first();
    expect(await toggle.getAttribute("aria-haspopup")).toBeNull();
    const size = await box(toggle);
    expect(size.width).toBe(44);
    expect(size.height).toBe(44);
    await expect(toggle.locator("svg")).toHaveCount(2);
    await expect(toggle.locator("svg:visible")).toHaveCount(1);
    await expect(toggle).toHaveText("");
  });

  test("the choice survives a reload", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await page.goto(PUBLIC);
    await page.getByRole("button", { name: "Switch light or dark theme" }).first().click();
    await page.reload();
    expect(await theme(page)).toBe("dark");
  });
});

// ---- language switch keeps the stored theme (the bug v0-10 found) -----------

async function switchToSpanish(page: Page): Promise<void> {
  if (phone(page)) {
    await page.getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("combobox", { name: "Language" }).selectOption("es");
  } else {
    await page.getByRole("button", { name: "Language" }).click();
    await page.getByRole("option", { name: "Español" }).click();
  }
  await expect(page).toHaveURL(/\/es\/sources/);
}

test.describe("language switch with the dark theme stored", () => {
  // The signed-in pages are not tried here: for a signed-in user the account's
  // theme wins over the stored one (ARCHITECTURE §12), and the stand-in
  // account's theme is "system".
  test("the page is still dark after switching language", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await page.addInitScript(() => {
      window.localStorage.setItem("tl.theme", "dark");
    });
    await page.goto(PUBLIC);
    expect(await theme(page)).toBe("dark");
    await switchToSpanish(page);
    await expect.poll(() => theme(page)).toBe("dark");
    expect(await bodyBackground(page)).toBe(DARK_PAGE_BACKGROUND);
  });
});

// ---- the language list (desktop) --------------------------------------------

test.describe("language button and list (desktop)", () => {
  test.beforeEach(async ({ page }) => {
    skipWhen(phone(page), "on a phone the language control is the drawer's select");
    await page.goto(PUBLIC);
  });

  test("a 44 px bordered button with a chevron opens a 200 px listbox with a check on the selected language", async ({
    page,
  }) => {
    const button = page.getByRole("button", { name: "Language" });
    expect(await button.getAttribute("aria-haspopup")).toBe("listbox");
    expect(await button.getAttribute("aria-expanded")).toBe("false");
    expect((await box(button)).height).toBe(44);
    await expect(button).toContainText("English");
    await expect(button.locator("svg")).toHaveCount(1);
    await button.click();
    expect(await button.getAttribute("aria-expanded")).toBe("true");
    const list = page.getByRole("listbox", { name: "Language" });
    expect((await box(list)).width).toBe(200);
    const options = list.getByRole("option");
    await expect(options).toHaveText(["English", "Español", "Português"]);
    await expect(list.getByRole("option", { selected: true })).toHaveText("English");
    await expect(list.getByRole("option", { selected: true }).locator("svg")).toHaveCount(1);
    await expect(list.locator("svg")).toHaveCount(1);
    for (const option of await options.all()) {
      expect((await box(option)).height).toBeGreaterThanOrEqual(44);
    }
  });

  test("Escape closes it and focus goes back to the button", async ({ page }) => {
    const button = page.getByRole("button", { name: "Language" });
    await button.click();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("listbox")).toHaveCount(0);
    await expect(button).toBeFocused();
  });

  test("a click elsewhere closes it", async ({ page }) => {
    await page.getByRole("button", { name: "Language" }).click();
    await page.getByRole("heading", { level: 1 }).click();
    await expect(page.getByRole("listbox")).toHaveCount(0);
  });

  test("the arrow keys move between languages and Enter picks one", async ({ page }) => {
    await page.getByRole("button", { name: "Language" }).focus();
    await page.keyboard.press("ArrowDown");
    await expect(page.getByRole("option", { name: "English" })).toBeFocused();
    await page.keyboard.press("ArrowDown");
    await expect(page.getByRole("option", { name: "Español" })).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/es\/sources/);
    await expect(page.locator("html")).toHaveAttribute("lang", "es");
  });

  test("choosing a language goes to the same page in that language", async ({ page }) => {
    await page.getByRole("button", { name: "Language" }).click();
    await page.getByRole("option", { name: "Português" }).click();
    await expect(page).toHaveURL(/\/pt\/sources/);
    await expect(page.getByRole("button", { name: "Idioma" })).toContainText("Português");
  });
});

// ---- the public drawer (phone) ----------------------------------------------

test.describe("public drawer (phone)", () => {
  test.beforeEach(async ({ page }) => {
    skipWhen(!phone(page), "the drawer is phone only");
    await page.goto(PUBLIC);
  });

  test("the menu button announces a dialog; it opens a 340 px drawer with every item", async ({ page }) => {
    const button = page.getByRole("button", { name: "Open menu" });
    expect(await button.getAttribute("aria-haspopup")).toBe("dialog");
    expect((await box(button)).width).toBe(44);
    await button.click();
    // Radix hides everything behind a modal from the accessibility tree, so
    // the opener is found by its attribute, not by role; v1-27: in the public header, as the signed-in one (hidden)
    // carries a menu button too.
    await expect(page.locator('header.tl-when-out button[aria-haspopup="dialog"]')).toHaveAttribute(
      "aria-expanded",
      "true",
    );
    const dialog = page.getByRole("dialog", { name: "Menu" });
    await expect(dialog).toBeVisible();
    const size = await box(dialog);
    expect(size.width).toBeLessThanOrEqual(340);
    expect(size.width).toBeGreaterThan(330);
    expect(Math.round(size.x + size.width)).toBe(390);
    await expect(dialog.getByRole("navigation", { name: "Menu" }).getByRole("link")).toHaveText([
      "How it works",
      "Countries",
      "Connect your AI",
      "FAQ",
      "Sources",
    ]);
    await expect(dialog.getByRole("combobox", { name: "Language" })).toBeVisible();
    await expect(dialog.getByRole("button", { name: "Switch light or dark theme" })).toBeVisible();
    await expect(dialog.getByRole("link", { name: "Sign in" })).toBeVisible();
    await expect(dialog.getByRole("link", { name: "techlatam home" })).toBeVisible();
    // A scrim covers the page to the left of the drawer (the design's `scrim`).
    const scrim = await page.evaluate(
      () => getComputedStyle(document.elementFromPoint(20, 400) ?? document.body).backgroundColor,
    );
    expect(scrim).not.toBe("rgba(0, 0, 0, 0)");
  });

  for (const how of ["the close button", "Escape", "a click on the scrim"] as const) {
    test(`${how} closes it and focus goes back to the menu button`, async ({ page }) => {
      const button = page.getByRole("button", { name: "Open menu" });
      await button.click();
      await expect(page.getByRole("dialog")).toBeVisible();
      if (how === "the close button") {
        await page.getByRole("button", { name: "Close menu" }).click();
      } else if (how === "Escape") {
        await page.keyboard.press("Escape");
      } else {
        await clickScrim(page);
      }
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(button).toBeFocused();
      await expect(button).toHaveAttribute("aria-expanded", "false");
    });
  }

  test("the page behind it does not scroll and Tab stays inside it", async ({ page }) => {
    await page.getByRole("button", { name: "Open menu" }).click();
    const dialog = page.getByRole("dialog", { name: "Menu" });
    for (let press = 0; press < 14; press += 1) {
      await page.keyboard.press("Tab");
      expect(await dialog.evaluate((node) => node.contains(document.activeElement))).toBe(true);
    }
    await page.keyboard.press("Shift+Tab");
    expect(await dialog.evaluate((node) => node.contains(document.activeElement))).toBe(true);
  });

  test("a link in the drawer navigates", async ({ page }) => {
    await page.getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("dialog").getByRole("link", { name: "Countries" }).click();
    await expect(page).toHaveURL(/\/en\/countries/);
  });

  test("Sign in goes to the sign-in page", async ({ page }) => {
    await page.getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("dialog").getByRole("link", { name: "Sign in" }).click();
    await expect(page).toHaveURL(/\/en\/sign-in/);
  });

  test("the language select there goes to the same page in that language", async ({ page }) => {
    await page.getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("combobox", { name: "Language" }).selectOption("pt");
    await expect(page).toHaveURL(/\/pt\/sources/);
  });

  test("the theme toggle there flips the page and the drawer stays open", async ({ page }) => {
    await page.emulateMedia({ colorScheme: "light" });
    await page.getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Switch light or dark theme" }).click();
    expect(await theme(page)).toBe("dark");
    await expect(page.getByRole("dialog")).toBeVisible();
  });

  test("the language select keeps its own width and the theme button follows it", async ({ page }) => {
    await page.getByRole("button", { name: "Open menu" }).click();
    const dialog = page.getByRole("dialog");
    await expectSelectKeepsItsWidth(
      dialog.getByRole("combobox", { name: "Language" }),
      dialog.getByRole("button", { name: "Switch light or dark theme" }),
    );
  });

  test("every control in it is at least 44 px", async ({ page }) => {
    await page.getByRole("button", { name: "Open menu" }).click();
    await expectTouchTargets(page, '[role="dialog"] a, [role="dialog"] button, [role="dialog"] select');
  });
});

// ---- nav links and footer (public) ------------------------------------------

test.describe("public nav and footer", () => {
  test("the nav marks Countries current on the countries page and on a country page, and nothing on Sources", async ({
    page,
  }) => {
    skipWhen(phone(page), "the nav is in the bar on desktop; the drawer has no current item");
    await page.goto(PUBLIC);
    const nav = page.getByRole("navigation", { name: "Main" });
    await expect(nav.locator("[aria-current]")).toHaveCount(0);
    await page.goto("/en/countries");
    await expect(nav.getByRole("link", { name: "Countries" })).toHaveAttribute("aria-current", "page");
    await expect(nav.locator("[aria-current]")).toHaveCount(1);
    expect(await nav.getByRole("link", { name: "Countries" }).evaluate((a) => getComputedStyle(a).fontWeight)).toBe(
      "600",
    );
    expect(await nav.getByRole("link", { name: "FAQ" }).evaluate((a) => getComputedStyle(a).fontWeight)).toBe("500");
    await page.goto("/en/tech-jobs/chile");
    await expect(nav.getByRole("link", { name: "Countries" })).toHaveAttribute("aria-current", "page");
  });

  test("a nav link navigates", async ({ page }) => {
    skipWhen(phone(page), "the nav is in the bar on desktop");
    await page.goto(PUBLIC);
    await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Countries" }).click();
    await expect(page).toHaveURL(/\/en\/countries/);
  });

  test("Sign in goes to the sign-in page", async ({ page }) => {
    await page.goto(PUBLIC);
    await page.getByRole("banner").getByRole("link", { name: "Sign in" }).click();
    await expect(page).toHaveURL(/\/en\/sign-in/);
  });

  test("the footer reads as in the design and its links navigate", async ({ page }) => {
    await page.goto("/en/countries");
    const footer = page.getByRole("contentinfo");
    await expect(footer).toContainText("techlatam · Free · No trackers");
    await expect(footer.getByRole("link")).toHaveText([
      "Sources",
      "Coverage",
      "Privacy",
      "Terms",
      "Remove my company",
      "Support",
      "", // the GitHub mark: a link with no text, named "techlatam on GitHub" by its aria-label
    ]);
    await expect(footer.getByRole("link", { name: "techlatam on GitHub" })).toHaveAttribute(
      "href",
      "https://github.com/JorgeBoscan/techlatam",
    );
    await footer.getByRole("link", { name: "Sources" }).click();
    await expect(page).toHaveURL(/\/en\/sources/);
    await page.getByRole("contentinfo").getByRole("link", { name: "Terms" }).click();
    await expect(page).toHaveURL(/\/en\/terms/);
  });
});

// ---- the landing's own header (Main.dc.html) --------------------------------

test.describe("landing header", () => {
  test("at 820 px and below the nav becomes a menu button with an inline panel; above it the nav shows", async ({
    page,
  }) => {
    await page.goto("/en");
    const width = page.viewportSize()?.width ?? 0;
    const button = page.getByRole("button", { name: "Open menu" });
    if (width <= 820) {
      await expect(page.getByRole("navigation", { name: "Main" })).toBeHidden();
      await expect(page.getByRole("button", { name: "Language" })).toBeHidden();
      await button.click();
      expect(await button.getAttribute("aria-expanded")).toBe("true");
      const panel = page.getByRole("navigation", { name: "Menu" });
      await expect(panel.getByRole("link")).toHaveText(["How it works", "Countries", "Connect your AI", "FAQ"]);
      await expect(panel.getByRole("combobox", { name: "Language" })).toBeVisible();
      // The landing's panel has the label and the select only (no theme button).
      await expectSelectKeepsItsWidth(panel.getByRole("combobox", { name: "Language" }));
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await panel.getByRole("link", { name: "FAQ" }).click();
      await expect(page.getByRole("navigation", { name: "Menu" })).toHaveCount(0);
    } else {
      await expect(button).toBeHidden();
      const nav = page.getByRole("navigation", { name: "Main" });
      await expect(nav.getByRole("link")).toHaveText(["How it works", "Countries", "Connect your AI", "FAQ"]);
      expect(await nav.getByRole("link", { name: "Countries" }).getAttribute("href")).toBe("/en#countries");
    }
  });

  test("at 700 px the landing already shows its menu button while a page shows its full bar", async ({ page }) => {
    await page.setViewportSize({ width: 700, height: 900 });
    await page.goto("/en");
    await expect(page.getByRole("button", { name: "Open menu" })).toBeVisible();
    await page.goto(PUBLIC);
    await expect(page.getByRole("button", { name: "Open menu" })).toBeHidden();
    await expect(page.getByRole("navigation", { name: "Main" })).toBeVisible();
  });
});

// ---- the app shell (Today.dc.html) ------------------------------------------

test.describe("app header and account menu (desktop)", () => {
  test.beforeEach(async ({ page }) => {
    skipWhen(phone(page), "on a phone these are the drawer and the tab bar");
    await page.goto(APP);
  });

  test("the nav marks the current route 600 ink with an accent underline and follows navigation", async ({ page }) => {
    const nav = page.getByRole("navigation", { name: "Main" });
    await expect(nav.getByRole("link")).toHaveText(["Today", "My applications", "Profile", "Connect your AI"]);
    await expect(nav.getByRole("link", { name: "Today" })).toHaveAttribute("aria-current", "page");
    const underline = await nav.getByRole("link", { name: "Today" }).evaluate((a) => {
      const inner = a.firstElementChild as HTMLElement;
      return { weight: getComputedStyle(inner).fontWeight, border: getComputedStyle(inner).borderBottomWidth };
    });
    expect(underline).toEqual({ weight: "600", border: "2px" });
    await nav.getByRole("link", { name: "My applications" }).click();
    await expect(page).toHaveURL(/\/en\/applications/);
    await expect(nav.getByRole("link", { name: "My applications" })).toHaveAttribute("aria-current", "page");
    await expect(nav.locator("[aria-current]")).toHaveCount(1);
  });

  test("the logo links to the landing page, not to Today", async ({ page }) => {
    expect(await page.getByRole("banner").getByRole("link", { name: "techlatam home" }).getAttribute("href")).toBe(
      "/en",
    );
  });

  test("the avatar is a 44 px round button that opens a 260 px menu with Settings, Privacy center, FAQ and Sign out", async ({
    page,
  }) => {
    const avatar = page.getByRole("button", { name: "Account menu" });
    expect(await avatar.getAttribute("aria-haspopup")).toBe("menu");
    const size = await box(avatar);
    expect([size.width, size.height]).toEqual([44, 44]);
    expect(await avatar.evaluate((el) => getComputedStyle(el).borderRadius)).not.toBe("0px");
    await avatar.click();
    expect(await avatar.getAttribute("aria-expanded")).toBe("true");
    const menu = page.getByRole("menu", { name: "Account" });
    expect((await box(menu)).width).toBe(260);
    await expect(menu.getByRole("menuitem")).toHaveText(["Settings", "Privacy center", "FAQ", "Sign out"]);
    await expect(menu.getByRole("menuitem", { name: "Sign out" })).toHaveCSS("color", "rgb(180, 35, 24)");
    await expect(menu.getByRole("separator")).toHaveCount(2);
    for (const item of await menu.getByRole("menuitem").all()) {
      expect((await box(item)).height).toBeGreaterThanOrEqual(44);
    }
  });

  test("Escape closes the account menu and focus goes back to the avatar", async ({ page }) => {
    const avatar = page.getByRole("button", { name: "Account menu" });
    await avatar.click();
    await page.keyboard.press("Escape");
    await expect(page.getByRole("menu")).toHaveCount(0);
    await expect(avatar).toBeFocused();
  });

  test("a click elsewhere closes it; arrow keys move between items", async ({ page }) => {
    await page.getByRole("button", { name: "Account menu" }).click();
    await expect(page.getByRole("menuitem", { name: "Settings" })).toBeFocused();
    await page.keyboard.press("ArrowDown");
    await expect(page.getByRole("menuitem", { name: "Privacy center" })).toBeFocused();
    await page.getByRole("heading", { name: "Today", level: 1 }).click();
    await expect(page.getByRole("menu")).toHaveCount(0);
  });

  test("a menu link navigates and Sign out leaves for the landing", async ({ page }) => {
    await page.getByRole("button", { name: "Account menu" }).click();
    await page.getByRole("menuitem", { name: "Settings" }).click();
    await expect(page).toHaveURL(/\/en\/settings/);
    await page.getByRole("button", { name: "Account menu" }).click();
    await page.getByRole("menuitem", { name: "Sign out" }).click();
    await expect(page).toHaveURL(/\/en\/?$/);
  });

  test("the language list there works too, and the footer shows under the page", async ({ page }) => {
    await page.getByRole("button", { name: "Language" }).click();
    await expect(page.getByRole("listbox", { name: "Language" }).getByRole("option")).toHaveCount(3);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("contentinfo")).toContainText("techlatam · Free · No trackers");
  });
});

test.describe("app bar, drawer and tab bar (phone)", () => {
  test.beforeEach(async ({ page }) => {
    skipWhen(!phone(page), "phone only");
    await page.goto(APP);
  });

  test("the bar is the logo, the theme toggle and a menu button in one row; the desktop nav is gone", async ({
    page,
  }) => {
    const header = page.getByRole("banner");
    await expect(header.getByRole("navigation")).toBeHidden();
    await expect(header.getByRole("button", { name: "Language" })).toBeHidden();
    await expect(header.getByRole("button", { name: "Account menu" })).toBeHidden();
    const logo = await box(header.getByRole("link", { name: "techlatam home" }));
    const toggle = await box(header.getByRole("button", { name: "Switch light or dark theme" }));
    const menu = await box(header.getByRole("button", { name: "Open menu" }));
    expect(Math.abs(logo.y + logo.height / 2 - (toggle.y + toggle.height / 2))).toBeLessThan(2);
    expect(Math.abs(toggle.y - menu.y)).toBeLessThan(2);
    expect(menu.x + menu.width).toBe(390 - 16);
  });

  // Maintainer design decision 2026-12-10 (DECISIONS.md): four tabs. Today.dc.html draws a fifth, Menu; the header's
  // Menu button opens the same drawer.
  test("the tab bar has four tabs, sticks to the bottom and marks the current route", async ({ page }) => {
    const tabs = page.getByRole("navigation", { name: "Primary" });
    await expect(tabs.getByRole("link")).toHaveText(["Today", "Applications", "Profile", "Connect AI"]);
    await expect(tabs.getByRole("button")).toHaveCount(0);
    for (const tab of await Promise.all((await tabs.getByRole("link").all()).map((link) => box(link)))) {
      expect(tab.height).toBeGreaterThanOrEqual(44);
      expect(Math.abs(tab.width - 390 / 4)).toBeLessThan(2);
    }
    await expect(tabs.getByRole("link", { name: "Today" })).toHaveAttribute("aria-current", "page");
    const bar = await box(tabs);
    expect(Math.round(bar.y + bar.height)).toBe(844);
    expect(bar.height).toBeGreaterThanOrEqual(56);
    await tabs.getByRole("link", { name: "Applications" }).click();
    await expect(page).toHaveURL(/\/en\/applications/);
    const after = page.getByRole("navigation", { name: "Primary" });
    await expect(after.getByRole("link", { name: "Applications" })).toHaveAttribute("aria-current", "page");
    await expect(after.locator("[aria-current]")).toHaveCount(1);
    expect(
      await after.getByRole("link", { name: "Applications" }).evaluate((a) => getComputedStyle(a).fontWeight),
    ).toBe("700");
    expect(await after.getByRole("link", { name: "Profile" }).evaluate((a) => getComputedStyle(a).fontWeight)).toBe(
      "500",
    );
  });

  test("each tab navigates", async ({ page }) => {
    for (const [name, url] of [
      ["Profile", /\/en\/profile/],
      ["Connect AI", /\/en\/connect/],
    ] as const) {
      await page.getByRole("navigation", { name: "Primary" }).getByRole("link", { name }).click();
      await expect(page).toHaveURL(url);
    }
  });

  test("the bar's menu button opens the drawer; Escape closes it and focus goes back", async ({ page }) => {
    const button = page.getByRole("banner").getByRole("button", { name: "Open menu" });
    await button.click();
    const dialog = page.getByRole("dialog", { name: "Menu" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("navigation", { name: "Menu" }).getByRole("link")).toHaveText([
      "Settings",
      "Privacy center",
      "Add a job", // Today.dc.html's drawer draws it after Privacy center (v0-24)
      "FAQ",
    ]);
    await expect(dialog.getByRole("button", { name: "Sign out" })).toBeVisible();
    await expect(dialog.getByRole("combobox", { name: "Language" })).toBeVisible();
    await expect(dialog.getByText("ana.sample@example.test")).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(button).toBeFocused();
  });

  test("the logo links to the landing page in the bar and in the drawer", async ({ page }) => {
    const bar = page.getByRole("banner").getByRole("link", { name: "techlatam home" });
    expect(await bar.getAttribute("href")).toBe("/en");
    await page.getByRole("banner").getByRole("button", { name: "Open menu" }).click();
    const inDrawer = page.getByRole("dialog").getByRole("link", { name: "techlatam home" });
    expect(await inDrawer.getAttribute("href")).toBe("/en");
  });

  test("the drawer's language select keeps its own width and the theme button follows it", async ({ page }) => {
    await page.getByRole("banner").getByRole("button", { name: "Open menu" }).click();
    const dialog = page.getByRole("dialog");
    await expectSelectKeepsItsWidth(
      dialog.getByRole("combobox", { name: "Language" }),
      dialog.getByRole("button", { name: "Switch light or dark theme" }),
    );
  });

  test("the close button and the scrim close the drawer", async ({ page }) => {
    await page.getByRole("banner").getByRole("button", { name: "Open menu" }).click();
    await page.getByRole("button", { name: "Close menu" }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page.getByRole("banner").getByRole("button", { name: "Open menu" }).click();
    await clickScrim(page);
    await expect(page.getByRole("dialog")).toHaveCount(0);
  });

  test("the footer shows on Applications but not on Today, as the design has it", async ({ page }) => {
    await expect(page.getByRole("contentinfo")).toBeHidden();
    await page.goto("/en/applications");
    await expect(page.getByRole("contentinfo")).toBeVisible();
  });
});

// ---- sizes, focus, contrast, scroll -----------------------------------------

test.describe("geometry (1440 px)", () => {
  test.beforeEach(({ page }) => {
    skipWhen(phone(page), "desktop geometry");
  });

  test("the logo and the footer text start at x=120, as the design's content-box inner boxes do", async ({ page }) => {
    await page.goto(PUBLIC);
    expect((await box(page.getByRole("banner").getByRole("link", { name: "techlatam home" }))).x).toBe(120);
    const footerText = page.getByRole("contentinfo").getByText("techlatam · Free · No trackers");
    expect((await box(footerText)).x).toBe(120);
    // The last item is the GitHub mark (v0-40), which ends where the text links ended.
    const last = await textBox(page.getByRole("contentinfo").getByRole("link", { name: "techlatam on GitHub" }));
    expect(Math.round(last.x + last.width)).toBe(1320);
  });

  test("the wordmark letter-spacing is -0.01em and the controls are the design's sizes", async ({ page }) => {
    await page.goto(PUBLIC);
    const logo = page.getByRole("banner").getByRole("link", { name: "techlatam home" });
    expect(await logo.evaluate((a) => getComputedStyle(a).letterSpacing)).toBe("-0.22px");
    expect(await logo.evaluate((a) => getComputedStyle(a).fontSize)).toBe("22px");
    const signIn = await box(page.getByRole("banner").getByRole("link", { name: "Sign in" }));
    expect(signIn.height).toBeGreaterThanOrEqual(44);
    expect(
      await page
        .getByRole("banner")
        .getByRole("link", { name: "Sign in" })
        .evaluate((a) => getComputedStyle(a).paddingLeft),
    ).toBe("14px");
  });

  test("the footer is as tall as the design's (about 74 px) on one row", async ({ page }) => {
    await page.goto(PUBLIC);
    const footer = await box(page.getByRole("contentinfo"));
    expect(footer.height).toBeGreaterThanOrEqual(72);
    expect(footer.height).toBeLessThanOrEqual(80);
  });
});

test.describe("every width", () => {
  // The design's footer links sit 20 px apart in a row and 33 px apart (17 px
  // line plus a 16 px gap) when they wrap; each keeps an invisible 44 x 44 tap
  // area that adds nothing to the layout.
  test("the footer links keep the design's gaps while each is a 44 px target", async ({ page }) => {
    await page.goto(PUBLIC);
    const links = await page.getByRole("contentinfo").getByRole("link").all();
    expect(links).toHaveLength(7);
    const rects: Awaited<ReturnType<typeof textBox>>[] = [];
    for (const link of links) {
      const target = await box(link);
      expect(target.width).toBeGreaterThanOrEqual(44);
      expect(target.height).toBeGreaterThanOrEqual(44);
      rects.push(await textBox(link));
    }
    rects.slice(1).forEach((after, index) => {
      const before = rects.slice(0, -1).at(index);
      if (before === undefined) throw new Error("missing rect");
      if (Math.abs(after.y - before.y) < 4) {
        expect(Math.round(after.x - (before.x + before.width))).toBe(20);
      } else {
        expect(Math.round(after.y - before.y - before.height)).toBe(16);
      }
    });
  });

  test("no horizontal page scroll with every menu open", async ({ page }) => {
    await page.goto(PUBLIC);
    await expectNoHorizontalPageScroll(page);
    await page.goto("/en");
    await expectNoHorizontalPageScroll(page);
    await page.goto(APP);
    await expectNoHorizontalPageScroll(page);
  });

  test("every shell control is at least 44 px (header and footer)", async ({ page }) => {
    await page.goto(PUBLIC);
    await expectTouchTargets(page, "header a, header button, header select, footer a");
    await page.goto(APP);
    await expectTouchTargets(page, "header a, header button, header select, nav a, nav button, footer a");
  });

  test("keyboard focus is visible on the shell's controls", async ({ page }) => {
    await page.goto(PUBLIC);
    const toggle = page.getByRole("button", { name: "Switch light or dark theme" }).first();
    await toggle.focus();
    await page.keyboard.press("Shift+Tab");
    await page.keyboard.press("Tab");
    await expect(toggle).toBeFocused();
    const outline = await toggle.evaluate((el) => {
      const style = getComputedStyle(el);
      return { style: style.outlineStyle, width: parseFloat(style.outlineWidth) };
    });
    expect(outline.style).not.toBe("none");
    expect(outline.width).toBeGreaterThan(0);
  });

  test("Tab reaches the skip link first, then the logo", async ({ page }) => {
    await page.goto(PUBLIC);
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "Skip to content" })).toBeFocused();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: "techlatam home" }).first()).toBeFocused();
  });
});

// WCAG AA text contrast (4.5:1) of the shell's text on what it sits on, light and dark.
async function contrastOf(locator: Locator): Promise<number> {
  return locator.evaluate((el) => {
    const parse = (value: string): [number, number, number, number] => {
      const match = /rgba?\(([^)]+)\)/.exec(value);
      const parts = (match?.[1] ?? "0,0,0,0")
        .split(/[ ,/]+/)
        .filter(Boolean)
        .map(Number);
      return [parts[0] ?? 0, parts[1] ?? 0, parts[2] ?? 0, parts[3] ?? 1];
    };
    const luminance = ([r, g, b]: number[]): number => {
      const lin = (c: number): number => {
        const s = c / 255;
        return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
      };
      return 0.2126 * lin(r ?? 0) + 0.7152 * lin(g ?? 0) + 0.0722 * lin(b ?? 0);
    };
    let node: Element | null = el;
    let background: [number, number, number, number] = [0, 0, 0, 0];
    while (node !== null) {
      background = parse(getComputedStyle(node).backgroundColor);
      if (background[3] > 0) break;
      node = node.parentElement;
    }
    const foreground = parse(getComputedStyle(el).color);
    const [light, dark] = [luminance(foreground), luminance(background)].sort((a, b) => b - a);
    return ((light ?? 0) + 0.05) / ((dark ?? 0) + 0.05);
  });
}

test.describe("text contrast", () => {
  for (const scheme of ["light", "dark"] as const) {
    test(`public shell, ${scheme}`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(PUBLIC);
      const header = page.getByRole("banner");
      const targets = [
        header.getByRole("link", { name: "techlatam home" }).locator("span").first(),
        header.getByRole("link", { name: "Sign in" }),
        page.getByRole("contentinfo").getByRole("link", { name: "Sources" }),
        page.getByRole("contentinfo").getByText("techlatam · Free · No trackers"),
      ];
      if (!phone(page)) {
        targets.push(
          header.getByRole("navigation", { name: "Main" }).getByRole("link", { name: "Countries" }),
          header.getByRole("button", { name: "Language" }),
        );
      }
      // Measured before the drawer opens: a modal hides the page behind it.
      for (const target of targets) {
        expect(await contrastOf(target)).toBeGreaterThanOrEqual(4.5);
      }
      if (phone(page)) {
        await header.getByRole("button", { name: "Open menu" }).click();
        for (const target of [
          page.getByRole("dialog").getByRole("link", { name: "Countries" }),
          page.getByRole("dialog").getByRole("combobox", { name: "Language" }),
        ]) {
          expect(await contrastOf(target)).toBeGreaterThanOrEqual(4.5);
        }
      }
    });

    test(`app shell, ${scheme}`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(APP);
      if (phone(page)) {
        const tabs = page.getByRole("navigation", { name: "Primary" });
        expect(await contrastOf(tabs.getByRole("link", { name: "Today" }))).toBeGreaterThanOrEqual(4.5);
        expect(await contrastOf(tabs.getByRole("link", { name: "Profile" }))).toBeGreaterThanOrEqual(4.5);
        await page.getByRole("banner").getByRole("button", { name: "Open menu" }).click();
        expect(await contrastOf(page.getByRole("button", { name: "Sign out" }))).toBeGreaterThanOrEqual(4.5);
      } else {
        const nav = page.getByRole("navigation", { name: "Main" });
        expect(await contrastOf(nav.getByRole("link", { name: "Today" }).locator("span"))).toBeGreaterThanOrEqual(4.5);
        expect(await contrastOf(nav.getByRole("link", { name: "Profile" }).locator("span"))).toBeGreaterThanOrEqual(
          4.5,
        );
        const avatar = page.getByRole("button", { name: "Account menu" });
        expect(await contrastOf(avatar)).toBeGreaterThanOrEqual(4.5);
        await avatar.click();
        expect(await contrastOf(page.getByRole("menuitem", { name: "Sign out" }))).toBeGreaterThanOrEqual(4.5);
        expect(await contrastOf(page.getByRole("menuitem", { name: "Settings" }))).toBeGreaterThanOrEqual(4.5);
      }
    });
  }
});

// FR-008, NFR-010: with JavaScript off the menu button does nothing, so a phone
// gets the language links in the header itself.
test(
  "with JavaScript off a phone still has the language links",
  { tag: "@js-off-phone" },
  async ({ browser, page }) => {
    skipWhen(!phone(page), "one run is enough");
    const context = await browser.newContext({ javaScriptEnabled: false, viewport: { width: 390, height: 844 } });
    const bare = await context.newPage();
    for (const route of ["/en", PUBLIC]) {
      await bare.goto(route);
      const nav = bare.getByRole("navigation", { name: "Language" });
      await expect(nav).toBeVisible();
      await expect(nav.getByRole("link", { name: "Español" })).toBeVisible();
      expect(await nav.getByRole("link", { name: "Español" }).getAttribute("href")).toBe(
        route === "/en" ? "/es" : "/es/sources",
      );
    }
    await context.close();
  },
);

// A paused account (v1-39): the stand-in starts paused through `tl.e2eAccountPaused`. The banner and the notice are not
// drawn in any render; both are built from the design system (docs/design/checklists/Shell.md, section 9).
test.describe("Paused account", () => {
  test.beforeEach(async ({ page }) => {
    await page.addInitScript(() => {
      window.localStorage.setItem("tl.e2eAccountPaused", "1");
    });
  });

  test("the banner sits above Settings, which keeps its content, and Resume takes it away", async ({ page }) => {
    await page.goto("/en/settings");
    const banner = page.getByTestId("paused-banner");
    await expect(banner).toBeVisible();
    await expect(banner).toHaveAttribute("role", "status");
    await expect(banner).toContainText("Your account is paused.");
    await expect(banner).toContainText("Resume to see your jobs and use your AI again.");
    await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
    await expect(page.getByTestId("paused-notice")).toHaveCount(0);
    // The strip is the warning-soft surface with warning text, above the header.
    const [fill, text, warningSoft, warning] = await banner.evaluate((el) => {
      const read = (token: string): string => {
        const probe = document.createElement("span");
        probe.style.color = `var(${token})`;
        document.body.appendChild(probe);
        const value = getComputedStyle(probe).color;
        probe.remove();
        return value;
      };
      const style = getComputedStyle(el);
      return [style.backgroundColor, style.color, read("--color-warning-soft"), read("--color-warning")];
    });
    expect(fill).toBe(warningSoft);
    expect(text).toBe(warning);
    expect((await banner.boundingBox())?.width).toBe(page.viewportSize()?.width);
    await expectNoHorizontalPageScroll(page);
    await banner.getByRole("button", { name: "Resume" }).click();
    await expect(banner).toHaveCount(0);
    await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
  });

  test("Today shows the notice in place of its content, inside the shell, with Resume and the Privacy center", async ({
    page,
  }) => {
    await page.goto(APP);
    const notice = page.getByTestId("paused-notice");
    await expect(notice).toBeVisible();
    await expect(notice.getByRole("heading", { level: 1, name: "Your account is paused" })).toBeVisible();
    await expect(notice).toContainText("Resume to see your jobs and use your AI again.");
    await expect(notice).toContainText("Your data rights still work.");
    await expect(page.getByRole("navigation", { name: /^(Main|Primary)$/ }).first()).toBeAttached();
    await expectNoHorizontalPageScroll(page);
    await expectTouchTargets(page, '[data-testid="paused-banner"] button, [data-testid="paused-notice"] button');
    // The notice is the card's width (520) centred, on the surface with the line border and radius 18.
    const card = notice.locator("> div");
    const style = await card.evaluate((el) => {
      const s = getComputedStyle(el);
      return { radius: s.borderTopLeftRadius, width: el.getBoundingClientRect().width };
    });
    expect(style.radius).toBe("18px");
    expect(style.width).toBeLessThanOrEqual(520);
    await notice.getByRole("link", { name: "Open the Privacy center" }).click();
    await expect(page).toHaveURL(/\/en\/privacy-center$/);
    await expect(page.getByRole("heading", { level: 1, name: "Privacy center" })).toBeVisible();
  });

  test("Resume in the notice brings Today back", async ({ page }) => {
    await page.goto(APP);
    await page.getByTestId("paused-notice").getByRole("button", { name: "Resume" }).click();
    await expect(page.getByTestId("paused-notice")).toHaveCount(0);
    await expect(page.getByTestId("paused-banner")).toHaveCount(0);
    await expect(page.getByRole("heading", { level: 1 }).first()).not.toHaveText("Your account is paused");
  });

  // v1-40 (maintainer's choice, 2026-12-18): the banner is pinned and the header sticks under it. Checklist P7; the
  // image is the viewport after scrolling to the bottom, `pbs-<width>[-dark].png` in out/shell (no row: a row's capture
  // is the full page, which cannot show a pinned element).
  for (const scheme of ["light", "dark"] as const) {
    test(`the banner stays pinned and the header sticks under it when Settings is scrolled (${scheme})`, async ({
      page,
    }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.setViewportSize({ width: page.viewportSize()?.width ?? 390, height: 560 });
      await page.goto("/en/settings");
      const banner = page.getByTestId("paused-banner");
      await expect(banner).toBeVisible();
      await page.waitForLoadState("networkidle");
      await page.evaluate(() => document.fonts.ready);
      await page.evaluate(() => {
        window.scrollTo(0, document.documentElement.scrollHeight);
      });
      await page.waitForFunction(() => window.scrollY > 200);
      const bannerBox = await banner.boundingBox();
      const headerBox = await page.locator("header").first().boundingBox();
      expect(bannerBox?.y).toBeCloseTo(0, 0);
      expect(Math.abs((headerBox?.y ?? -9) - ((bannerBox?.y ?? 0) + (bannerBox?.height ?? 0)))).toBeLessThanOrEqual(1);
      await expectNoHorizontalPageScroll(page);
      const width = String(page.viewportSize()?.width ?? 0);
      await page.screenshot({ path: join(OUT_DIR, "shell", `pbs-${width}${scheme === "dark" ? "-dark" : ""}.png`) });
    });
  }

  for (const scheme of ["light", "dark"] as const) {
    test(`the banner and the notice meet AA in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto(APP);
      await expect(page.getByTestId("paused-notice")).toBeVisible();
      expect(await lowContrast(page, '[data-testid="paused-banner"]')).toEqual([]);
      expect(await lowContrast(page, '[data-testid="paused-notice"]')).toEqual([]);
    });
  }
});

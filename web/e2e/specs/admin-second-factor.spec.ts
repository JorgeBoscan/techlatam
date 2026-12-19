// The admin area's second factor (admin-totp WP02): an admin with no factor enrols and reaches the overview; a new
// sign-in types a code; five wrong codes lock the area. At phone and desktop size (the two projects in
// playwright.config.ts), never scrolling sideways. The mock's `tl.e2eSecondFactor` seeds the state before the first
// load (a new page load is a new sign-in); the right code is 123456. Every state is also photographed in light and
// dark into web/e2e/design/out/admin-second-factor/ for the design check (git-ignored).
import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll } from "../helpers";

const SHOTS = "e2e/design/out/admin-second-factor";

async function startAs(page: Page, state: string, offline?: string): Promise<void> {
  await page.addInitScript(
    ([factor, off]) => {
      window.localStorage.setItem("tl.e2eRole", "admin");
      window.localStorage.setItem("tl.e2eSecondFactor", String(factor));
      if (off) window.localStorage.setItem("tl.e2eFactorOffline", off);
    },
    [state, offline],
  );
}

/**
 * The screen as it is, in light and dark (the page follows the system theme), once per project. A full-page capture
 * paints a fixed or sticky bar over the content at the point where the capture scrolls; the phone's bottom tab bar is hidden for
 * the capture only (the page's own layout is checked by the assertions before it).
 */
async function shoot(page: Page, name: string, project: string): Promise<void> {
  const hidden = await page.evaluate(() => {
    const bars = [...document.querySelectorAll<HTMLElement>("body *")].filter((element) => {
      const style = getComputedStyle(element);
      return (style.position === "fixed" || style.position === "sticky") && style.bottom !== "auto";
    });
    for (const bar of bars) {
      bar.dataset["shotHidden"] = "";
      bar.style.visibility = "hidden";
    }
    return bars.length;
  });
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    await page.evaluate(() => {
      window.scrollTo(0, 0);
    });
    await page.screenshot({ path: `${SHOTS}/${name}-${project}-${scheme}.png`, fullPage: true });
  }
  await page.emulateMedia({ colorScheme: "light" });
  if (hidden > 0) {
    await page.evaluate(() => {
      for (const bar of document.querySelectorAll<HTMLElement>("[data-shot-hidden]")) {
        bar.style.visibility = "";
        delete bar.dataset["shotHidden"];
      }
    });
  }
}

async function typeCode(page: Page, code: string): Promise<void> {
  const field = page.getByLabel("6-digit code");
  await field.fill(code);
}

test("an admin with no factor enrols and reaches the overview", async ({ page }, info) => {
  await startAs(page, "none");
  await page.goto("/en/admin");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "Set up your authenticator app" })).toBeVisible();
  await expect(main.getByRole("img", { name: /QR code/ })).toBeVisible();
  await expect(main.getByText("JBSW Y3DP EHPK 3PXP")).toBeVisible();
  await expect(main.getByRole("heading", { name: "Overview" })).toHaveCount(0);
  await expect(page.getByLabel("6-digit code")).toBeFocused();
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
  await shoot(page, "enrol", info.project.name);

  await typeCode(page, "000000");
  await main.getByRole("button", { name: "Confirm and turn on" }).click();
  await expect(main.getByRole("alert")).toContainText("That code didn't work");
  await expect(page.getByLabel("6-digit code")).toBeFocused();
  await expectNoHorizontalPageScroll(page);
  await shoot(page, "enrol-wrong-code", info.project.name);

  await typeCode(page, "123456");
  await main.getByRole("button", { name: "Confirm and turn on" }).click();
  await expect(main.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
  await expectNoHorizontalPageScroll(page);
});

test("a new sign-in types a code and reaches the overview", async ({ page }, info) => {
  await startAs(page, "required");
  await page.goto("/en/admin");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "Enter your code" })).toBeVisible();
  await expect(main.getByRole("img")).toHaveCount(0);
  await expect(page.getByLabel("6-digit code")).toBeFocused();
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
  await shoot(page, "code", info.project.name);

  await typeCode(page, "123456");
  await main.getByRole("button", { name: "Continue" }).click();
  await expect(main.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
});

// v1-29 FR-005: the prompt stands in for the page at the URL, so the admin menu marks that page as current.
for (const { path, link } of [
  { path: "/en/admin", link: "Overview" },
  { path: "/en/admin/sources", link: "Companies and sources" },
]) {
  test(`the code prompt at ${path} marks "${link}" as the current admin page`, async ({ page }) => {
    await startAs(page, "required");
    await page.goto(path);
    await expect(page.getByRole("main").getByRole("heading", { level: 1, name: "Enter your code" })).toBeVisible();
    const menu = page.getByRole("navigation", { name: "Admin" });
    await expect(menu.getByRole("link", { name: link, exact: true })).toHaveAttribute("aria-current", "page");
    await expect(menu.locator("[aria-current]")).toHaveCount(1);
  });
}

test("five wrong codes lock the area, and the locked card has no field", async ({ page }, info) => {
  await startAs(page, "required");
  await page.goto("/en/admin");
  const main = page.getByRole("main");
  for (let attempt = 0; attempt < 5; attempt += 1) {
    await typeCode(page, "000000");
    await main.getByRole("button", { name: "Continue" }).click();
    if (attempt < 4) await expect(main.getByRole("alert")).toContainText("That code didn't work");
  }
  await expect(main.getByRole("heading", { level: 1, name: "Codes are paused" })).toBeVisible();
  await expect(main.getByRole("textbox")).toHaveCount(0);
  await expect(main.getByText(/Try again after \d{1,2}:\d{2}/)).toBeVisible();
  await expect(main.getByRole("button", { name: "Try again" })).toBeVisible();
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
  await shoot(page, "locked", info.project.name);
});

test("the lock ends by itself: the card returns to the code prompt with no click", async ({ page }, info) => {
  await page.clock.install();
  await startAs(page, "locked");
  await page.goto("/en/admin");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "Codes are paused" })).toBeVisible();
  await expect(main.getByRole("button", { name: "Try again" })).toBeVisible();
  await page.clock.fastForward("15:05");
  await expect(main.getByRole("heading", { level: 1, name: "Enter your code" })).toBeVisible();
  await expectNoHorizontalPageScroll(page);
  await shoot(page, "locked-expired", info.project.name);
});

test("an admin whose state cannot be read gets a retry card, not the admin page", async ({ page }, info) => {
  await startAs(page, "required", "me");
  await page.goto("/en/admin");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 1, name: "We couldn't check your access" })).toBeVisible();
  await expect(main.getByRole("button", { name: "Try again" })).toBeVisible();
  await expect(main.getByRole("heading", { name: "Overview" })).toHaveCount(0);
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
  await shoot(page, "unavailable", info.project.name);
});

test("a network failure keeps the code and says so", async ({ page }, info) => {
  await startAs(page, "required", "1");
  await page.goto("/en/admin");
  const main = page.getByRole("main");
  await typeCode(page, "123456");
  await main.getByRole("button", { name: "Continue" }).click();
  await expect(main.getByRole("alert")).toContainText("couldn't reach the server");
  await expect(page.getByLabel("6-digit code")).toHaveValue("123456");
  await expectNoHorizontalPageScroll(page);
  await shoot(page, "network-error", info.project.name);
});

test("the key could not be prepared: an error with a retry", async ({ page }, info) => {
  await startAs(page, "none", "enrol");
  await page.goto("/en/admin");
  const main = page.getByRole("main");
  await expect(main.getByRole("alert")).toContainText("couldn't prepare your key");
  await expect(main.getByRole("button", { name: "Try again" })).toBeVisible();
  await expectNoHorizontalPageScroll(page);
  await shoot(page, "enrol-load-error", info.project.name);
});

test("Spanish and Portuguese read natively", async ({ page }) => {
  await startAs(page, "required");
  await page.goto("/es/admin");
  await expect(page.getByRole("heading", { level: 1, name: "Escribe tu código" })).toBeVisible();
  await page.goto("/pt/admin");
  await expect(page.getByRole("heading", { level: 1, name: "Digite seu código" })).toBeVisible();
});

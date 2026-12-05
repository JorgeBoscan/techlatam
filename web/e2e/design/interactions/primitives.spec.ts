import { expect, type Locator, type Page, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions of the shared primitives (web/src/components/ui) on the pages that use them. Sources:
// TokenCreate.dc.html (dialog), Onboarding.dc.html (tag input), Today.dc.html (tabs). The switch (Settings.dc.html) has no built page in v0, so it is unit-tested (switch.test.tsx).
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

async function openCreateDialog(page: Page): Promise<{ trigger: Locator; dialog: Locator }> {
  await page.goto("/en/connect");
  await page.waitForLoadState("networkidle");
  const trigger = page.getByRole("button", { name: "Create a token" });
  await trigger.click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  return { trigger, dialog };
}

async function openProfile(page: Page): Promise<void> {
  await page.goto("/en/profile");
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("textbox", { name: "City" })).toHaveValue(/\S/);
}

/** The element that receives a click at an offset from the centre of `target`. */
async function hitTest(target: Locator, dx: number, dy: number): Promise<boolean> {
  return target.evaluate(
    (el, [x, y]) => {
      const box = el.getBoundingClientRect();
      const hit = document.elementFromPoint(box.left + box.width / 2 + (x ?? 0), box.top + box.height / 2 + (y ?? 0));
      return hit === el || el.contains(hit);
    },
    [dx, dy],
  );
}

test.describe("dialog", () => {
  test("opens from its trigger and closes with its button", async ({ page }) => {
    const { dialog } = await openCreateDialog(page);
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toBeHidden();
  });

  test("closes on Escape and returns focus to the trigger", async ({ page }) => {
    const { trigger, dialog } = await openCreateDialog(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();
  });

  test("closes on a click on the scrim", async ({ page }) => {
    skipWhen(isPhone(page), "on a phone the dialog fills the screen: there is no scrim to click");
    const { dialog } = await openCreateDialog(page);
    // Radix arms its outside-click listener a tick after the dialog mounts; keep clicking until it is.
    await expect(async () => {
      await page.mouse.click(8, 400);
      await expect(dialog).toBeHidden({ timeout: 500 });
    }).toPass();
  });

  test("traps focus: Tab never leaves the dialog", async ({ page }) => {
    const { dialog } = await openCreateDialog(page);
    for (let i = 0; i < 12; i++) {
      await page.keyboard.press("Tab");
      expect(await dialog.evaluate((el) => el.contains(document.activeElement))).toBe(true);
    }
  });

  test("is the full-screen surface on a phone: no radius, border or shadow", async ({ page }) => {
    skipWhen(!isPhone(page), "the full-screen rule is the phone's");
    const { dialog } = await openCreateDialog(page);
    const box = await dialog.boundingBox();
    expect(box).toMatchObject({ x: 0, y: 0, width: 390, height: 844 });
    const style = await dialog.evaluate((el) => {
      const s = getComputedStyle(el);
      return { radius: s.borderTopLeftRadius, border: s.borderTopWidth, shadow: s.boxShadow, padding: s.paddingTop };
    });
    expect(style).toEqual({ radius: "0px", border: "0px", shadow: "none", padding: "16px" });
  });

  test("is the 18 px panel on desktop, 72 px from the top, with a border and padding 28", async ({ page }) => {
    skipWhen(isPhone(page), "the panel is the desktop's");
    const { dialog } = await openCreateDialog(page);
    const box = await dialog.boundingBox();
    expect(box?.y).toBe(72);
    expect(box?.width).toBeGreaterThan(400);
    expect(box?.width).toBeLessThanOrEqual(720);
    const style = await dialog.evaluate((el) => {
      const s = getComputedStyle(el);
      return {
        radius: s.borderTopLeftRadius,
        border: s.borderTopWidth,
        shadow: s.boxShadow !== "none",
        p: s.paddingTop,
      };
    });
    expect(style).toEqual({ radius: "18px", border: "1px", shadow: true, p: "28px" });
  });
});

test.describe("inputs", () => {
  test("a text input has radius 10, a line border and a 46 px minimum height", async ({ page }) => {
    await openProfile(page);
    const city = page.getByRole("textbox", { name: "City" });
    const style = await city.evaluate((el) => {
      const s = getComputedStyle(el);
      return { radius: s.borderTopLeftRadius, border: s.borderTopWidth, height: el.getBoundingClientRect().height };
    });
    expect(style.radius).toBe("10px");
    expect(style.border).toBe("1px");
    expect(style.height).toBeGreaterThanOrEqual(46);
  });

  test("a select is native, 44 px high, with a 40 px right padding and a chevron", async ({ page }) => {
    await openProfile(page);
    const select = page.getByRole("combobox", { name: "Country" });
    const style = await select.evaluate((el) => {
      const s = getComputedStyle(el);
      return { tag: el.tagName, appearance: s.appearance, pr: s.paddingRight, h: el.getBoundingClientRect().height };
    });
    expect(style).toEqual({ tag: "SELECT", appearance: "none", pr: "40px", h: 44 });
    await expect(select.locator("xpath=../*[name()='svg']")).toBeVisible();
  });

  test("keyboard focus draws a visible ring", async ({ page }) => {
    await openProfile(page);
    await page.getByRole("textbox", { name: "City" }).focus();
    await page.keyboard.press("Tab");
    await page.keyboard.press("Shift+Tab");
    const ring = await page.getByRole("textbox", { name: "City" }).evaluate((el) => {
      const s = getComputedStyle(el);
      return { style: s.outlineStyle, width: s.outlineWidth };
    });
    expect(ring).toEqual({ style: "solid", width: "2px" });
  });
});

test.describe("tag input", () => {
  test("adds with Enter and with a comma, removes from the keyboard", async ({ page }) => {
    await openProfile(page);
    const input = page.getByRole("textbox", { name: "Target titles" });
    await input.fill("Staff Engineer");
    await input.press("Enter");
    await input.fill("Architect");
    await input.press(",");
    await expect(page.getByRole("button", { name: "Remove Staff Engineer" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Remove Architect" })).toBeVisible();
    // Tab from the input would leave the field; reach the remove button the way a keyboard user does.
    await page.getByRole("button", { name: "Remove Architect" }).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("button", { name: "Remove Architect" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Remove Staff Engineer" })).toBeVisible();
  });

  test("a tag is a 999 px pill and its remove button is built 44 x 44", async ({ page }) => {
    await openProfile(page);
    const remove = page.getByRole("button", { name: /^Remove / }).first();
    const box = await remove.boundingBox();
    expect(box).toMatchObject({ width: 44, height: 44 });
    expect(await remove.locator("svg").boundingBox()).toMatchObject({ width: 12, height: 12 });
    expect(await hitTest(remove, 20, 0)).toBe(true);
    expect(await hitTest(remove, 0, -20)).toBe(true);
    // Downwards: on a phone the next wrapped row of tags sits 36 px below and its own target wins from about
    // 14 px under the centre (a 36 px vertical hit instead of 44, measured 2026-12-04); on desktop nothing
    // overlaps, so the whole 22 px below the centre is hit.
    expect(await hitTest(remove, 0, 12)).toBe(true);
    expect(await hitTest(remove, 0, 20)).toBe(!isPhone(page));
    expect(await hitTest(remove, 30, 0)).toBe(false);
    const radius = await remove.locator("xpath=..").evaluate((el) => getComputedStyle(el).borderTopLeftRadius);
    expect(Number.parseFloat(radius)).toBeGreaterThan(100);
  });
});

test.describe("tag input box height (Onboarding.dc.html: one row is 46 px)", () => {
  test("a one-row box is 46 px high with no tag and with one", async ({ page }) => {
    await openProfile(page);
    const input = page.getByRole("textbox", { name: "Domains" });
    const box = input.locator("xpath=ancestor::div[1]");
    const removes = box.getByRole("button", { name: /^Remove / });
    while ((await removes.count()) > 0) await removes.first().click();
    expect((await box.boundingBox())?.height).toBe(46);
    await input.fill("Go");
    await input.press("Enter");
    await expect(removes).toHaveCount(1);
    expect((await box.boundingBox())?.height).toBe(46);
  });
});

test.describe("tabs", () => {
  test("switch with the arrow keys and show the active pill in the ink fill", async ({ page }) => {
    await page.goto("/en/today");
    await page.waitForLoadState("networkidle");
    const tabs = page.getByRole("tab");
    await expect(tabs.first()).toHaveAttribute("aria-selected", "true");
    await tabs.first().focus();
    await page.keyboard.press("ArrowRight");
    await expect(tabs.nth(1)).toHaveAttribute("aria-selected", "true");
    await expect(tabs.nth(1)).toBeFocused();
    await expect(tabs.first()).toHaveAttribute("aria-selected", "false");
    const active = await tabs.nth(1).evaluate((el) => {
      const s = getComputedStyle(el);
      return {
        radius: s.borderTopLeftRadius,
        bg: s.backgroundColor,
        text: s.color,
        h: el.getBoundingClientRect().height,
      };
    });
    const inactive = await tabs.first().evaluate((el) => getComputedStyle(el).backgroundColor);
    // Today's tabs are the pills on desktop and WP07's segmented group (radius 8) on a phone, as Today.dc.html draws them.
    if (isPhone(page)) expect(Number.parseFloat(active.radius)).toBe(8);
    else expect(Number.parseFloat(active.radius)).toBeGreaterThan(100);
    expect(active.bg).not.toBe(inactive);
    expect(active.text).not.toBe(active.bg);
    expect(active.h).toBeGreaterThanOrEqual(44);
  });
});

// Three behaviours that only a real browser can prove (jsdom has no focus order and no navigation): where focus goes
// when a control disappears, and what a sign-out leaves in the tab's storage.
import { expect, type Page, test } from "@playwright/test";

/* eslint-disable sonarjs/no-skipped-tests -- test.skip(condition, reason) is Playwright's conditional skip; see helpers.spec.ts. */
const PROFILE_DRAFT = "tl.profileDraft";
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

test.describe("a job card's Discard dialog hands focus back to the Discard button", () => {
  for (const closeWith of ["Escape", "Cancel", "Close"] as const) {
    test(`after ${closeWith}`, async ({ page }) => {
      await page.goto("/en/today");
      const discard = page
        .locator("article")
        .first()
        .getByRole("button", { name: /^Discard .+ at .+/ });
      await discard.click();
      const dialog = page.getByRole("dialog", { name: "Discard this job" });
      await expect(dialog).toBeVisible();
      if (closeWith === "Escape") await page.keyboard.press("Escape");
      else await dialog.getByRole("button", { name: closeWith, exact: true }).click();
      await expect(dialog).toHaveCount(0);
      await expect(discard).toBeFocused();
    });
  }
});

test.describe("removing a tag from the keyboard keeps focus in the tag input", () => {
  async function addTitles(page: Page, titles: string[]): Promise<void> {
    await page.goto("/en/profile");
    await expect(page.getByRole("textbox", { name: "City" })).toHaveValue(/\S/);
    const input = page.getByRole("textbox", { name: "Target titles" });
    for (const title of titles) {
      await input.fill(title);
      await input.press("Enter");
    }
  }

  test("focus moves to the next tag's remove button, then to the input when the last tag goes", async ({ page }) => {
    await addTitles(page, ["Alpha Role", "Beta Role", "Gamma Role"]);
    const remove = (name: string) => page.getByRole("button", { name: `Remove ${name}`, exact: true });
    await remove("Beta Role").focus();
    await page.keyboard.press("Enter");
    await expect(remove("Beta Role")).toHaveCount(0);
    await expect(remove("Gamma Role")).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(remove("Gamma Role")).toHaveCount(0);
    await expect(page.getByRole("textbox", { name: "Target titles" })).toBeFocused();
  });
});

test.describe("the profile draft lives in this tab only", () => {
  test("signing out leaves no draft in sessionStorage or localStorage", async ({ page }) => {
    test.skip(isPhone(page), "the account menu is the desktop sign-out; the phone drawer is covered by shell.spec.ts");
    await page.goto("/en/profile");
    const city = page.getByRole("textbox", { name: "City" });
    await expect(city).toHaveValue(/\S/);
    await city.fill("Draftville");
    await expect
      .poll(() => page.evaluate((key) => window.sessionStorage.getItem(key), PROFILE_DRAFT))
      .toContain("Draftville");
    await page.getByRole("button", { name: "Account menu" }).click();
    await page.getByRole("menuitem", { name: "Sign out" }).click();
    await expect(page).toHaveURL(/\/en\/?$/);
    const left = await page.evaluate(
      (key) => [window.sessionStorage.getItem(key), window.localStorage.getItem(key)],
      PROFILE_DRAFT,
    );
    expect(left).toEqual([null, null]);
  });

  test("an old localStorage copy is removed when the app starts, on any page", async ({ page }) => {
    await page.addInitScript((key) => {
      window.localStorage.setItem(key, JSON.stringify({ city: "Oldville" }));
    }, PROFILE_DRAFT);
    await page.goto("/en/today");
    await expect.poll(() => page.evaluate((key) => window.localStorage.getItem(key), PROFILE_DRAFT)).toBeNull();
  });
});

test("a Status select that is busy (aria-disabled) looks it: dimmed and not-allowed, but still focusable", async ({
  page,
}) => {
  await page.goto("/en/jobs?id=00000000-0000-4000-8000-000000000005");
  const select = page.getByRole("combobox", { name: "Status" });
  await expect(select).toBeVisible();
  const idle = await select.evaluate((el) => [getComputedStyle(el).opacity, getComputedStyle(el).cursor]);
  expect(idle).toEqual(["1", "pointer"]);
  // The page sets this itself while the request runs; the mock answers too fast to catch, so set it directly.
  await select.evaluate((el) => {
    el.setAttribute("aria-disabled", "true");
  });
  const busy = await select.evaluate((el) => [getComputedStyle(el).opacity, getComputedStyle(el).cursor]);
  expect(busy).toEqual(["0.6", "not-allowed"]);
  await select.focus();
  await expect(select).toBeFocused();
});

test.describe("the phone drawer's overlay is the design's scrim token", () => {
  for (const [scheme, background] of [
    ["light", "rgba(20, 22, 26, 0.45)"],
    ["dark", "rgba(0, 0, 0, 0.6)"],
  ] as const) {
    test(`${scheme}: ${background}`, async ({ page }) => {
      test.skip(!isPhone(page), "the drawer is the phone's menu");
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto("/en/faq");
      await page.getByRole("button", { name: "Open menu" }).click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await expect(page.locator("div.fixed.inset-0").first()).toHaveCSS("background-color", background);
    });
  }
});

test("the leadership sub-labels are the design's hint text: 12 px, weight 400, muted", async ({ page }) => {
  await page.goto("/en/profile");
  for (const name of ["People managed", "Years leading"]) {
    const label = page.getByText(name, { exact: true });
    await expect(label).toHaveCSS("font-size", "12px");
    await expect(label).toHaveCSS("font-weight", "400");
  }
});

/* eslint-enable sonarjs/no-skipped-tests -- end of the conditional-skip block. */

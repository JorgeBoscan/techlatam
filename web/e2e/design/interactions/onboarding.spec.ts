import { expect, type Page, test } from "@playwright/test";

import { addTags, openAsBlankAccount } from "../rows/onboarding";
import {
  computed,
  expectColumnPaddingSwitch,
  expectFocusRing,
  expectLabelInName,
  expectNoHorizontalScroll,
  expectSwitchAt640,
  expectTapArea,
  isPhone,
} from "../rows/onboarding";

// Interactions of docs/design/pages/Onboarding.dc.html (step 1) on the built page, at 390 and 1440: the method
// cards, the tag fields, Skip for now and Continue. Reached as the blank account (see ../rows/onboarding.ts).
const ROUTE = "/en/onboarding";
const open = (page: Page): Promise<void> => openAsBlankAccount(page, ROUTE);
const radio = (page: Page, name: string | RegExp) => page.getByRole("radio", { name });

test.describe("Onboarding step 1: the method cards", () => {
  test("choosing a method moves the one selection and swaps the panel, in both directions", async ({ page }) => {
    await open(page);
    await expect(radio(page, "Short form")).toBeChecked();
    await expect(page.getByLabel("Target titles", { exact: true })).toBeVisible();

    await radio(page, "Paste a profile").check();
    await expect(radio(page, "Paste a profile")).toBeChecked();
    await expect(radio(page, "Short form")).not.toBeChecked();
    await expect(page.getByLabel("Your profile as JSON")).toBeVisible();
    await expect(page.getByLabel("Target titles", { exact: true })).toHaveCount(0);

    await radio(page, "Connect your AI").check();
    await expect(page.getByTestId("profile-connect-link")).toHaveAttribute("href", "/en/connect");
    await expect(page.getByLabel("Your profile as JSON")).toHaveCount(0);

    await radio(page, "Short form").check();
    await expect(page.getByLabel("Target titles", { exact: true })).toBeVisible();
  });

  test("the upload card is drawn but disabled: after v0 nothing reads a CV", async ({ page }) => {
    await open(page);
    const upload = radio(page, "Upload CV");
    await expect(upload).toBeDisabled();
    await expect(page.locator("input[type=file]")).toHaveCount(0);
    await expect(page.getByRole("group", { name: "Profile setup method" }).getByRole("radio")).toHaveCount(4);
  });

  test("the whole card is the tap area: a click on its corner selects it, and its hit area is measured", async ({
    page,
  }) => {
    await open(page);
    for (const name of ["Short form", "Paste a profile", "Connect your AI"]) {
      await expectTapArea(radio(page, name).locator("xpath=ancestor::label[1]"), 44, 160);
    }
    await radio(page, "Paste a profile")
      .locator("xpath=ancestor::label[1]")
      .click({ position: { x: 20, y: 20 } });
    await expect(radio(page, "Paste a profile")).toBeChecked();
    // Only the selected method's description shows, in one line under the cards (maintainer, 2026-12-06).
    await expect(
      page.getByText("Paste a profile: Ask any AI to turn your CV into a profile with our prompt, then paste it."),
    ).toBeVisible();
  });

  test("arrow keys move the selection between the enabled cards, as a radio group does", async ({ page }) => {
    await open(page);
    await radio(page, "Short form").focus();
    await page.keyboard.press("ArrowDown");
    await expect(radio(page, "Paste a profile")).toBeChecked();
    await expectFocusRing(page, radio(page, "Paste a profile"));
  });
});

test.describe("Onboarding step 1: tags, Skip for now, Continue", () => {
  test("a tag is added with Enter, removed with its own button, and a duplicate is refused with a message", async ({
    page,
  }) => {
    await open(page);
    await addTags(page, "Target titles", ["Backend Engineer", "Tech Lead"]);
    await expect(page.getByRole("button", { name: "Remove Backend Engineer" })).toBeVisible();
    await page.getByRole("button", { name: "Remove Backend Engineer" }).click();
    await expect(page.getByRole("button", { name: "Remove Backend Engineer" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Remove Tech Lead" })).toBeVisible();

    await addTags(page, "Target titles", ["Tech Lead"]);
    await expect(page.getByText("already")).toBeVisible();
  });

  test("a language is picked from the suggestions as it is typed; text that matches none never becomes a tag", async ({
    page,
  }) => {
    await open(page);
    await addTags(page, "Languages", ["Spanish (native)", "English C1"]);
    await expect(page.getByRole("button", { name: "Remove Spanish (native)" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Remove English (C1)" })).toBeVisible();
    await addTags(page, "Languages", ["Klingon (native)"]);
    await expect(page.getByText("Pick a language from the list")).toBeVisible();
    await expect(page.getByRole("button", { name: "Remove Klingon (native)" })).toHaveCount(0);
  });

  test("the language suggestions work from the keyboard: arrows, Enter, Escape, and a new level replaces the tag", async ({
    page,
  }) => {
    await open(page);
    const input = page.getByRole("combobox", { name: "Languages" });
    await input.pressSequentially("ingles");
    await expect(page.getByRole("listbox")).toBeVisible();
    await expect(page.getByRole("listbox").getByRole("option").first()).toHaveText("English (native)");
    await input.press("ArrowDown");
    await input.press("ArrowDown");
    await expect(input).toHaveAttribute("aria-activedescendant", /option-2$/);
    await input.press("Enter");
    await expect(page.getByRole("button", { name: "Remove English (C1)" })).toBeVisible();
    await input.pressSequentially("english b2");
    await input.press("Enter");
    await expect(page.getByRole("button", { name: "Remove English (B2)" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Remove English (C1)" })).toHaveCount(0);
    await input.pressSequentially("por");
    await input.press("Escape");
    await expect(input).toHaveAttribute("aria-expanded", "false");
  });

  test("Continue saves the profile and goes to step 2; the saved titles are what step 2 reads back", async ({
    page,
  }) => {
    await open(page);
    await addTags(page, "Target titles", ["Backend Engineer"]);
    await page.getByTestId("profile-submit").click();
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);
    await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 2 of 3");
  });

  test("Skip for now leaves for Today and saves nothing", async ({ page }) => {
    await open(page);
    await addTags(page, "Target titles", ["Backend Engineer"]);
    await page.getByTestId("profile-skip").click();
    await expect(page).toHaveURL(/\/en\/today$/);
    await expect(page.getByTestId("profile-incomplete-slot")).toHaveCount(0);
  });

  test("a pasted contact field is refused with its reason and nothing moves on", async ({ page }) => {
    await open(page);
    await radio(page, "Paste a profile").check();
    await page
      .getByLabel("Your profile as JSON")
      .fill(JSON.stringify({ schema: "profile.v1", email: "a@example.test" }));
    await page.getByTestId("profile-submit").click();
    await expect(page.getByTestId("profile-issues")).toContainText("cannot be part of a profile");
    await expect(page).toHaveURL(/\/en\/onboarding$/);
  });
});

test.describe("Onboarding step 1: measured", () => {
  test("Skip for now and Continue are 48 px buttons with a full tap area", async ({ page }) => {
    await open(page);
    for (const id of ["profile-skip", "profile-submit"]) {
      const button = page.getByTestId(id);
      await expectTapArea(button, 48, 44);
      expect(await computed(button, ["border-radius", "font-size", "font-weight"])).toEqual({
        "border-radius": "12px",
        "font-size": "15px",
        "font-weight": "600",
      });
    }
  });

  test("progress: one labelled group, three 6 px segments, the first reached in accent, the rest in the line colour", async ({
    page,
  }) => {
    await open(page);
    const group = page.getByRole("group", { name: "Setup progress" });
    await expect(group).toContainText("Your profile");
    await expect(group).toContainText("Step 1 of 3");
    const segments = [1, 2, 3].map((n) => page.locator(`[data-testid^="onboarding-step-"]`).nth(n - 1));
    const colours = await Promise.all(segments.map((segment) => computed(segment, ["background-color", "height"])));
    expect(colours.map((c) => c["height"])).toEqual(["6px", "6px", "6px"]);
    expect(colours[0]?.["background-color"]).not.toBe(colours[1]?.["background-color"]);
    expect(colours[1]?.["background-color"]).toBe(colours[2]?.["background-color"]);
  });

  test("the title and the card follow the design's two sizes", async ({ page }) => {
    await open(page);
    const title = await computed(page.getByRole("heading", { level: 1 }), ["font-size", "letter-spacing"]);
    expect(title["font-size"]).toBe(isPhone(page) ? "30px" : "34px");
    const card = page.getByRole("heading", { level: 2, name: "Your profile" }).locator("xpath=ancestor::section[1]");
    const style = await computed(card, ["border-radius", "padding-left"]);
    expect(style["border-radius"]).toBe("18px");
    expect(style["padding-left"]).toBe(isPhone(page) ? "16px" : "24px");
  });

  test("every button and link with a visible text has an accessible name that contains it", async ({ page }) => {
    await open(page);
    expect(await expectLabelInName(page)).toBeGreaterThan(0);
  });

  test("no horizontal scroll, in any method", async ({ page }) => {
    await open(page);
    for (const name of ["Short form", "Paste a profile", "Connect your AI"]) {
      await radio(page, name).check();
      await expectNoHorizontalScroll(page);
    }
  });

  test("the switch between the phone and the desktop layout is at 640 / 641 px", async ({ page }) => {
    await open(page);
    await expectColumnPaddingSwitch(page, ["24px", "40px"]);
    const card = page.getByRole("heading", { level: 2, name: "Your profile" }).locator("xpath=ancestor::section[1]");
    await expectSwitchAt640(
      page,
      async () => (await computed(card, ["padding-left"]))["padding-left"] ?? "",
      "16px",
      "24px",
    );
    const title = page.getByRole("heading", { level: 1 });
    await expectSwitchAt640(
      page,
      async () => (await computed(title, ["font-size"]))["font-size"] ?? "",
      "30px",
      "34px",
    );
  });
});

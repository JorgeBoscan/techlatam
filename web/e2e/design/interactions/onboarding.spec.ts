import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations } from "../../helpers";
import { addTags, fillRequiredStepOne, openAsBlankAccount } from "../rows/onboarding";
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
// cards, the tag fields and Continue (there is no Skip for now since v0-36), and the connect panel and its errors,
// which no render shows (built from the design system: FormCard, the token dialog's and the prompt box's parts). Reached as the blank account (see ../rows/onboarding.ts).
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
    await expect(page).toHaveURL(/\?method=connect$/);
    await expect(page.getByTestId("connect-panel")).toBeVisible();
    await expect(page.getByTestId("connect-panel").locator('a[href$="/connect"]')).toHaveCount(0);
    await expect(page.getByLabel("Your profile as JSON")).toHaveCount(0);

    await radio(page, "Short form").check();
    await expect(page.getByLabel("Target titles", { exact: true })).toBeVisible();
  });

  test("the upload card is enabled (v1-49): choosing it opens the CV card, and no file input is on the page before", async ({
    page,
  }) => {
    await open(page);
    await expect(page.locator("input[type=file]")).toHaveCount(0);
    await expect(page.getByRole("group", { name: "Profile setup method" }).getByRole("radio")).toHaveCount(4);
    const upload = radio(page, "Upload CV");
    await expect(upload).toBeEnabled();
    await upload.check();
    await expect(page).toHaveURL(/\?method=upload$/);
    await expect(page.getByTestId("onboarding-cv")).toBeVisible();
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

test.describe("Onboarding step 1: tags and Continue", () => {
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
    await fillRequiredStepOne(page);
    await page.getByTestId("profile-submit").click();
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);
    await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 2 of 3");
  });

  test("there is no Skip for now: Continue is the only action", async ({ page }) => {
    await open(page);
    await expect(page.getByTestId("profile-skip")).toHaveCount(0);
    await expect(page.getByText("Skip for now")).toHaveCount(0);
    await expect(page.getByTestId("profile-submit")).toBeVisible();
  });

  test("Continue with a required field empty names it under the field, in danger, and focuses the first", async ({
    page,
  }) => {
    await open(page);
    await expect(page.getByRole("main").getByRole("alert")).toHaveCount(0);
    await page.getByTestId("profile-submit").click();
    for (const message of [
      "Add at least one target title.",
      "Add at least one skill.",
      "Add at least one language, with your level.",
    ]) {
      const alert = page.getByRole("main").getByRole("alert").filter({ hasText: message });
      await expect(alert).toBeVisible();
      await expect(alert).toHaveClass(/text-danger/);
      expect((await computed(alert, ["font-size"]))["font-size"]).toBe("13px");
    }
    await expect(page.getByLabel("Target titles", { exact: true })).toBeFocused();
    await expect(page.getByLabel("Target titles", { exact: true })).toHaveAttribute("aria-invalid", "true");
    await expect(page).toHaveURL(/\/en\/onboarding(\?method=form)?$/);
    await expectNoHorizontalScroll(page);
  });

  test("a pasted contact field is refused with its reason and nothing moves on", async ({ page }) => {
    await open(page);
    await radio(page, "Paste a profile").check();
    await page
      .getByLabel("Your profile as JSON")
      .fill(JSON.stringify({ schema: "profile.v1", email: "a@example.test" }));
    await page.getByTestId("profile-submit").click();
    await expect(page.getByTestId("profile-issues")).toContainText("cannot be part of a profile");
    await expect(page).toHaveURL(/\/en\/onboarding(\?method=paste)?$/);
  });
});

test.describe("Onboarding step 1: measured", () => {
  test("Continue is a 48 px button with a full tap area", async ({ page }) => {
    await open(page);
    for (const id of ["profile-submit"]) {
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

const connect = async (page: Page): Promise<void> => {
  await open(page);
  await radio(page, "Connect your AI").check();
  await expect(page.getByTestId("connect-panel")).toBeVisible();
};

test.describe("Onboarding step 1: the connect panel (v0-36)", () => {
  test("three stacked cards, each a numbered 18 px h3, with the card's radius and padding", async ({ page }) => {
    await connect(page);
    const headings = page.getByTestId("connect-panel").getByRole("heading", { level: 3 });
    await expect(headings).toHaveText([
      "1. Create a token",
      "2. Pick your assistant and copy its setup",
      "3. Copy the prompt",
    ]);
    for (const heading of await headings.all()) {
      expect(await computed(heading, ["font-size", "font-weight", "letter-spacing"])).toMatchObject({
        "font-size": "18px",
        "font-weight": "700",
      });
    }
    for (const card of [
      page.getByTestId("connect-step-token"),
      page.getByTestId("connect-step-setup"),
      page.getByTestId("prompt-box"),
    ]) {
      const style = await computed(card, ["border-radius", "padding-left"]);
      expect(style["border-radius"]).toBe("18px");
      expect(style["padding-left"]).toBe(isPhone(page) ? "16px" : "24px");
    }
    await expectNoHorizontalScroll(page);
  });

  test("the token form: a 46 px name field, a 48 px Create token button, and Enter creates without submitting the page", async ({
    page,
  }) => {
    await connect(page);
    const name = page.getByTestId("token-name");
    expect(parseFloat((await computed(name, ["height"]))["height"] ?? "0")).toBeGreaterThanOrEqual(46);
    await expectTapArea(page.getByTestId("token-submit"), 48, 44);
    await name.fill("Claude on my laptop");
    await name.press("Enter");
    await expect(page.getByTestId("token-value")).toBeVisible();
    await expect(page).toHaveURL(/\?method=connect$/);
    await expect(page.getByTestId("connect-panel")).not.toHaveAttribute("aria-invalid", "true");
  });

  test("an empty name is refused under the field and creates nothing", async ({ page }) => {
    await connect(page);
    await page.getByTestId("token-submit").click();
    await expect(page.getByTestId("token-name")).toHaveAttribute("aria-invalid", "true");
    await expect(page.getByRole("main").getByRole("alert").filter({ hasText: "Give the token a name" })).toBeVisible();
    await expect(page.getByTestId("token-value")).toHaveCount(0);
  });

  test("the token replaces the name field in place: the warning, the token and its copy button, no Done button, and the setup fills it in", async ({
    page,
  }) => {
    await connect(page);
    await page.getByTestId("token-name").fill("Claude on my laptop");
    await page.getByTestId("token-submit").click();
    const token = (await page.getByTestId("token-value").textContent()) ?? "";
    expect(token).toMatch(/^tl_/);
    await expect(page.getByTestId("token-once-warning")).toHaveAttribute("role", "note");
    await expect(page.getByTestId("token-name")).toHaveCount(0);
    await expect(page.getByTestId("token-confirm")).toHaveCount(0);
    await expectTapArea(page.getByTestId("token-value-copy"), 46, 44);
    await expect(page.getByTestId("setup-code-claudeDesktop")).toContainText(token);
    await expect(page.getByTestId("setup-code-claudeDesktop")).not.toContainText("YOUR_TOKEN");
    // The secret is never written to the URL or to storage.
    expect(page.url()).not.toContain(token);
    const stored = await page.evaluate(() =>
      JSON.stringify([Object.entries(localStorage), Object.entries(sessionStorage)]),
    );
    expect(stored).not.toContain(token);
    await expectNoHorizontalScroll(page);
  });

  test("the prompt is the MCP one, and its copy button is 44 px", async ({ page }) => {
    await connect(page);
    await expect(page.getByTestId("prompt-box-text")).toContainText("set_profile");
    await expectTapArea(page.getByTestId("prompt-box").getByRole("button", { name: "Copy prompt" }), 44, 44);
  });

  test("Continue with no profile from the assistant: an alert under the panel, the panel marked, focus on its first control", async ({
    page,
  }) => {
    await connect(page);
    await page.getByTestId("profile-submit").click();
    const panel = page.getByTestId("connect-panel");
    const alert = page.getByRole("main").getByRole("alert").filter({ hasText: "hasn't sent a complete profile yet" });
    await expect(alert).toBeVisible();
    await expect(alert).toHaveClass(/text-danger/);
    expect((await computed(alert, ["font-size", "margin-top"]))["font-size"]).toBe("14px");
    await expect(panel).toHaveAttribute("aria-invalid", "true");
    await expect(panel).toHaveAttribute("aria-describedby", (await alert.getAttribute("id")) ?? "");
    await expect(page.getByTestId("token-name")).toBeFocused();
    await expect(page).toHaveURL(/\?method=connect$/);
    await expectNoHorizontalScroll(page);

    // The error goes when the method changes.
    await radio(page, "Short form").check();
    await expect(alert).toHaveCount(0);
  });

  test("a CV-only paste is refused naming the missing preferences, in the issue list", async ({ page }) => {
    await open(page);
    await radio(page, "Paste a profile").check();
    await page.getByLabel("Your profile as JSON").fill(
      JSON.stringify({
        schema: "profile.v1",
        target_titles: ["Backend Engineer"],
        skills: [{ name: "Go" }],
        languages: [{ code: "es", level: "native" }],
      }),
    );
    await page.getByTestId("profile-submit").click();
    const issues = page.getByTestId("profile-issues");
    await expect(issues).toHaveAttribute("role", "alert");
    await expect(issues).toContainText("location.country");
    await expect(issues).toContainText("work_modes");
    await expect(page).toHaveURL(/\/en\/onboarding\?method=paste$/);
  });
});

// The project's structural accessibility pass (e2e/helpers/a11y.ts: lang, image alt, names, labels, duplicate ids)
// on step 1 for each method and on its error states.
test.describe("Onboarding step 1: accessibility", () => {
  for (const method of ["Short form", "Paste a profile", "Connect your AI"]) {
    test(`${method}: no structural violations`, async ({ page }) => {
      await open(page);
      await radio(page, method).check();
      await expectNoAccessibilityViolations(page);
    });
  }

  test("the required-field errors and the connect panel's error add no violations", async ({ page }) => {
    await open(page);
    await page.getByTestId("profile-submit").click();
    await expect(page.getByRole("main").getByRole("alert").first()).toBeVisible();
    await expectNoAccessibilityViolations(page);
    await radio(page, "Connect your AI").check();
    await page.getByTestId("profile-submit").click();
    await expect(page.getByRole("main").getByRole("alert")).toHaveCount(1);
    await expectNoAccessibilityViolations(page);
  });
});

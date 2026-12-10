import { expect, type Page, test } from "@playwright/test";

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

// Interactions of docs/design/pages/OnboardingPrefs.dc.html (step 2) on the built page, at 390 and 1440. Reached as
// the blank account (see ../rows/onboarding-prefs.ts).
const open = (page: Page): Promise<void> => openAsBlankAccount(page, "/en/onboarding/preferences");

test.describe("Onboarding step 2: the fields", () => {
  test("country and city take a choice and a text, and keep them", async ({ page }) => {
    await open(page);
    await page.getByLabel("Country you live in").selectOption({ label: "Chile" });
    await page.getByLabel("City (for hybrid and on-site jobs)").fill("Santiago");
    await expect(page.getByLabel("Country you live in")).toHaveValue("CL");
    await expect(page.getByLabel("City (for hybrid and on-site jobs)")).toHaveValue("Santiago");
  });

  test("the two checkbox groups are labelled groups; each box toggles on a click on its text", async ({ page }) => {
    await open(page);
    const modes = page.getByRole("group", { name: "Work modes" });
    const types = page.getByRole("group", { name: "Employment types" });
    await expect(modes.getByRole("checkbox")).toHaveCount(3);
    await expect(types.getByRole("checkbox")).toHaveCount(2);
    await modes.getByText("Remote", { exact: true }).click();
    await expect(modes.getByRole("checkbox", { name: "Remote" })).toBeChecked();
    await types.getByText("Contractor", { exact: true }).click();
    await expect(types.getByRole("checkbox", { name: "Contractor" })).toBeChecked();
    await modes.getByText("Remote", { exact: true }).click();
    await expect(modes.getByRole("checkbox", { name: "Remote" })).not.toBeChecked();
  });

  test("nothing is ticked before the user does it, and no consent is asked on this step", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("checkbox")).toHaveCount(6);
    // "Also show jobs that don't publish a salary" is the one box that starts ticked (absent means on).
    const noSalary = page.getByRole("checkbox", { name: "Also show jobs that don't publish a salary" });
    await expect(noSalary).toBeChecked();
    // The other five (work modes, employment types) start unticked.
    await expect(page.getByRole("checkbox", { checked: true })).toHaveCount(1);
    await expect(page.getByText(/consent|agree|accept/i)).toHaveCount(0);
  });

  test("the salary row: an amount, then currency, period and basis from their lists", async ({ page }) => {
    await open(page);
    await page.getByLabel("Minimum salary").fill("4000");
    await expect(page.getByLabel("Currency").locator("option")).toHaveText([
      "USD",
      "CLP",
      "BRL",
      "MXN",
      "COP",
      "ARS",
      "PEN",
      "UYU",
    ]);
    await expect(page.getByLabel("Period").locator("option")).toHaveText(["Month", "Year", "Hour"]);
    await expect(page.getByLabel("Basis").locator("option")).toHaveText(["Gross", "Net"]);
    await page.getByLabel("Period").selectOption({ label: "Year" });
    await expect(page.getByLabel("Period")).toHaveValue("year");
  });

  test("an amount that is not a number is explained under the field and does not move on", async ({ page }) => {
    await open(page);
    await page.getByLabel("Minimum salary").fill("lots");
    await expect(page.getByText("The amount must be between 0 and 10000000.")).toBeVisible();
    await page.getByTestId("preferences-submit").click();
    await expect(page).toHaveURL(/\/onboarding\/preferences$/);
  });

  test("Continue without a country explains it under the select and does not move on", async ({ page }) => {
    await open(page);
    await page.getByTestId("preferences-submit").click();
    await expect(page.getByText("Choose the country you live in.")).toBeVisible();
    await expect(page.getByLabel("Country you live in")).toHaveAttribute("aria-invalid", "true");
    await expect(page).toHaveURL(/\/onboarding\/preferences$/);
    await page.getByLabel("Country you live in").selectOption("MX");
    await expect(page.getByText("Choose the country you live in.")).toHaveCount(0);
  });

  test("exclusions are tags: added with Enter, removed one at a time", async ({ page }) => {
    await open(page);
    await addTags(page, "Exclude jobs mentioning (optional)", ["PHP", "crypto"]);
    await page.getByRole("button", { name: "Remove PHP" }).click();
    await expect(page.getByRole("button", { name: "Remove PHP" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Remove crypto" })).toBeVisible();
  });
});

test.describe("Onboarding step 2: Back and Continue (no Skip for now since v0-36)", () => {
  test("Back returns to step 1 without saving", async ({ page }) => {
    await open(page);
    await page.getByTestId("preferences-back").click();
    await expect(page).toHaveURL(/\/en\/onboarding(\?edit=1)?$/);
  });

  test("there is no Skip for now", async ({ page }) => {
    await open(page);
    await expect(page.getByTestId("preferences-skip")).toHaveCount(0);
    await expect(page.getByText("Skip for now")).toHaveCount(0);
  });

  test("Continue without a work mode: danger text under the group, aria-invalid on it, no outline, focus on its first box", async ({
    page,
  }) => {
    await open(page);
    await page.getByLabel("Country you live in").selectOption({ label: "Chile" });
    await page.getByTestId("preferences-submit").click();
    const group = page.getByRole("group", { name: "Work modes" });
    const alert = page.getByRole("main").getByRole("alert").filter({ hasText: "Choose at least one work mode." });
    await expect(alert).toBeVisible();
    await expect(alert).toHaveClass(/text-danger/);
    expect((await computed(alert, ["font-size"]))["font-size"]).toBe("13px");
    await expect(group).toHaveAttribute("aria-invalid", "true");
    await expect(group).toHaveAttribute("aria-describedby", (await alert.getAttribute("id")) ?? "");
    expect((await computed(group, ["outline-style", "border-top-style"]))["border-top-style"]).toBe("none");
    await expect(group.getByRole("checkbox").first()).toBeFocused();
    await expect(page).toHaveURL(/\/onboarding\/preferences$/);
    await group.getByRole("checkbox", { name: "Remote" }).check();
    await expect(alert).toHaveCount(0);
    await expect(group).not.toHaveAttribute("aria-invalid", "true");
    await expectNoHorizontalScroll(page);
  });

  test("Continue saves the choices and goes to step 3, whose lead names the country that was chosen", async ({
    page,
  }) => {
    // The account is finished only with the whole required set, so step 1 is filled in first (v0-36).
    await openAsBlankAccount(page, "/en/onboarding");
    await fillRequiredStepOne(page);
    await page.getByTestId("profile-submit").click();
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);
    await page.getByLabel("Country you live in").selectOption({ label: "Chile" });
    await page.getByRole("checkbox", { name: "Remote" }).check();
    await page.getByTestId("preferences-submit").click();
    await expect(page).toHaveURL(/\/en\/onboarding\/list$/);
    await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 3 of 3");
    await expect(page.getByText(/apply to from Chile/)).toBeVisible();
  });
});

test.describe("Onboarding step 2: measured", () => {
  test("every check row is the design's 36 px on a desktop and 44 px on a phone, with a box of 18 px, and its tap area is the whole labelled row", async ({
    page,
  }) => {
    await open(page);
    for (const box of await page.getByRole("checkbox").all()) {
      const row = box.locator("xpath=ancestor::label[1]");
      await expectTapArea(row, isPhone(page) ? 44 : 36, 44);
      expect((await computed(box, ["width", "height"]))["width"]).toBe("18px");
    }
  });

  test("Back and Continue are 12-radius buttons of at least 48 px with a full tap area", async ({ page }) => {
    await open(page);
    for (const id of ["preferences-back", "preferences-submit"]) {
      await expectTapArea(page.getByTestId(id), 48, 44);
      expect((await computed(page.getByTestId(id), ["border-radius"]))["border-radius"]).toBe("12px");
    }
  });

  test("selects are 44 px tall and inputs 46 px, as the design draws them", async ({ page }) => {
    await open(page);
    for (const label of ["Country you live in", "Currency", "Period", "Basis"]) {
      expect((await computed(page.getByLabel(label), ["height", "border-radius"]))["height"]).toBe("44px");
    }
    for (const label of ["City (for hybrid and on-site jobs)", "Minimum salary"]) {
      expect(parseFloat((await computed(page.getByLabel(label), ["height"]))["height"] ?? "0")).toBeGreaterThanOrEqual(
        46,
      );
    }
  });

  test("focus: every control takes keyboard focus and shows a ring", async ({ page }) => {
    await open(page);
    for (const control of [
      page.getByLabel("Country you live in"),
      page.getByLabel("City (for hybrid and on-site jobs)"),
      page.getByRole("checkbox", { name: "Remote" }),
      page.getByLabel("Minimum salary"),
      page.getByLabel("Exclude jobs mentioning (optional)"),
      page.getByTestId("preferences-submit"),
    ]) {
      await expectFocusRing(page, control);
    }
  });

  test("label in name for every control, and no horizontal scroll", async ({ page }) => {
    await open(page);
    await expectLabelInName(page);
    await expectNoHorizontalScroll(page);
  });

  test("the card follows the design's two paddings and the grid's columns", async ({ page }) => {
    await open(page);
    const card = page.getByLabel("Country you live in").locator("xpath=ancestor::section[1]");
    expect((await computed(card, ["padding-left", "border-radius"]))["padding-left"]).toBe(
      isPhone(page) ? "16px" : "24px",
    );
    const country = (await page.getByLabel("Country you live in").boundingBox())?.width ?? 0;
    const city = (await page.getByLabel("City (for hybrid and on-site jobs)").boundingBox())?.width ?? 0;
    expect(Math.abs(country - city), "country and city share one width in both layouts").toBeLessThan(1);
    const salary = page.getByLabel("Minimum salary");
    const currency = page.getByLabel("Currency");
    const sameRow = Math.abs(((await salary.boundingBox())?.y ?? 0) - ((await currency.boundingBox())?.y ?? 0)) < 4;
    expect(sameRow).toBe(!isPhone(page));
  });

  test("the switch between the phone and the desktop layout is at 640 / 641 px", async ({ page }) => {
    await open(page);
    await expectColumnPaddingSwitch(page, ["24px", "40px"]);
    const card = page.getByLabel("Country you live in").locator("xpath=ancestor::section[1]");
    await expectSwitchAt640(
      page,
      async () => (await computed(card, ["padding-left"]))["padding-left"] ?? "",
      "16px",
      "24px",
    );
  });
});

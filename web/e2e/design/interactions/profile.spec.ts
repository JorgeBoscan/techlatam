import { expect, type Page, test } from "@playwright/test";

import { addTags } from "../rows/onboarding";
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

// Interactions of docs/design/pages/Profile.dc.html on the built page, at 390 and 1440. The seeded "user" has a saved
// profile and preferences (Backend Engineer, Mid, 4 years, Go and PostgreSQL, Colombia). The header and footer
// are the shell's (WP02); this file checks the page.
const ROUTE = "/en/profile";
async function open(page: Page, role: "user" | "admin" = "user", keepDraft = false): Promise<void> {
  await page.addInitScript(
    ([value, keep]) => {
      window.localStorage.setItem("tl.e2eRole", value ?? "user");
      if (keep !== "keep") window.sessionStorage.removeItem("tl.profileDraft");
    },
    [role, keepDraft ? "keep" : ""],
  );
  await page.goto(ROUTE);
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("heading", { level: 2, name: "Your profile" })).toBeVisible();
}
const status = (page: Page) => page.getByTestId("profile-status");
const save = (page: Page) => page.getByRole("button", { name: "Save profile" });

// v0-31 (maintainer, approved deviation from Profile.dc.html): onboarding step 1's method tabs replace the three
// source cards, with one card below for the chosen method.
test.describe("Profile: onboarding's method tabs", () => {
  // v0-42 (Profile.dc.html:46): the card is live and its button links to the AI run page; nothing on Profile reads a CV.
  test("Upload CV is a live tab whose card links to the AI run page: no 'Coming soon', no file input", async ({
    page,
  }) => {
    await open(page);
    await expect(page.getByRole("radio", { name: "Upload CV" })).toBeEnabled();
    await expect(page.getByText("Coming soon")).toHaveCount(0);
    await page.getByRole("radio", { name: "Upload CV" }).check();
    await expect(page.getByTestId("profile-upload-link")).toHaveAttribute("href", "/en/ai-run");
    await expect(page.locator("input[type=file]")).toHaveCount(0);
  });

  test("Short form is chosen first; Paste and Connect each swap the card below", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("radio", { name: "Short form" })).toBeChecked();
    await page.getByRole("radio", { name: "Paste a profile" }).check();
    await expect(page.getByTestId("prompt-box")).toBeVisible();
    await expect(page.getByLabel("Target titles", { exact: true })).toHaveCount(0);
    await page.getByRole("radio", { name: "Connect your AI" }).check();
    await expect(page.getByTestId("profile-connect-link")).toBeVisible();
    await expect(page.getByTestId("prompt-box")).toHaveCount(0);
  });

  test("a pasted profile fills the form without saving, and a pasted contact field is refused", async ({ page }) => {
    await open(page);
    await page.getByRole("radio", { name: "Paste a profile" }).check();
    const box = page.getByLabel("Your profile as JSON");
    await box.fill(JSON.stringify({ schema: "profile.v1", email: "a@example.test" }));
    await page.getByRole("button", { name: "Use this profile" }).click();
    await expect(page.getByTestId("profile-issues")).toContainText("cannot be part of a profile");

    await box.fill(
      JSON.stringify({
        schema: "profile.v1",
        target_titles: ["Data Engineer"],
        seniority: "staff",
        skills: [{ name: "SQL" }],
        languages: [{ code: "en", level: "C1" }],
      }),
    );
    await page.getByRole("button", { name: "Use this profile" }).click();
    await expect(page.getByRole("button", { name: "Remove Data Engineer" })).toBeVisible();
    await expect(page.getByRole("radio", { name: "Short form" })).toBeChecked();
    await expect(page.getByLabel("Your profile as JSON")).toHaveCount(0);
    await expect(status(page)).not.toContainText("Saved");
  });
});

test.describe("Profile: the form", () => {
  test("shows what is stored: titles, seniority, years, skills with years and level, languages, preferences", async ({
    page,
  }) => {
    await open(page);
    await expect(page.getByRole("button", { name: "Remove Backend Engineer" })).toBeVisible();
    await expect(page.getByLabel("Seniority", { exact: true })).toHaveValue("mid");
    // The select offers the taxonomy's seven levels, in its order (v0-37).
    await expect(page.getByLabel("Seniority", { exact: true }).locator("option")).toHaveText([
      "Choose a level",
      "Intern",
      "Junior",
      "Mid",
      "Senior",
      "Lead / Staff",
      "Principal",
      "Lead",
    ]);
    await expect(page.getByLabel("Years of experience", { exact: true })).toHaveValue("4");
    await expect(page.getByTestId("profile-skill-row").first()).toContainText("Go");
    await expect(page.getByTestId("profile-skill-row").first()).toContainText("3 years");
    await expect(page.getByLabel("Country you live in", { exact: true })).toHaveValue("CO");
    await expect(page.getByLabel("City (for hybrid and on-site jobs)")).toHaveValue("Bogotá");
  });

  test("a skill is removed by its own Remove button and added through the row '+ Add skill' opens", async ({
    page,
  }) => {
    await open(page);
    const rows = page.getByTestId("profile-skill-row");
    // The form fills in when the profile arrives, after the heading shows: count once the seeded skills are in.
    await expect(page.getByRole("button", { name: "Remove Go" })).toBeVisible();
    const before = await rows.count();
    await page.getByRole("button", { name: "Remove Go" }).click();
    await expect(rows).toHaveCount(before - 1);

    await page.getByRole("button", { name: "+ Add skill" }).click();
    await page.getByLabel("Skill", { exact: true }).fill("Elixir");
    await page.getByLabel("Years", { exact: true }).fill("2");
    await page.getByLabel("Level", { exact: true }).selectOption({ label: "Expert" });
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await expect(rows).toHaveCount(before);
    await expect(rows.last()).toContainText("Elixir");
    await expect(rows.last()).toContainText("2 years");
    await expect(rows.last()).toContainText("Expert");
  });

  test("removing a skill by keyboard leaves focus on the next row's Remove, then on + Add skill", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "Remove Go" }).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("button", { name: "Remove PostgreSQL" })).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.getByTestId("profile-skill-row")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "+ Add skill" })).toBeFocused();
  });

  test("the add row can be closed without adding, and an empty name adds nothing", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("button", { name: "Remove Go" })).toBeVisible();
    const before = await page.getByTestId("profile-skill-row").count();
    await page.getByRole("button", { name: "+ Add skill" }).click();
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await expect(page.getByTestId("profile-skill-row")).toHaveCount(before);
    await page.getByRole("button", { name: "Close" }).click();
    await expect(page.getByLabel("Skill", { exact: true })).toHaveCount(0);
  });

  test("tags: titles, languages and domains add with Enter and remove one by one", async ({ page }) => {
    await open(page);
    await addTags(page, "Target titles", ["Tech Lead"]);
    await addTags(page, "Languages", ["Portuguese (B2)"]);
    await addTags(page, "Domains", ["Healthtech"]);
    await page.getByRole("button", { name: "Remove Tech Lead" }).click();
    await expect(page.getByRole("button", { name: "Remove Tech Lead" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Remove Portuguese (B2)" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Remove Healthtech" })).toBeVisible();
  });

  test("languages are picked from the suggestions with the keyboard; unmatched text is not added", async ({ page }) => {
    await open(page);
    const input = page.getByRole("combobox", { name: "Languages" });
    await input.pressSequentially("portugues");
    await input.press("ArrowDown");
    await input.press("Enter");
    await expect(page.getByRole("button", { name: "Remove Portuguese (C2)" })).toBeVisible();
    // The seeded user already holds English (C1): unmatched text adds no second English tag.
    const english = page.getByRole("button", { name: /Remove English/ });
    await expect(english).toHaveCount(1);
    const before = await english.count();
    await input.pressSequentially("english fluent");
    await input.press("Enter");
    await expect(page.getByText("Pick a language from the list")).toBeVisible();
    await expect(english).toHaveCount(before);
  });

  test("Country offers the same countries as onboarding step 2", async ({ page }) => {
    await open(page, "admin"); // the blank account: step 2 is still open to it
    const profileCountries = await page
      .getByLabel("Country you live in", { exact: true })
      .locator("option")
      .allTextContents();
    await page.goto("/en/onboarding/preferences");
    await expect(page.getByLabel("Country you live in")).toBeVisible();
    const onboardingCountries = await page.getByLabel("Country you live in").locator("option").allTextContents();
    expect(profileCountries).toEqual(onboardingCountries);
    expect(profileCountries.length).toBeGreaterThan(7);
  });

  test("the preferences card edits country, work modes, employment types, salary and exclusions", async ({ page }) => {
    await open(page);
    await page.getByLabel("Country you live in", { exact: true }).selectOption({ label: "Chile" });
    await page.getByRole("group", { name: "Work modes" }).getByText("On-site", { exact: true }).click();
    await page.getByLabel("Minimum salary").fill("5000");
    await page.getByLabel("Period").selectOption({ label: "Year" });
    await addTags(page, "Exclude jobs mentioning (optional)", ["crypto"]);
    await expect(page.getByLabel("Country you live in", { exact: true })).toHaveValue("CL");
    await expect(page.getByRole("checkbox", { name: "On-site" })).toBeChecked();
    await expect(page.getByRole("button", { name: "Remove crypto" })).toBeVisible();
  });
});

test.describe("Profile: Save profile and Cancel", () => {
  // The in-memory stand-in API starts afresh on a page load, so what is stored is proven in the unit tests (through
  // the API client); here the page's own feedback and the form after the save.
  test("Save profile says so in the live region and leaves the form as edited, preferences included", async ({
    page,
  }) => {
    await open(page);
    await expect(status(page)).toHaveAttribute("role", "status");
    await expect(status(page)).toHaveText("");
    await page.getByLabel("Years of experience", { exact: true }).fill("9");
    await page.getByLabel("Country you live in", { exact: true }).selectOption({ label: "Chile" });
    await save(page).click();
    await expect(status(page)).toHaveText("Saved.");
    await expect(page.getByLabel("Years of experience", { exact: true })).toHaveValue("9");
    await expect(page.getByLabel("Country you live in", { exact: true })).toHaveValue("CL");
  });

  test("an unsaved edit survives a reload in this tab, never reaches localStorage, and an old localStorage draft is dropped", async ({
    page,
  }) => {
    await open(page, "user", true);
    await page.getByLabel("Years of experience", { exact: true }).fill("9");
    expect(await page.evaluate(() => window.localStorage.getItem("tl.profileDraft"))).toBeNull();
    expect(await page.evaluate(() => window.sessionStorage.getItem("tl.profileDraft"))).toContain(
      '"yearsExperience":9',
    );

    await page.evaluate(() => {
      window.localStorage.setItem("tl.profileDraft", JSON.stringify({ yearsExperience: 1 }));
    });
    await page.reload();
    await page.waitForLoadState("networkidle");
    await expect(status(page)).toContainText("unsaved changes");
    await expect(page.getByLabel("Years of experience", { exact: true })).toHaveValue("9");
    expect(await page.evaluate(() => window.localStorage.getItem("tl.profileDraft"))).toBeNull();
  });

  test("Cancel puts back what was saved", async ({ page }) => {
    await open(page);
    await page.getByLabel("Years of experience", { exact: true }).fill("9");
    await page.getByRole("button", { name: "Cancel", exact: true }).last().click();
    await expect(page.getByLabel("Years of experience", { exact: true })).toHaveValue("4");
  });

  test("a blank account is told nothing is saved yet, and nothing was invented for it", async ({ page }) => {
    await open(page, "admin");
    await expect(status(page)).toContainText("Nothing saved yet");
    await expect(page.getByTestId("profile-skill-row")).toHaveCount(0);
  });
});

test.describe("Profile: measured", () => {
  test("Save profile, Cancel, the method tabs, + Add skill and each Remove have full tap areas", async ({ page }) => {
    await open(page);
    await expectTapArea(save(page), 48, 44);
    await expectTapArea(page.getByRole("button", { name: "Cancel", exact: true }).last(), 48, 44);
    await expectTapArea(page.getByRole("radio", { name: "Short form" }).locator("xpath=ancestor::label[1]"), 44, 44);
    await expectTapArea(
      page.getByRole("radio", { name: "Paste a profile" }).locator("xpath=ancestor::label[1]"),
      44,
      44,
    );
    await expectTapArea(page.getByRole("button", { name: "+ Add skill" }), 44, 44);
    await expectTapArea(page.getByRole("button", { name: "Remove Go" }), 44, 44);
    await expectTapArea(page.getByRole("button", { name: "Remove Backend Engineer" }), 44, 44);
  });

  test("check rows are 36 px on a desktop and 44 px on a phone, and each box is 18 px", async ({ page }) => {
    await open(page);
    for (const box of await page.getByRole("checkbox").all()) {
      await expectTapArea(box.locator("xpath=ancestor::label[1]"), isPhone(page) ? 44 : 36, 44);
      expect((await computed(box, ["width"]))["width"]).toBe("18px");
    }
  });

  test("the skills grid is the design's: name, years, level, Remove in four columns", async ({ page }) => {
    await open(page);
    const columns = (await computed(page.getByTestId("profile-skill-row").first(), ["grid-template-columns"]))[
      "grid-template-columns"
    ];
    const tracks = (columns ?? "").split(" ");
    if (!isPhone(page)) expect(tracks.slice(1)).toEqual(["88px", "104px", "76px"]);
  });

  // v0-31: at 390 the fixed tracks left the name a few pixels ("P…"). On a phone the other tracks fit their content and
  // the name takes the rest, wrapping instead of cutting.
  test("skill names are never cut: PostgreSQL shows in full, and a long name wraps", async ({ page }) => {
    await open(page);
    const name = page.getByTestId("profile-skill-row").filter({ hasText: "PostgreSQL" }).locator("span").first();
    await expect(name).toHaveText("PostgreSQL");
    expect(await name.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);

    await page.getByRole("button", { name: "+ Add skill" }).click();
    await page.getByLabel("Skill", { exact: true }).fill("Distributed systems observability engineering");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    const long = page
      .getByTestId("profile-skill-row")
      .filter({ hasText: "Distributed systems observability engineering" })
      .locator("span")
      .first();
    expect(await long.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
    await expectNoHorizontalScroll(page);
  });

  test("every control with a visible label has a name that contains it, and focus shows a ring", async ({ page }) => {
    await open(page);
    expect(await expectLabelInName(page)).toBeGreaterThan(0);
    for (const control of [
      page.getByLabel("Years of experience", { exact: true }),
      page.getByRole("button", { name: "Remove Go" }),
      page.getByRole("button", { name: "+ Add skill" }),
      page.getByLabel("Country you live in", { exact: true }),
      page.getByRole("checkbox", { name: "Remote" }),
      save(page),
    ]) {
      await expectFocusRing(page, control);
    }
  });

  test("no horizontal scroll, with the add row open and with the paste method", async ({ page }) => {
    await open(page);
    await page.getByRole("button", { name: "+ Add skill" }).click();
    await expectNoHorizontalScroll(page);
    await page.getByRole("radio", { name: "Paste a profile" }).check();
    await expectNoHorizontalScroll(page);
  });

  test("the title and the cards follow the design's two sizes", async ({ page }) => {
    await open(page);
    expect((await computed(page.getByRole("heading", { level: 1 }), ["font-size"]))["font-size"]).toBe(
      isPhone(page) ? "30px" : "34px",
    );
    const card = page.getByRole("heading", { level: 2, name: "Your profile" }).locator("xpath=ancestor::section[1]");
    const style = await computed(card, ["padding-left", "border-radius"]);
    expect(style["padding-left"]).toBe(isPhone(page) ? "16px" : "24px");
    expect(style["border-radius"]).toBe("18px");
  });

  test("the switch between the phone and the desktop layout is at 640 / 641 px", async ({ page }) => {
    await open(page);
    await expectColumnPaddingSwitch(page, ["24px", "32px"]);
    const card = page.getByRole("heading", { level: 2, name: "Your profile" }).locator("xpath=ancestor::section[1]");
    await expectSwitchAt640(
      page,
      async () => (await computed(card, ["padding-left"]))["padding-left"] ?? "",
      "16px",
      "24px",
    );
    await expectSwitchAt640(
      page,
      async () => (await computed(page.getByRole("heading", { level: 1 }), ["font-size"]))["font-size"] ?? "",
      "30px",
      "34px",
    );
  });
});

import { expect, type Page, test } from "@playwright/test";

import { openAsBlankAccount } from "../rows/onboarding";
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

// Interactions of docs/design/pages/OnboardingList.dc.html (step 3) on the built page, at 390 and 1440. The seeded
// "user" holds a profile and preferences, so the list is the mock's ranked jobs; the blank account that skipped
// step 1 sees the limited-ranking notice.
const ROUTE = "/en/onboarding/list";
const open = async (page: Page): Promise<void> => {
  await page.goto(ROUTE);
  await page.waitForLoadState("networkidle");
  await expect(page.getByTestId("onboarding-jobs")).toBeVisible();
};

test.describe("Onboarding step 3: the list", () => {
  test("shows the first three jobs of the ranked list, each with its source disclosed", async ({ page }) => {
    await open(page);
    const cards = page.getByTestId("onboarding-jobs").getByRole("article");
    await expect(cards).toHaveCount(3);
    for (const card of await cards.all()) {
      const tag = card.getByTestId("source-tag");
      await expect(tag).toHaveCount(1);
      await expect(tag).toBeVisible();
      expect(((await tag.textContent()) ?? "").trim().length).toBeGreaterThan(3);
    }
  });

  test("job text stays text: an adversarial title is shown as typed and runs nothing", async ({ page }) => {
    await open(page);
    await expect(page.getByText("<script>alert('xss')</script>")).toBeVisible();
    await expect(page.locator("main script")).toHaveCount(0);
  });

  test("the lead names the country in the page's language, and the title is the design's", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Your first list is ready");
    await expect(page.getByText(/you can apply to from Colombia/)).toBeVisible();
  });

  test("the assistant card links to Connect your AI", async ({ page }) => {
    await open(page);
    await expect(page.getByRole("heading", { level: 2, name: "Use it from your AI assistant too" })).toBeVisible();
    await page.getByTestId("onboarding-connect-ai").click();
    await expect(page).toHaveURL(/\/en\/connect$/);
  });

  test("Go to Today completes onboarding by landing on Today", async ({ page }) => {
    await open(page);
    await page.getByTestId("onboarding-go-to-today").click();
    await expect(page).toHaveURL(/\/en\/today$/);
  });

  test("Back returns to step 2 for an account that is still setting up", async ({ page }) => {
    await openAsBlankAccount(page, "/en/onboarding");
    await page.getByRole("radio", { name: "Connect your AI" }).check();
    await page.getByTestId("profile-submit").click();
    await page.getByLabel("Country you live in").selectOption("CL");
    await page.getByTestId("preferences-submit").click();
    await expect(page).toHaveURL(/\/en\/onboarding\/list$/);
    await page.getByTestId("onboarding-list-back").click();
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences$/);
  });

  test("an account that skipped step 1 is told the ranking is limited, with a link back to the profile step", async ({
    page,
  }) => {
    await openAsBlankAccount(page, "/en/onboarding");
    await page.getByRole("radio", { name: "Connect your AI" }).check();
    await page.getByTestId("profile-submit").click();
    await page.getByLabel("Country you live in").selectOption("CL");
    await page.getByTestId("preferences-submit").click();
    await expect(page).toHaveURL(/\/en\/onboarding\/list$/);
    const notice = page.getByTestId("onboarding-limited-notice");
    await expect(notice).toBeVisible();
    await notice.getByRole("link").click();
    await expect(page).toHaveURL(/\/en\/onboarding$/);
  });

  test("an account with a profile is not shown the limited-ranking notice", async ({ page }) => {
    await open(page);
    await expect(page.getByTestId("onboarding-limited-notice")).toHaveCount(0);
  });
});

test.describe("Onboarding step 3: measured", () => {
  test("Back, Go to Today and Connect your AI are 12-radius buttons of at least 48 px with a full tap area", async ({
    page,
  }) => {
    await open(page);
    for (const id of ["onboarding-list-back", "onboarding-go-to-today", "onboarding-connect-ai"]) {
      await expectTapArea(page.getByTestId(id), 48, 44);
      expect((await computed(page.getByTestId(id), ["border-radius"]))["border-radius"]).toBe("12px");
    }
  });

  test("the cards: each job card's own links and buttons keep their 44 px tap areas", async ({ page }) => {
    await open(page);
    const first = page.getByTestId("onboarding-jobs").getByRole("article").first();
    await expectTapArea(first.getByRole("link", { name: /^Open posting/ }), 44, 44);
    await expectTapArea(first.getByRole("button", { name: /^Save/ }), 44, 44);
    await expectTapArea(first.getByRole("button", { name: /^Discard/ }), 44, 44);
  });

  test("focus: the buttons take keyboard focus and show a ring", async ({ page }) => {
    await open(page);
    for (const id of ["onboarding-connect-ai", "onboarding-list-back", "onboarding-go-to-today"]) {
      await expectFocusRing(page, page.getByTestId(id));
    }
  });

  test("label in name, and no horizontal scroll with the long-title job in the list", async ({ page }) => {
    await open(page);
    await expectLabelInName(page);
    await expectNoHorizontalScroll(page);
  });

  test("the assistant card follows the design: 18 px heading, row layout on desktop, stacked on the phone", async ({
    page,
  }) => {
    await open(page);
    const heading = page.getByRole("heading", { level: 2, name: "Use it from your AI assistant too" });
    expect((await computed(heading, ["font-size", "font-weight"]))["font-size"]).toBe("18px");
    const card = heading.locator("xpath=ancestor::section[1]");
    const link = (await page.getByTestId("onboarding-connect-ai").boundingBox())?.y ?? 0;
    const title = (await heading.boundingBox())?.y ?? 0;
    // Desktop: the button sits level with the text; phone: it wraps below it.
    expect(link > title + 20, "the button is below the heading").toBe(isPhone(page));
    expect((await computed(card, ["border-radius"]))["border-radius"]).toBe("18px");
  });

  test("the switch between the phone and the desktop layout is at 640 / 641 px", async ({ page }) => {
    await open(page);
    await expectColumnPaddingSwitch(page, ["24px", "40px"]);
    const card = page
      .getByRole("heading", { level: 2, name: "Use it from your AI assistant too" })
      .locator("xpath=ancestor::section[1]");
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

// OnboardingList.dc.html draws Today as the current item, but the maintainer moved onboarding under Profile (v0-29,
// an approved deviation): `aria-current="page"` and a 2 px accent underline in the header (1440), the accent tab on a
// phone (390). Only Profile is current.
test("Profile is the current item in the header and the tab bar", async ({ page }) => {
  await page.goto(ROUTE);
  const phone = isPhone(page);
  const nav = page.getByRole("navigation", { name: phone ? "Primary" : "Main", exact: true });
  const current = nav.locator('[aria-current="page"]');
  await expect(current).toHaveCount(1);
  await expect(current).toHaveText(/^Profile$/);
  if (!phone) {
    const underline = await current.locator("span").evaluate((e) => getComputedStyle(e).borderBottomWidth);
    expect(underline).toBe("2px");
  }
});

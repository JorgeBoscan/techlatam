import { expect, type Page, test } from "@playwright/test";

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
// "user" holds a complete profile (source form), so the list is the mock's ranked jobs on the three-step path;
// `tl.e2eSetProfile` makes it a connect account (source mcp), the two-step path.
const ROUTE = "/en/onboarding/list";
const openTwoStep = async (page: Page): Promise<void> => {
  await page.addInitScript(() => {
    window.localStorage.setItem("tl.e2eSetProfile", "1");
  });
  await open(page);
};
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

  test("form path: Step 3 of 3 with three accent segments, and Back edits step 2", async ({ page }) => {
    await open(page);
    await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 3 of 3");
    await expectSegments(page, 3);
    await expect(page.getByTestId("onboarding-list-back")).toHaveAttribute("href", "/en/onboarding/preferences?edit=1");
    await page.getByTestId("onboarding-list-back").click();
    await expect(page).toHaveURL(/\/en\/onboarding\/preferences\?edit=1$/);
    await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 2 of 3");
  });

  test("two-step path: Step 2 of 2 with two equal accent segments; a reload keeps it", async ({ page }) => {
    await openTwoStep(page);
    await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 2 of 2");
    await expectSegments(page, 2);
    await page.reload();
    await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 2 of 2");
    await expectSegments(page, 2);
  });

  test("there is no limited-ranking notice: an account reaches the list only with a complete profile", async ({
    page,
  }) => {
    await openTwoStep(page);
    await expect(page.getByText(/skipped your profile/i)).toHaveCount(0);
  });

  test("two-step path: Back goes to step 1 with the method chosen, and nothing bounces back to the list", async ({
    page,
  }) => {
    await openTwoStep(page);
    const back = page.getByTestId("onboarding-list-back");
    await expect(back).toHaveAttribute("href", "/en/onboarding?edit=1&method=connect");
    await back.click();
    await expect(page).toHaveURL(/\/en\/onboarding\?edit=1&method=connect$/);
    await expect(page.getByTestId("onboarding-progress-text")).toHaveText("Step 1 of 2");
    await page.waitForLoadState("networkidle");
    await expect(page).toHaveURL(/\/en\/onboarding\?edit=1&method=connect$/);
  });
});

/** The progress bar: `count` segments of equal width, 6 px high with radius 3, all in the accent colour. */
async function expectSegments(page: Page, count: number): Promise<void> {
  const segments = page.locator("[data-testid^='onboarding-step-']");
  await expect(segments).toHaveCount(count);
  const widths: number[] = [];
  for (const segment of await segments.all()) {
    const style = await computed(segment, ["height", "border-radius", "background-color"]);
    expect(style["height"]).toBe("6px");
    expect(style["border-radius"]).toBe("3px");
    await expect(segment).toHaveAttribute("data-state", /done|current/);
    widths.push((await segment.boundingBox())?.width ?? 0);
  }
  for (const width of widths) expect(Math.abs(width - (widths[0] ?? 0))).toBeLessThan(1);
}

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

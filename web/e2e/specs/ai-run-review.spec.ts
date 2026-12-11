// The service review card on the AI run page (F12, AIRun.dc.html:50-55): offered under the results, sent and edited,
// dismissed with "Not now", read-only once locked, and never shown to an admin. The ranking and the review's state come
// from the stand-in API (`tl.e2eAiRun`, `tl.e2eReview`); the measurements and the screenshots are in
// web/e2e/design/rows/ai-run-review.ts.
import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

async function open(page: Page, review: string, role?: "admin"): Promise<void> {
  await page.addInitScript(
    ({ state, who }: { state: string; who: string }) => {
      window.localStorage.setItem("tl.e2eAiRun", "used");
      window.localStorage.setItem("tl.e2eReview", state);
      if (who) window.localStorage.setItem("tl.e2eRole", who);
    },
    { state: review, who: role ?? "" },
  );
  await page.goto("/en/ai-run");
  await expect(page.getByRole("heading", { level: 2, name: "3. Results" })).toBeVisible();
}

const card = (page: Page) => page.getByTestId("ai-run-review");

test("the card is offered under the vote, and a review can be sent and then edited", async ({ page }) => {
  await open(page, "offer");
  await expect(card(page).getByRole("heading", { name: "How is techlatam working for you?" })).toBeVisible();
  await expect(card(page).getByRole("button", { name: "Not now" })).toBeVisible();
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
  // Every star, "Not now" and "Send review" answer a tap in at least 44 px (the star's hit area is its label's box).
  await expectTouchTargets(page, '[data-testid="ai-run-review"] :is(input, button)');

  // Keyboard: a star is picked with the arrow keys of the native radio group, the comment is typed, Send is pressed.
  await card(page).getByLabel("3 stars").focus();
  await page.keyboard.press("ArrowRight");
  await expect(card(page).getByLabel("4 stars")).toBeChecked();
  await card(page)
    .getByLabel(/^Comment/)
    .fill("Useful, thanks.");
  await card(page).getByRole("button", { name: "Send review" }).click();

  await expect(card(page).getByRole("button", { name: "Update review" })).toBeVisible();
  await expect(card(page).getByText("Sent. You can change it this month.")).toBeVisible();
  await expect(card(page).getByRole("button", { name: "Not now" })).toHaveCount(0);

  await card(page).getByLabel("5 stars").check();
  await card(page).getByRole("button", { name: "Update review" }).click();
  await expect(card(page).getByLabel("5 stars")).toBeChecked();
  await expectNoHorizontalPageScroll(page);
});

// A tap on a star's radio or its text selects that star and no other: the five tap areas never overlap, at 390 (two
// wrapped rows) and 1440 (one row). Probed with elementFromPoint at the upper and lower edge of the radio and of the text.
test("every point on a star, radio or text, belongs to that star's own label", async ({ page }) => {
  await open(page, "offer");
  const wrong = await page.evaluate(() => {
    const wrong: string[] = [];
    const radios = document.querySelectorAll<HTMLInputElement>('[data-testid="ai-run-review"] input[type=radio]');
    radios.forEach((radio, index) => {
      radio.scrollIntoView({ block: "center" }); // elementFromPoint only sees the viewport
      const label = radio.closest("label");
      if (!label) {
        wrong.push(`star ${String(index + 1)} has no wrapping label`);
        return;
      }
      const text = document.createRange();
      text.selectNodeContents(label);
      const boxes = [radio.getBoundingClientRect(), [...text.getClientRects()].at(-1)];
      for (const box of boxes) {
        if (!box) continue;
        for (const [name, y] of [
          ["top", box.top + 1],
          ["middle", box.top + box.height / 2],
          ["bottom", box.bottom - 1],
        ] as const) {
          for (const x of [box.left + 1, box.left + box.width / 2, box.right - 1]) {
            const hit = document.elementFromPoint(x, y)?.closest("label");
            if (hit !== label)
              wrong.push(
                `star ${String(index + 1)} ${name} at ${String(Math.round(x))},${String(Math.round(y))} -> ${hit?.textContent ?? "nothing"}`,
              );
          }
        }
      }
    });
    return wrong;
  });
  expect(wrong).toEqual([]);
});

test("Send needs a star", async ({ page }) => {
  await open(page, "offer");
  await card(page).getByRole("button", { name: "Send review" }).click();
  await expect(card(page).getByRole("alert")).toHaveText("Choose a rating from 1 to 5 stars.");
});

test("the comment counter shows from 450 characters", async ({ page }) => {
  await open(page, "offer");
  const box = card(page).getByLabel(/^Comment/);
  await box.fill("a".repeat(449));
  await expect(card(page).getByText(/\/ 500/)).toHaveCount(0);
  await box.fill("a".repeat(455));
  await expect(card(page).getByText("455 / 500")).toBeVisible();
});

test("Not now hides the card and leaves the results and the vote", async ({ page }) => {
  await open(page, "offer");
  await card(page).getByRole("button", { name: "Not now" }).click();
  await expect(card(page)).toHaveCount(0);
  await expect(page.getByTestId("ai-run-vote")).toBeVisible();
});

test("a locked review is read-only and has no button", async ({ page }) => {
  await open(page, "locked");
  await expect(card(page).getByText(/Your review is locked/)).toBeVisible();
  await expect(card(page).getByRole("button")).toHaveCount(0);
  await expect(card(page).getByLabel("4 stars")).toBeChecked();
  await expect(card(page).getByRole("radiogroup", { name: "Your rating" })).toHaveAttribute("aria-readonly", "true");
  await card(page).getByLabel("2 stars").click({ force: true });
  await expect(card(page).getByLabel("4 stars")).toBeChecked();
  await expect(card(page).getByLabel(/^Comment/)).not.toBeEditable();
  await expectNoAccessibilityViolations(page);
  await expectNoHorizontalPageScroll(page);
});

test("an admin sees the results and never the review card", async ({ page }) => {
  await open(page, "offer", "admin");
  await expect(page.getByTestId("ai-run-vote")).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expect(card(page)).toHaveCount(0);
  await expect(page.getByText("How is techlatam working for you?")).toHaveCount(0);
});

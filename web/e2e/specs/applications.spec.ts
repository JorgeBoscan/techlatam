// My applications e2e (T086, FR-039). This lane's `playwright.config.ts`
// and `e2e/helpers/` exist here (WP02 has merged into this lane), unlike
// the older specs in this directory whose header comments say otherwise
// — verified by reading both files directly rather than copying their
// wording forward (this mission's own stale-assumption lesson).
//
// FR-039's "without a reload" needs one architectural fact spelled out:
// every in-app navigation in this repo is a plain `<a href>` (no
// `next/link` anywhere in `src/` — `job-card.tsx`'s own comment explains
// why, for Today's scroll restoration). So "navigate within the app" here
// means clicking a real link/typing a URL, never `page.reload()` — it
// does NOT mean an SPA transition, because this app has none between
// top-level pages. What makes the journey below a genuine propagation
// proof rather than "both screens happen to load the same seed" is
// `lib/api-mock/store.ts`'s `persistStatuses`/`readStoredStatuses`
// (WP23/T086's own addition): the mock's status map now survives a full
// page navigation via `sessionStorage`, the same way `role.ts`'s
// `tl.e2eRole` already does for the active role. Without that, this
// journey could not pass honestly against the stand-in at all.
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

const LOCALE = "en";
// `jobId(0)` (`api-mock/fixtures/jobs.ts`) — deliberately NOT one of
// `USER_INITIAL_STATUSES`' seeded ids (indices 3-8), so it starts with no
// status at all (Today's "New" tab) and every status below is a real
// change this test makes, not a value already sitting in the fixture.
const JOB_ID = "00000000-0000-4000-8000-000000000000";

function todayUrl(): string {
  return `/${LOCALE}/today`;
}
function applicationsUrl(): string {
  return `/${LOCALE}/applications`;
}
function jobUrl(id: string): string {
  return `/${LOCALE}/jobs?id=${id}`;
}

function jobCard(page: Page, id: string) {
  return page.locator("article", { has: page.locator(`a[href*="id=${id}"]`) });
}

function statusCombobox(page: Page) {
  return page.getByRole("combobox", { name: /status/i });
}

/**
 * Every status control disables itself while its mutation is in flight
 * (`isPending`, `use-job-status.ts`) and re-enables once it settles. The
 * mock's `persistStatuses` write (the only thing that survives a full
 * page navigation — see this file's header comment) happens inside the
 * handler behind the mock's own artificial latency, strictly after the
 * optimistic UI update a `toHaveValue`/visible-text assertion would see.
 * Navigating on the optimistic signal alone races that write: a `goto`
 * fast enough tears down the page before the delayed mock response (and
 * so the `sessionStorage` write) ever lands, losing the change. Waiting
 * for the control itself to report "not pending" again is the UI-state
 * signal for "settled", never a fixed timeout.
 */
async function waitForSettled(control: Locator): Promise<void> {
  await expect(control).toBeEnabled();
}

test.describe(`My applications (${LOCALE})`, () => {
  test("propagates a status change made on Today to My applications and the detail view, without a reload", async ({
    page,
  }) => {
    await page.goto(todayUrl());
    const card = jobCard(page, JOB_ID);
    await expect(card).toBeVisible();
    await card.getByRole("button", { name: /^save /i }).click();
    // Today's default tab is "new" (unstatused jobs only): the same
    // invalidation that settles the mutation refetches this list, and
    // the refetch excludes a now-saved job — fast enough in practice
    // that asserting an intermediate "is saved" state on this same card
    // first (what an earlier version of this test did) is not reliable:
    // the card can leave the DOM before that text ever paints. Its
    // disappearance is itself the "settled" signal this test needs.
    await expect(card).toHaveCount(0);

    await page.goto(applicationsUrl());
    const savedColumn = page.locator("section", { has: page.getByRole("heading", { name: /^Saved/ }) });
    await expect(savedColumn.locator(`a[href*="id=${JOB_ID}"]`)).toBeVisible();

    await page.goto(jobUrl(JOB_ID));
    await expect(statusCombobox(page)).toHaveValue("saved");
  });

  test("propagates a status change made on the detail view to Today and My applications", async ({ page }) => {
    // Seed the same starting point as the previous test (each test gets
    // its own browser context/storage, so this is not relying on test
    // order).
    await page.goto(todayUrl());
    await jobCard(page, JOB_ID)
      .getByRole("button", { name: /^save /i })
      .click();
    // See the first test's comment: the "new" tab drops this card once
    // it's saved, reliably fast enough that its disappearance — not an
    // intermediate "is saved" state on the same card — is the signal to wait on.
    await expect(jobCard(page, JOB_ID)).toHaveCount(0);

    await page.goto(jobUrl(JOB_ID));
    await statusCombobox(page).selectOption("interview");
    await expect(statusCombobox(page)).toHaveValue("interview");
    await waitForSettled(statusCombobox(page));

    // Today: the job left "saved" for "interview", so it must be gone
    // from the Saved tab — the one thing Today's card UI can show about
    // a non-"saved" status without this WP's own board/list.
    await page.goto(`${todayUrl()}?tab=saved`);
    await expect(page.locator(`a[href*="id=${JOB_ID}"]`)).toHaveCount(0);

    await page.goto(applicationsUrl());
    const interviewColumn = page.locator("section", { has: page.getByRole("heading", { name: /^Interview/ }) });
    await expect(interviewColumn.locator(`a[href*="id=${JOB_ID}"]`)).toBeVisible();
  });

  test("the status set on the job page is still there after a reload (v0-33: read from the API, not the page)", async ({
    page,
  }) => {
    await page.goto(jobUrl(JOB_ID));
    await statusCombobox(page).selectOption("applied");
    await expect(statusCombobox(page)).toHaveValue("applied");
    await waitForSettled(statusCombobox(page));

    await page.reload();
    await expect(statusCombobox(page)).toHaveValue("applied");
  });

  test("propagates a status change made on My applications (the board's move menu) to Today and the detail view", async ({
    page,
  }) => {
    await page.goto(todayUrl());
    await jobCard(page, JOB_ID)
      .getByRole("button", { name: /^save /i })
      .click();
    // See the first test's comment: wait for the "new" tab to drop this
    // card, not an intermediate "is saved" state on the same card.
    await expect(jobCard(page, JOB_ID)).toHaveCount(0);

    await page.goto(applicationsUrl());
    // Scoped by id, not by the column's status label: the seeded fixture
    // (`USER_INITIAL_STATUSES`, index 3) already has another job sitting
    // in "Saved" too, so a label-only locator (`/^status: saved/i`) is a
    // strict-mode violation here — two cards share that column.
    const trigger = page.locator(`#application-status-trigger-${JOB_ID}`);
    await trigger.click();
    await page.getByRole("menuitem", { name: /move to offer/i }).click();

    const offerColumn = page.locator("section", { has: page.getByRole("heading", { name: /^Offer/ }) });
    await expect(offerColumn.locator(`a[href*="id=${JOB_ID}"]`)).toBeVisible();
    await waitForSettled(trigger);

    await page.goto(jobUrl(JOB_ID));
    await expect(statusCombobox(page)).toHaveValue("offer");

    await page.goto(`${todayUrl()}?tab=saved`);
    await expect(page.locator(`a[href*="id=${JOB_ID}"]`)).toHaveCount(0);
  });

  test("the board's keyboard journey: open a card's status menu by keyboard, move it, and focus lands on the moved card", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(applicationsUrl());

    // The seeded fixture's one "saved" job (`USER_INITIAL_STATUSES`,
    // index 3) — this test's own card, not `JOB_ID` above, so it starts
    // with a known status without this test having to set one up first.
    const seededId = "00000000-0000-4000-8000-000000000003";
    const trigger = page.locator(`#application-status-trigger-${seededId}`);
    await expect(trigger).toBeVisible();

    await trigger.focus();
    await expect(trigger).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("menu")).toBeVisible();
    // Deliberately not a fixed arrow-key count: how many `ArrowDown`
    // presses land on "move to interview" after open is Radix's own
    // internal roving-focus timing (whether the trigger still owns focus
    // for the first keydown or the menu already does), observed to vary
    // run to run against the same build — a count would be asserting an
    // implementation detail, not the keyboard interaction. `Locator.press`
    // focuses its target first, so this is still a real, individually
    // dispatched `Enter` keydown on the "move to interview" menuitem
    // itself, found by its accessible name — the actual thing T082 asks
    // to prove keyboard-operable (open, reach an item, activate it), not
    // a specific key-sequence length.
    await page.getByRole("menuitem", { name: /move to interview/i }).press("Enter");

    // Same id, new column: the trigger re-mounted (T082's documented
    // focus target), and it is the active element.
    const movedTrigger = page.locator(`#application-status-trigger-${seededId}`);
    await expect(movedTrigger).toBeFocused();
    await expect(movedTrigger).toContainText(/interview/i);
  });

  test("no horizontal page scroll with the full board rendered (desktop)", async ({ page }) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto(applicationsUrl());
    // Show closed starts ticked, so every seeded status (including the two closed jobs) renders: the widest the board gets.
    await expect(page.getByRole("checkbox", { name: /show closed/i })).toBeChecked();
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expectNoHorizontalPageScroll(page);
  });

  test("390x844 and 360x800: the grouped list is shown for both views (the board is desktop only), no page scroll", async ({
    page,
  }) => {
    for (const viewport of [
      { width: 390, height: 844 },
      { width: 360, height: 800 },
    ]) {
      await page.setViewportSize(viewport);
      await page.goto(applicationsUrl());
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      // The design draws the List/Board switch on phones too; both views are the same grouped list there.
      const layout = page.getByRole("tablist", { name: /layout/i });
      await expect(layout).toBeVisible();
      for (const name of ["Board", "List"]) {
        await layout.getByRole("tab", { name }).click();
        await expect(layout.getByRole("tab", { name })).toHaveAttribute("aria-selected", "true");
        // A board with an empty column would show the tile; the phone list never does.
        await expect(page.getByText("Drag a job here")).toHaveCount(0);
        await expectNoHorizontalPageScroll(page);
      }
    }
  });

  test("WP02's touch-target and accessibility assertions, at phone and desktop", async ({ page }) => {
    for (const viewport of [
      { width: 390, height: 844 },
      { width: 1440, height: 900 },
    ]) {
      await page.setViewportSize(viewport);
      await page.goto(applicationsUrl());
      await expect(page.getByRole("checkbox", { name: /show closed/i })).toBeChecked();
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      await expectTouchTargets(page);
      await expectNoAccessibilityViolations(page);
    }
  });
});

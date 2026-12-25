// v1-71: the Overview's "Refresh configuration" button, in every state, at phone (390) and desktop (1440) width, light
// and dark. No render draws the control: it sits in the header row after the status chip, is the page secondary button
// and opens the Re-run dialog's frame. The stand-in API answers what `localStorage.tl.e2eRefresh` says
// (src/lib/api-mock/settings-refresh.ts); the screenshots go to `test-results/refresh-config/` for the design check.
import { expect, type Page, test } from "@playwright/test";

import { expectNoHorizontalPageScroll } from "../helpers";

const SCHEMES = ["light", "dark"] as const;
const SHOTS = "test-results/refresh-config";

interface Options {
  readonly outcome?: string;
  readonly paused?: boolean;
  readonly scheme: (typeof SCHEMES)[number];
}

async function open(page: Page, { outcome, paused, scheme }: Options): Promise<void> {
  await page.emulateMedia({ colorScheme: scheme });
  await page.addInitScript(
    ([flag, pause]) => {
      window.localStorage.setItem("tl.e2eRole", "admin");
      if (flag) window.localStorage.setItem("tl.e2eRefresh", flag);
      if (pause) window.sessionStorage.setItem("tl.mockAdminMetrics", "paused");
    },
    [outcome ?? "", paused ? "1" : ""] as const,
  );
  await page.goto("/en/admin");
  await expect(page.getByRole("heading", { level: 1, name: "Overview" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Refresh configuration" })).toBeVisible();
}

/** Opens the dialog and confirms it. */
async function press(page: Page): Promise<void> {
  await page.getByRole("button", { name: "Refresh configuration" }).click();
  await page.getByRole("dialog", { name: "Refresh configuration?" }).getByRole("button", { name: "Refresh" }).click();
}

async function checkAndShoot(page: Page, state: string, scheme: string): Promise<void> {
  await expectNoHorizontalPageScroll(page);
  const width = page.viewportSize()?.width ?? 0;
  await page.screenshot({ path: `${SHOTS}/${state}-${String(width)}-${scheme}.png` });
}

const ERRORS: readonly (readonly [state: string, outcome: string, text: string | RegExp])[] = [
  ["422", "invalid", "The settings files are not valid. The active settings are unchanged."],
  ["502", "unreachable", "The data repository could not be read. The active settings are unchanged."],
  ["504", "timeout", "The refresh took too long. The active settings are unchanged."],
  ["429", "cooldown", "A refresh ran less than a minute ago. Try again in a minute."],
  ["501", "notconfigured", "Settings refresh is not configured on this server."],
  ["no-body", "nobody", /No answer from the server\. The refresh may have gone through/],
];

for (const scheme of SCHEMES) {
  test.describe(`Refresh configuration, ${scheme}`, () => {
    test("idle and confirm: the button follows the chip, the dialog sends nothing until Refresh", async ({ page }) => {
      await open(page, { scheme, outcome: "pending" });
      const button = page.getByRole("button", { name: "Refresh configuration" });
      const chip = page.getByText("Service status: running");
      const [chipBox, buttonBox] = [await chip.boundingBox(), await button.boundingBox()];
      expect(chipBox && buttonBox && buttonBox.x + buttonBox.y >= chipBox.x + chipBox.y).toBe(true);
      await checkAndShoot(page, "idle", scheme);
      await button.click();
      const dialog = page.getByRole("dialog", { name: "Refresh configuration?" });
      await expect(dialog).toBeVisible();
      await checkAndShoot(page, "confirm", scheme);
      // Cancel and Close send nothing: with this flag a request would never answer and the button would read Refreshing.
      await dialog.getByRole("button", { name: "Cancel" }).click();
      await button.click();
      await page.getByRole("dialog").getByRole("button", { name: "Close" }).click();
      await page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
      await expect(button).toHaveText("Refresh configuration"); // never "Refreshing…": nothing was sent
      await expect(page.getByRole("main").getByRole("alert")).toHaveCount(0);
      await expect(page.getByRole("main").getByRole("status")).toHaveCount(0);
    });

    test("pending: the button says so and ignores a second press", async ({ page }) => {
      await open(page, { scheme, outcome: "pending" });
      await press(page);
      const busy = page.getByRole("button", { name: "Refreshing…" });
      await expect(busy).toHaveAttribute("aria-disabled", "true");
      await busy.evaluate((el: HTMLElement) => {
        el.click(); // aria-disabled, not natively disabled: the press is ignored in code
      });
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await checkAndShoot(page, "pending", scheme);
    });

    for (const [state, outcome, line] of [
      ["activated", "activated", "Settings activated: 3f9c2b1, 14 files. Takes effect within a minute."],
      ["unchanged", "unchanged", "Already active: 3f9c2b1, 14 files."],
    ] as const) {
      test(`${state}: the status line names the short commit and the file count`, async ({ page }) => {
        await open(page, { scheme, outcome });
        await press(page);
        await expect(page.getByRole("main").getByRole("status").filter({ hasText: line })).toBeVisible();
        await checkAndShoot(page, state, scheme);
      });
    }

    for (const [state, outcome, text] of ERRORS) {
      test(`${state}: says what happened, inline`, async ({ page }) => {
        await open(page, { scheme, outcome });
        await press(page);
        const alert = page.getByRole("main").getByRole("alert");
        await expect(alert).toContainText(text);
        if (state === "422") await expect(alert.getByRole("listitem")).toHaveCount(3);
        await checkAndShoot(page, state, scheme);
      });
    }

    test("403 second factor: the second-factor gate takes over", async ({ page }) => {
      await open(page, { scheme, outcome: "factor" });
      await press(page);
      await expect(page.getByRole("heading", { level: 1, name: "Enter your code" })).toBeVisible();
      await expect(page.getByRole("button", { name: "Refresh configuration" })).toHaveCount(0);
      await checkAndShoot(page, "403-gate", scheme);
    });

    test("paused by configuration: the refresh stays on the Overview and clears the pause notice", async ({ page }) => {
      await open(page, { scheme, paused: true });
      const notice = page.getByTestId("pause-cause");
      await expect(notice).toContainText("Refresh configuration clears it once the data repository says paused: false");
      await expect(page.getByText("Service status: paused")).toBeVisible();
      await checkAndShoot(page, "paused", scheme);
      await press(page);
      await expect(page.getByRole("main").getByRole("status").filter({ hasText: "Settings activated" })).toBeVisible();
      await expect(notice).toHaveCount(0);
      await expect(page.getByText("Service status: running")).toBeVisible();
      expect(new URL(page.url()).pathname).toMatch(/^\/en\/admin\/?$/); // never sent to /maintenance
      await checkAndShoot(page, "paused-cleared", scheme);
    });
  });
}

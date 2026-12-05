import { expect, type Page } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";
import { skipWhen } from "../lib/skip";

// docs/design/pages/Today.dc.html: the three tabs (vNew is the default), the account menu (desktop) and the phone
// Filters dialog (the render draws only its button, so the dialog is built from the design system).
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

async function showTab(page: Page, name: string): Promise<void> {
  await page.getByRole("tab", { name }).click();
  await expect(page.getByRole("tab", { name })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("article").first()).toBeVisible();
}

const row: ScreenRow = {
  screen: "today",
  design: "Today.dc.html",
  checklist: "Today.md",
  reference: "Today.png",
  route: "/en/today",
  states: [
    { name: "default" },
    {
      // Every job but one carries a status, so the summary line reads "1 new job for you" and the New tab "New (1)".
      name: "oneNew",
      prepare: async (page: Page): Promise<void> => {
        await page.evaluate(() => {
          const ids = Array.from({ length: 45 }, (_, i) => `00000000-0000-4000-8000-${String(i).padStart(12, "0")}`);
          window.sessionStorage.setItem(
            "tl.mockStatuses.user",
            JSON.stringify(ids.filter((id) => !id.endsWith("0012")).map((id) => [id, "rejected"])),
          );
        });
        await page.reload();
        await expect(page.getByRole("article")).toHaveCount(1);
      },
    },
    { name: "vSaved", prepare: (page: Page): Promise<void> => showTab(page, "Saved") },
    // The phone tab is labelled "All", the desktop one "All matches" (Today.dc.html).
    { name: "vAll", prepare: (page: Page): Promise<void> => showTab(page, isPhone(page) ? "All" : "All matches") },
    {
      name: "acctOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(isPhone(page), "the account menu is the desktop header's; the phone has the menu drawer");
        await page.getByRole("button", { name: "Account" }).click();
        await expect(page.getByRole("menu")).toBeVisible();
      },
    },
    {
      name: "filtersOpen",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(!isPhone(page), "the filters are an aside on desktop; the dialog is the phone's");
        await page.getByRole("button", { name: "Filters" }).click();
        await expect(page.getByRole("dialog")).toBeVisible();
      },
    },
    {
      // The dialog is taller than the phone's 844 px: the same dialog scrolled to its end, to show the last fieldsets,
      // "Reset filters" and the "Show results" button that the top capture cuts off.
      name: "filtersOpenBottom",
      prepare: async (page: Page): Promise<void> => {
        skipWhen(!isPhone(page), "the filters are an aside on desktop; the dialog is the phone's");
        await page.getByRole("button", { name: "Filters" }).click();
        const dialog = page.getByRole("dialog");
        await expect(dialog).toBeVisible();
        await dialog.evaluate((root) => {
          for (const el of [root, ...root.querySelectorAll("*")]) el.scrollTop = el.scrollHeight;
        });
        await expect(dialog.getByRole("button", { name: "Show results" })).toBeInViewport();
      },
    },
    {
      // Scrolling to the end starts the next page; the mock's 10 ms latency is held open so the skeleton card and
      // "Loading more jobs…" stay on screen long enough to be captured.
      name: "loadingMore",
      prepare: async (page: Page): Promise<void> => {
        // Scroll restoration reloads the pages seen last time (the light capture's), and leaving a page saves its position again; forget it at load, or the list is
        // already complete and nothing is left to load.
        await page.addInitScript(() => {
          window.sessionStorage.removeItem("techlatam:today-scroll-v1");
        });
        await page.reload();
        await page.waitForLoadState("networkidle");
        await page.evaluate(() => {
          const real = window.setTimeout.bind(window);
          window.setTimeout = ((handler: TimerHandler, ms?: number, ...args: unknown[]) =>
            ms === 10 ? 0 : real(handler, ms, ...args)) as typeof window.setTimeout;
        });
        const loading = page.getByRole("status").filter({ hasText: "Loading more jobs" });
        await expect(async () => {
          await page.mouse.wheel(0, 3000);
          await expect(loading).toBeVisible({ timeout: 500 });
        }).toPass({ timeout: 10_000 });
      },
    },
  ],
};

export default row;

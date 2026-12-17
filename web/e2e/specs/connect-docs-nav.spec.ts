// v1-29 FR-004: a docs deep link (`/en/connect#limits`) never highlights "Quick start" first and moves after hydration.
// A MutationObserver started before the page's scripts watches the docs nav from the first parsed node: it records every
// moment "Quick start" carries `aria-current`, in the static page, while the session loads and once the page is settled.
import { expect, test } from "@playwright/test";

interface Watch {
  __quickStartCurrent: number;
  __docsNavSeen: boolean;
}

test("/en/connect#limits: Quick start is never current, Limits is once the hash is read", async ({ page }) => {
  await page.addInitScript(() => {
    const w = window as unknown as Watch;
    w.__quickStartCurrent = 0;
    w.__docsNavSeen = false;
    const check = (): void => {
      const links = document.querySelectorAll('nav[aria-label="On this page"] a');
      if (links.length > 0) w.__docsNavSeen = true;
      for (const link of links) {
        if (link.textContent.trim() === "Quick start" && link.getAttribute("aria-current") !== null) {
          w.__quickStartCurrent += 1;
        }
      }
    };
    new MutationObserver(check).observe(document, { subtree: true, childList: true, attributes: true });
  });
  await page.goto("/en/connect#limits", { waitUntil: "domcontentloaded" });
  const nav = page.getByRole("navigation", { name: "On this page" });
  await expect(nav.getByRole("link", { name: "Limits" })).toHaveAttribute("aria-current", "location");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(nav.getByRole("link", { name: "Quick start" })).not.toHaveAttribute("aria-current", /.*/);
  const seen = await page.evaluate(() => {
    const w = window as unknown as Watch;
    return { quick: w.__quickStartCurrent, nav: w.__docsNavSeen };
  });
  expect(seen.nav, "the docs nav was watched").toBe(true);
  expect(seen.quick, "times Quick start was marked current").toBe(0);
});

test("/en/connect with no hash: Quick start is current once the hash is read", async ({ page }) => {
  await page.goto("/en/connect");
  const nav = page.getByRole("navigation", { name: "On this page" });
  await expect(nav.getByRole("link", { name: "Quick start" })).toHaveAttribute("aria-current", "location");
});

// v1-32 FR-001: the account menu button's accessible name is "<initial> — <Account menu>" from the first paint, before
// any app script has run, the same as after hydration; with no initial it is the purpose alone. The name is read from
// Chromium's own accessibility tree (CDP), which includes the avatar letter drawn by `::before` (theme-init.js sets
// `--tl-initial`), and again through Playwright's role query. The app's scripts are held back; theme-init.js still runs.
import type { Page } from "@playwright/test";
import { expect, test } from "@playwright/test";

import en from "../../src/locales/en/nav.json" with { type: "json" };
import es from "../../src/locales/es/nav.json" with { type: "json" };
import pt from "../../src/locales/pt/nav.json" with { type: "json" };
import { skipWhen } from "../design/lib/skip";

const LOCALES = ["en", "es", "pt"] as const;
const NAV = new Map<(typeof LOCALES)[number], string>([
  ["en", en.account.menuLabel],
  ["es", es.account.menuLabel],
  ["pt", pt.account.menuLabel],
]);
const HINT = JSON.stringify({ signedIn: true, initial: "U", role: "user" });
const BUTTON = 'header.tl-when-in button[aria-haspopup="menu"]';

/** The purpose half of the name, from the locale file (never a hardcoded string). */
function menuLabel(locale: (typeof LOCALES)[number]): string {
  return NAV.get(locale) ?? "";
}

/** The name Chromium's accessibility tree gives the account button. */
async function chromiumName(page: Page): Promise<string | undefined> {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("DOM.enable");
  await cdp.send("Accessibility.enable");
  const { root } = await cdp.send("DOM.getDocument");
  const { nodeId } = await cdp.send("DOM.querySelector", { nodeId: root.nodeId, selector: BUTTON });
  const { nodes } = await cdp.send("Accessibility.getPartialAXTree", { nodeId, fetchRelatives: false });
  return nodes.at(0)?.name?.value as string | undefined;
}

/** Opens `/<locale>/sources` signed in with the app's scripts held back; returns the function that lets them go. */
async function openHeld(page: Page, locale: (typeof LOCALES)[number], stored: [string, string][]): Promise<() => void> {
  await page.addInitScript((items: [string, string][]) => {
    for (const [key, value] of items) window.localStorage.setItem(key, value);
  }, stored);
  let release = (): void => undefined;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route(/\/_next\/static\/chunks\/.*\.js/, async (route) => {
    await gate;
    await route.continue();
  });
  await page.goto(`/${locale}/sources`, { waitUntil: "commit" });
  await page.locator(BUTTON).waitFor({ state: "attached" });
  return release;
}

for (const locale of LOCALES) {
  test(`${locale}: the account button is named "<initial> — ${menuLabel(locale)}" before and after hydration`, async ({
    page,
  }, info) => {
    skipWhen(info.project.name === "phone", "the account button is desktop only: the phone has the menu drawer");
    const label = menuLabel(locale);
    const release = await openHeld(page, locale, [
      ["techlatam.refresh_token", "e2e-refresh-token"],
      ["techlatam.session_hint", HINT],
    ]);
    // Before hydration: the letter is CSS-drawn, the app has not run.
    await expect(page.locator(`${BUTTON} .tl-avatar-initial`)).toBeEmpty();
    expect(await chromiumName(page)).toBe(`U — ${label}`);
    await expect(page.getByRole("button", { name: `U — ${label}` })).toHaveCount(1);

    release();
    await page.waitForLoadState("networkidle");
    // After hydration: React has drawn the letter itself.
    const letter = (await page.locator(`${BUTTON} .tl-avatar-initial`).textContent()) ?? "";
    expect(letter).not.toBe("");
    expect(await chromiumName(page)).toBe(`${letter} — ${label}`);
    await expect(page.getByRole("button", { name: `${letter} — ${label}` })).toHaveCount(1);
  });

  test(`${locale}: with no initial the account button is named "${menuLabel(locale)}" alone`, async ({
    page,
  }, info) => {
    skipWhen(info.project.name === "phone", "the account button is desktop only: the phone has the menu drawer");
    const release = await openHeld(page, locale, [["techlatam.refresh_token", "e2e-refresh-token"]]);
    await expect(page.locator(`${BUTTON} .tl-avatar-initial`)).toBeEmpty();
    expect(await chromiumName(page)).toBe(menuLabel(locale));
    release();
  });
}

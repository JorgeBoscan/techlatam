import { expect, type Locator, type Page, test } from "@playwright/test";

import { lowContrast } from "../lib/contrast";
import { skipWhen } from "../lib/skip";

// Interactions and measurements of docs/design/pages/Privacy.dc.html on the built page (`/en/privacy-center`), at 390
// and 1440. The design's own controls: the three consent switches (AI run, CV tailoring and CV statistics), the
// contact-detail fields and buttons, Download, Pause (v1-39), the consent-history table, Delete my account and the
// privacy address. The delete confirmation is not in the design: it is built from the dialog primitive. The card's
// paused state, the paused banner and Resume are built from the design system (no render draws them).
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

async function openPrivacy(page: Page): Promise<void> {
  await page.goto("/en/privacy-center");
  await expect(page.getByRole("heading", { level: 1, name: "Privacy center" })).toBeVisible();
  await expect(page.getByRole("switch", { name: "Monthly AI run" })).toBeVisible();
  await expect(page.getByRole("cell", { name: "Granted", exact: true })).toBeVisible();
}

async function css(target: Locator, ...props: string[]): Promise<Record<string, string>> {
  return target.evaluate((el, names) => {
    const style = getComputedStyle(el);
    return Object.fromEntries(names.map((name) => [name, style.getPropertyValue(name)]));
  }, props);
}

/** The box height with the line height the design draws (`normal`), so the check does not depend on the site's 1.5. */
async function heightAtNormalLeading(target: Locator): Promise<number> {
  return target.evaluate((el) => {
    const node = el as HTMLElement;
    const before = node.style.lineHeight;
    node.style.lineHeight = "normal";
    const height = node.getBoundingClientRect().height;
    node.style.lineHeight = before;
    return height;
  });
}

const section = (page: Page, heading: string): Locator =>
  page.locator("main section", { has: page.getByRole("heading", { level: 2, name: heading, exact: true }) });

test.describe("Delete my account", () => {
  async function openDialog(page: Page): Promise<{ trigger: Locator; dialog: Locator }> {
    await openPrivacy(page);
    const trigger = page.getByRole("button", { name: "Delete my account" });
    await trigger.click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    return { trigger, dialog };
  }

  test("opens a confirmation with the typing field focused; the red button is not armed", async ({ page }) => {
    const { dialog } = await openDialog(page);
    await expect(dialog.getByRole("heading", { name: "Delete your account?" })).toBeVisible();
    await expect(dialog.getByLabel("Type DELETE to confirm")).toBeFocused();
    await expect(page.getByTestId("delete-account-confirm")).toHaveAttribute("aria-disabled", "true");
  });

  test("Cancel keeps the account and returns focus to the button that opened it", async ({ page }) => {
    const { trigger, dialog } = await openDialog(page);
    await dialog.getByLabel("Type DELETE to confirm").fill("DELETE");
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();
    await expect(page).toHaveURL(/\/en\/privacy-center$/);
    await expect(page.getByRole("heading", { level: 1, name: "Privacy center" })).toBeVisible();
    // Opened again, the typed word is gone.
    await trigger.click();
    await expect(page.getByLabel("Type DELETE to confirm")).toHaveValue("");
  });

  test("Escape and the close button also keep the account and return focus", async ({ page }) => {
    const { trigger, dialog } = await openDialog(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();
    await trigger.click();
    await dialog.getByRole("button", { name: "Close" }).click();
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();
    await expect(page).toHaveURL(/\/en\/privacy-center$/);
  });

  test("a click on the scrim cancels too (desktop; the phone dialog fills the screen)", async ({ page }) => {
    skipWhen(isPhone(page), "on a phone the dialog fills the screen: there is no scrim to click");
    const { trigger, dialog } = await openDialog(page);
    // Radix arms its outside-click listener a tick after the dialog mounts; keep clicking until it is.
    await expect(async () => {
      await page.mouse.click(8, 400);
      await expect(dialog).toBeHidden({ timeout: 500 });
    }).toPass();
    await expect(trigger).toBeFocused();
  });

  test("Tab never leaves the dialog", async ({ page }) => {
    const { dialog } = await openDialog(page);
    for (let i = 0; i < 8; i++) {
      await page.keyboard.press("Tab");
      expect(await dialog.evaluate((el) => el.contains(document.activeElement))).toBe(true);
    }
  });

  test("typing the exact word arms the button; clicking it signs out and lands on the farewell page", async ({
    page,
  }) => {
    const { dialog } = await openDialog(page);
    const confirm = page.getByTestId("delete-account-confirm");
    await dialog.getByLabel("Type DELETE to confirm").fill("delete");
    await expect(confirm).toHaveAttribute("aria-disabled", "true");
    await confirm.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(/\/en\/privacy-center$/);
    await dialog.getByLabel("Type DELETE to confirm").fill("DELETE");
    await expect(confirm).toHaveAttribute("aria-disabled", "false");
    await confirm.click();
    await expect(page).toHaveURL(/\/en\/account-deleted$/);
    await expect(page.getByRole("heading", { level: 1, name: "Your account is being deleted" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Back to techlatam" })).toHaveAttribute("href", "/en");
  });

  test("the dialog is the design's: 480 px panel at 72 px, or the full-screen phone surface; buttons 48 px, radius 12", async ({
    page,
  }) => {
    const { dialog } = await openDialog(page);
    const box = await dialog.boundingBox();
    if (isPhone(page)) {
      expect(box).toMatchObject({ x: 0, y: 0, width: 390, height: 844 });
      expect(await css(dialog, "border-top-left-radius", "padding-top")).toEqual({
        "border-top-left-radius": "0px",
        "padding-top": "16px",
      });
    } else {
      expect(box?.y).toBe(72);
      expect(box?.width).toBe(480);
      expect(await css(dialog, "border-top-left-radius", "padding-top")).toEqual({
        "border-top-left-radius": "18px",
        "padding-top": "28px",
      });
    }
    for (const name of ["Cancel", "Delete my account"]) {
      const button = dialog.getByRole("button", { name });
      expect(await heightAtNormalLeading(button)).toBe(48);
      expect(await css(button, "border-top-left-radius", "font-size", "font-weight")).toEqual({
        "border-top-left-radius": "12px",
        "font-size": "15px",
        "font-weight": "600",
      });
    }
    expect((await dialog.getByRole("button", { name: "Close" }).boundingBox())?.height).toBe(44);
  });
});

test.describe("Consents and Consent history", () => {
  test("turning the AI run consent off and on updates its history row without a reload", async ({ page }) => {
    await openPrivacy(page);
    const toggle = page.getByRole("switch", { name: "Monthly AI run" });
    const aiRun = page.getByRole("row", { name: /^Monthly AI run \(CV reading\)/ });
    await expect(aiRun.getByRole("cell").nth(1)).toHaveText("Granted");
    await toggle.click();
    await expect(toggle).not.toBeChecked();
    await expect(aiRun.getByRole("cell").nth(1)).toHaveText("Withdrawn");
    await toggle.click();
    await expect(toggle).toBeChecked();
    await expect(aiRun.getByRole("cell").nth(1)).toHaveText("Granted");
  });

  test("an account that never consented reads Not granted, with two dashes, on all three purposes", async ({
    page,
  }) => {
    await page.addInitScript(() => {
      window.localStorage.setItem("tl.e2eAiRun", "fresh");
    });
    await page.goto("/en/privacy-center");
    const rows = page.getByRole("row");
    await expect(rows).toHaveCount(4);
    for (const [i, purpose] of ["Monthly AI run (CV reading)", "CV tailoring", "CV statistics"].entries()) {
      await expect(rows.nth(i + 1).getByRole("cell")).toHaveText([purpose, "Not granted", "—", "—"]);
    }
  });

  test("when the history can't be read the card says so and Try again reads it again; no status shows meanwhile", async ({
    page,
  }) => {
    await page.addInitScript(() => {
      window.localStorage.setItem("tl.e2eConsentsFail", "1");
    });
    await page.goto("/en/privacy-center");
    const card = section(page, "Consent history");
    // The query client retries a failed read three times (1, 2, 4 s) before the card gives up.
    await expect(card.getByRole("alert")).toContainText("We couldn’t load your consent history.", { timeout: 15_000 });
    await expect(card.getByRole("cell")).toHaveCount(0);
    await page.evaluate(() => {
      window.localStorage.removeItem("tl.e2eConsentsFail");
    });
    await card.getByRole("button", { name: "Try again" }).click();
    await expect(card.getByRole("cell", { name: "Granted", exact: true })).toBeVisible();
  });

  test("the table is the design's: 14 px, 8/12 header cells, 10/12 body cells, a line under each, muted version", async ({
    page,
  }) => {
    await openPrivacy(page);
    const card = section(page, "Consent history");
    expect(await css(card.getByRole("table"), "font-size", "border-collapse", "width")).toMatchObject({
      "font-size": "14px",
      "border-collapse": "collapse",
    });
    const wrapper = card.locator("div.overflow-x-auto");
    expect((await css(wrapper, "overflow-x"))["overflow-x"]).toBe("auto");
    const head = card.getByRole("columnheader").first();
    expect(await css(head, "padding", "border-bottom-width", "text-align")).toEqual({
      padding: "8px 12px",
      "border-bottom-width": "1px",
      "text-align": "left",
    });
    const cell = card.getByRole("cell").first();
    expect(await css(cell, "padding", "border-bottom-width")).toEqual({
      padding: "10px 12px",
      "border-bottom-width": "1px",
    });
    const muted = await page.evaluate(() => {
      const color = (el: Element | null): string => (el ? getComputedStyle(el).color : "");
      const cells = document.querySelectorAll("main tbody tr:first-child td");
      return {
        version: color(cells[3] ?? null),
        status: color(cells[1] ?? null),
        head: color(document.querySelector("th")),
      };
    });
    expect(muted.version).toBe(muted.head);
    expect(muted.version).not.toBe(muted.status);
  });
});

test.describe("CV tailoring consent", () => {
  test("the switch starts off, and turning it on and off updates its history row without a reload", async ({
    page,
  }) => {
    await openPrivacy(page);
    const toggle = page.getByRole("switch", { name: "CV tailoring" });
    const row = page.getByRole("row", { name: /^CV tailoring/ });
    await expect(toggle).not.toBeChecked();
    await expect(row.getByRole("cell").nth(1)).toHaveText("Not granted");
    await toggle.click();
    await expect(toggle).toBeChecked();
    await expect(row.getByRole("cell").nth(1)).toHaveText("Granted");
    await toggle.click();
    await expect(toggle).not.toBeChecked();
    await expect(row.getByRole("cell").nth(1)).toHaveText("Withdrawn");
  });
});

test.describe("CV statistics consent", () => {
  const SENTENCE =
    "Use your CV content and results, without personal details, for group statistics (groups of 20 or more). Off by default.";

  test("the switch starts off, and turning it on and off updates its history row without a reload", async ({
    page,
  }) => {
    await openPrivacy(page);
    const toggle = page.getByRole("switch", { name: "CV statistics" });
    const row = page.getByRole("row", { name: /^CV statistics/ });
    await expect(toggle).not.toBeChecked();
    await expect(row.getByRole("cell").nth(1)).toHaveText("Not granted");
    await toggle.click();
    await expect(toggle).toBeChecked();
    await expect(row.getByRole("cell").nth(1)).toHaveText("Granted");
    await expect(row.getByRole("cell").nth(3)).toHaveText("cv-statistics-2026-12");
    await toggle.click();
    await expect(toggle).not.toBeChecked();
    await expect(row.getByRole("cell").nth(1)).toHaveText("Withdrawn");
  });

  test("the row is the drawn t3: third, label 15 / 600, sentence 13 / 1.6, 16 px above and below, a rule, a 40 x 22 switch", async ({
    page,
  }) => {
    await openPrivacy(page);
    const consents = section(page, "Consents");
    const names = await consents
      .getByRole("switch")
      .evaluateAll((els) => els.map((el) => el.getAttribute("aria-label")));
    expect(names).toEqual(["Monthly AI run", "CV tailoring", "CV statistics"]);
    const toggle = consents.getByRole("switch", { name: "CV statistics" });
    const row = consents.locator("div.border-b").nth(2);
    expect(await css(row, "border-bottom-width", "border-bottom-style")).toEqual({
      "border-bottom-width": "1px",
      "border-bottom-style": "solid",
    });
    const label = consents.locator('label[for="consent-cv-statistics"]');
    expect(await css(label, "padding-top", "padding-bottom", "justify-content", "column-gap")).toEqual({
      "padding-top": "16px",
      "padding-bottom": "16px",
      "justify-content": "space-between",
      "column-gap": "16px",
    });
    // `align-items: flex-start`: the switch sits at the top of the row, level with the label's first line.
    const top = await label.getByText("CV statistics", { exact: true }).boundingBox();
    expect(Math.abs((await toggle.boundingBox())?.y ?? 99) - (top?.y ?? 0)).toBeLessThanOrEqual(2);
    expect(await css(label.getByText("CV statistics", { exact: true }), "font-size", "font-weight")).toEqual({
      "font-size": "15px",
      "font-weight": "600",
    });
    const sentence = label.getByText(SENTENCE);
    await expect(sentence).toBeVisible();
    expect(await css(sentence, "font-size")).toEqual({ "font-size": "13px" });
    const box = await toggle.boundingBox();
    expect(box?.width).toBe(40);
    expect(box?.height).toBe(22);
    // The label is the switch's: its sentence is a click target, and the switch takes focus by keyboard.
    await sentence.click();
    await expect(toggle).toBeChecked();
    // A change is ignored while the request runs (aria-disabled): wait for it to settle before the keyboard.
    await expect(toggle).not.toHaveAttribute("aria-disabled", "true");
    await toggle.focus();
    await page.keyboard.press("Space");
    await expect(toggle).not.toBeChecked();
  });

  test("the hit area is 44 px high (the drawn 22 px switch plus its touch target)", async ({ page }) => {
    await openPrivacy(page);
    const hit = await page
      .getByRole("switch", { name: "CV statistics" })
      .evaluate((el) => el.closest("label")?.getBoundingClientRect().height ?? 0);
    expect(hit).toBeGreaterThanOrEqual(44);
  });
});

test.describe("Contact details on this device", () => {
  const typed = {
    Name: "Ana Sample Quispe",
    Email: "ana.quispe@example.com",
    Phone: "+51 999 888 777",
    City: "Arequipa",
    "Profile links": "https://github.com/anaquispe, https://example.com/in/anaquispe",
  };

  async function fill(page: Page): Promise<void> {
    for (const [label, value] of Object.entries(typed)) await page.getByRole("textbox", { name: label }).fill(value);
  }

  test("typed values are saved on this device, survive a reload and are forgotten on request", async ({ page }) => {
    await openPrivacy(page);
    await fill(page);
    await page.getByRole("button", { name: "Save on this device" }).click();
    await expect(page.getByRole("status").filter({ hasText: "saved on this device" })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("textbox", { name: "Name" })).toHaveValue(typed.Name);
    await expect(page.getByRole("textbox", { name: "Email" })).toHaveValue(typed.Email);
    await expect(page.getByRole("textbox", { name: "Phone" })).toHaveValue(typed.Phone);
    await expect(page.getByRole("textbox", { name: "Profile links" })).toHaveValue(
      "https://github.com/anaquispe https://example.com/in/anaquispe",
    );
    await page.getByRole("button", { name: "Forget on this device" }).click();
    await expect(page.getByRole("textbox", { name: "Name" })).toHaveValue("");
    await page.reload();
    await expect(page.getByRole("button", { name: "Save on this device" })).toBeVisible();
    await expect(page.getByRole("textbox", { name: "Name" })).toHaveValue("");
    await expect(page.getByRole("textbox", { name: "Profile links" })).toHaveValue("");
  });

  test("no request carries a typed value: not in a URL, a header or a body", async ({ page }) => {
    const seen: string[] = [];
    page.on("request", (request) => {
      seen.push(
        `${request.method()} ${request.url()}\n${JSON.stringify(request.headers())}\n${request.postData() ?? ""}`,
      );
    });
    await openPrivacy(page);
    await fill(page);
    await page.getByRole("button", { name: "Save on this device" }).click();
    await expect(page.getByRole("status").filter({ hasText: "saved on this device" })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("textbox", { name: "Name" })).toHaveValue(typed.Name);
    await page.getByRole("button", { name: "Forget on this device" }).click();
    await expect(page.getByRole("textbox", { name: "Name" })).toHaveValue("");
    const everything = seen.join("\n");
    // The phone with any separator (space, %20, +, -, ., none). A bare "999" also matches content-hashed
    // asset names (/_next/static/inline/<sha256>.js), so it is not used on its own.
    expect(everything).not.toMatch(/999\D{0,3}888\D{0,3}777/);
    for (const value of ["Ana", "Quispe", "ana.quispe", "Arequipa", "anaquispe"]) {
      expect(everything).not.toContain(value);
    }
    const mock = await page.evaluate(() => JSON.stringify(window.__tlMockRequests ?? []));
    expect(mock).not.toContain("Quispe");
    expect(mock).not.toContain("anaquispe");
  });

  test("the fields sit in a two-column grid on the desktop and one column on a phone, the links field full width", async ({
    page,
  }) => {
    await openPrivacy(page);
    const [name, email, phone, links] = await Promise.all(
      ["Name", "Email", "Phone", "Profile links"].map((label) =>
        page.getByRole("textbox", { name: label }).boundingBox(),
      ),
    );
    if (!name || !email || !phone || !links) throw new Error("a contact field is not on the page");
    if (isPhone(page)) {
      expect(email.x).toBe(name.x);
      expect(email.y).toBeGreaterThan(name.y);
    } else {
      expect(email.y).toBe(name.y);
      expect(email.x).toBeGreaterThan(name.x);
    }
    // Profile links fills the card's width: as wide as the grid (Name's left to the last column's right).
    expect(links.x).toBe(name.x);
    expect(links.width).toBeGreaterThanOrEqual(isPhone(page) ? name.width : name.width + email.width);
    expect(phone.height).toBeGreaterThanOrEqual(46);
  });
});

test.describe("Download my data", () => {
  test("the button downloads a JSON file and is the page button: 44 px high, radius 8, 14 px / 600", async ({
    page,
  }) => {
    await openPrivacy(page);
    const button = page.getByTestId("export-download-button");
    expect(await heightAtNormalLeading(button)).toBe(44);
    expect(await css(button, "border-top-left-radius", "font-size", "font-weight")).toEqual({
      "border-top-left-radius": "8px",
      "font-size": "14px",
      "font-weight": "600",
    });
    const [download] = await Promise.all([page.waitForEvent("download"), button.click()]);
    expect(download.suggestedFilename()).toMatch(/^techlatam-my-data-\d{4}-\d{2}-\d{2}\.json$/);
  });
});

test.describe("Pause my account", () => {
  const card = (page: Page): Locator => section(page, "Pause my account");

  test("is the drawn card beside Download: 18 px heading, 14 px sentence, a secondary page button", async ({
    page,
  }) => {
    await openPrivacy(page);
    const pause = card(page);
    await expect(pause.getByText("No ranking, emails or processing until you come back.")).toBeVisible();
    expect(await css(pause, "border-top-left-radius", "padding-top", "border-top-width")).toEqual({
      "border-top-left-radius": "18px",
      "padding-top": isPhone(page) ? "16px" : "24px",
      "border-top-width": "1px",
    });
    expect(await css(pause.getByRole("heading"), "font-size", "font-weight")).toEqual({
      "font-size": "18px",
      "font-weight": "700",
    });
    expect((await css(pause.locator("p"), "font-size"))["font-size"]).toBe("14px");
    const button = pause.getByRole("button", { name: "Pause", exact: true });
    expect(await css(button, "border-top-left-radius", "font-size", "font-weight", "padding-left")).toEqual({
      "border-top-left-radius": "8px",
      "font-size": "14px",
      "font-weight": "600",
      "padding-left": "14px",
    });
    expect(await heightAtNormalLeading(button)).toBe(44);
    const [fill, surface, border, line] = await button.evaluate((el) => {
      const read = (token: string): string => {
        const probe = document.createElement("span");
        probe.style.color = `var(${token})`;
        document.body.appendChild(probe);
        const color = getComputedStyle(probe).color;
        probe.remove();
        return color;
      };
      const style = getComputedStyle(el);
      return [style.backgroundColor, read("--color-surface"), style.borderTopColor, read("--color-border")];
    });
    expect(fill).toBe(surface);
    expect(border).toBe(line);
  });

  test("sits beside Download on a wide screen, each card flex 1 1 260px, and stacks on a phone", async ({ page }) => {
    await openPrivacy(page);
    const download = await section(page, "Download my data").boundingBox();
    const pause = await card(page).boundingBox();
    if (isPhone(page)) {
      expect(pause?.x).toBe(download?.x);
      expect((pause?.y ?? 0) - ((download?.y ?? 0) + (download?.height ?? 0))).toBe(16);
    } else {
      expect(pause?.y).toBe(download?.y);
      expect(pause?.width).toBe(download?.width);
      expect((pause?.x ?? 0) - ((download?.x ?? 0) + (download?.width ?? 0))).toBe(16);
    }
  });

  test("Pause pauses at once with no dialog: the banner shows, the card says paused and offers Resume", async ({
    page,
  }) => {
    await openPrivacy(page);
    let nativeDialogs = 0;
    page.on("dialog", (dialog) => {
      nativeDialogs += 1;
      void dialog.dismiss();
    });
    await card(page).getByRole("button", { name: "Pause", exact: true }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await expect(page.getByTestId("paused-banner")).toBeVisible();
    await expect(card(page).getByText("Your account is paused. Nothing is processed until you resume.")).toBeVisible();
    await expect(card(page).getByRole("button", { name: "Resume" })).toBeVisible();
    await expect(card(page).getByRole("button", { name: "Pause", exact: true })).toHaveCount(0);
    expect(nativeDialogs).toBe(0);
    // The data rights still work while paused: the page keeps its other cards.
    await expect(page.getByRole("button", { name: "Delete my account" })).toBeVisible();
    await expect(page.getByTestId("export-download-button")).toBeVisible();
    // The three consent switches stay, and CV statistics can still be turned on while paused.
    await expect(page.getByRole("switch")).toHaveCount(3);
    const stats = page.getByRole("switch", { name: "CV statistics" });
    await stats.click();
    await expect(stats).toBeChecked();
  });

  test("Resume in the card takes the account back: the banner goes and the card is drawn again", async ({ page }) => {
    await openPrivacy(page);
    await card(page).getByRole("button", { name: "Pause", exact: true }).click();
    await expect(page.getByTestId("paused-banner")).toBeVisible();
    await card(page).getByRole("button", { name: "Resume" }).click();
    await expect(page.getByTestId("paused-banner")).toHaveCount(0);
    await expect(card(page).getByRole("button", { name: "Pause", exact: true })).toBeVisible();
  });

  test("Resume in the banner takes the account back too", async ({ page }) => {
    await openPrivacy(page);
    await card(page).getByRole("button", { name: "Pause", exact: true }).click();
    await page.getByTestId("paused-banner").getByRole("button", { name: "Resume" }).click();
    await expect(page.getByTestId("paused-banner")).toHaveCount(0);
    await expect(card(page).getByRole("button", { name: "Pause", exact: true })).toBeVisible();
  });

  test("has no horizontal page scroll while paused", async ({ page }) => {
    await openPrivacy(page);
    await card(page).getByRole("button", { name: "Pause", exact: true }).click();
    await expect(page.getByTestId("paused-banner")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  });
});

test.describe("Links", () => {
  test("the closing line has the privacy address as a mailto link", async ({ page }) => {
    await openPrivacy(page);
    const line = page.locator("main p", { hasText: "Questions or can’t sign in?" });
    await expect(line).toHaveText("Questions or can’t sign in? Write to privacy@techlatam.dev.");
    await expect(line.getByRole("link", { name: "privacy@techlatam.dev" })).toHaveAttribute(
      "href",
      "mailto:privacy@techlatam.dev",
    );
    expect(await css(line, "font-size")).toEqual({ "font-size": "13px" });
  });

  test("the menu's Privacy center lands on this page", async ({ page }) => {
    await page.goto("/en/settings");
    await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
    if (isPhone(page)) {
      await page.getByRole("banner").getByRole("button", { name: "Open menu" }).click();
      await page.getByRole("dialog", { name: "Menu" }).getByRole("link", { name: "Privacy center" }).click();
    } else {
      await page.getByRole("button", { name: "Account menu" }).click();
      await page.getByRole("menuitem", { name: "Privacy center" }).click();
    }
    await expect(page).toHaveURL(/\/en\/privacy-center$/);
    await expect(page.getByRole("heading", { level: 1, name: "Privacy center" })).toBeVisible();
  });

  test("/settings#data-rights shows the Settings Privacy card and its link opens this page", async ({ page }) => {
    await page.goto("/en/settings#data-rights");
    const card = page.locator("#data-rights");
    await expect(card.getByRole("heading", { name: "Privacy" })).toBeInViewport();
    await expect(card).toContainText("Consents, download, delete.");
    await card.getByRole("link", { name: "Open the Privacy center" }).click();
    await expect(page).toHaveURL(/\/en\/privacy-center$/);
    await expect(page.getByRole("heading", { level: 2, name: "Consent history" })).toBeVisible();
  });
});

test.describe("Layout and type", () => {
  test("the page column: h1, intro, cards, headings and gaps", async ({ page }) => {
    await openPrivacy(page);
    const phone = isPhone(page);
    const h1 = page.getByRole("heading", { level: 1 });
    expect(await css(h1, "font-size", "font-weight", "letter-spacing")).toEqual({
      "font-size": phone ? "30px" : "34px",
      "font-weight": "700",
      "letter-spacing": phone ? "-0.6px" : "-0.68px",
    });
    expect((await css(page.getByText("Everything you can do with your data"), "font-size"))["font-size"]).toBe("15px");
    const cards = page.locator("main section");
    // Consents, Contact details on this device, Download my data, Pause my account, Consent history, Delete my account.
    await expect(cards).toHaveCount(6);
    for (let i = 0; i < 5; i++) {
      expect(
        await css(cards.nth(i), "border-top-left-radius", "padding-top", "padding-left", "border-top-width"),
      ).toEqual({
        "border-top-left-radius": "18px",
        "padding-top": phone ? "16px" : "24px",
        "padding-left": phone ? "16px" : "24px",
        "border-top-width": "1px",
      });
    }
    expect(
      await css(cards.nth(5), "border-top-left-radius", "padding-top", "padding-left", "border-top-width"),
    ).toEqual({
      "border-top-left-radius": "18px",
      "padding-top": "20px",
      "padding-left": "20px",
      "border-top-width": "1px",
    });
    // The Download row (Download and Pause, side by side or stacked) counts as one block in the 20 px column.
    const box = async (i: number): Promise<{ top: number; bottom: number }> => {
      const b = await cards.nth(i).boundingBox();
      return { top: b?.y ?? 0, bottom: (b?.y ?? 0) + (b?.height ?? 0) };
    };
    const [consents, contact, download, pause, history, remove] = await Promise.all([0, 1, 2, 3, 4, 5].map(box));
    const rowBottom = Math.max(download?.bottom ?? 0, pause?.bottom ?? 0);
    expect([
      (contact?.top ?? 0) - (consents?.bottom ?? 0),
      (download?.top ?? 0) - (contact?.bottom ?? 0),
      (history?.top ?? 0) - rowBottom,
      (remove?.top ?? 0) - (history?.bottom ?? 0),
    ]).toEqual([20, 20, 20, 20]);
    for (const [name, size] of [
      ["Consents", "20px"],
      ["Contact details on this device", "20px"],
      ["Download my data", "18px"],
      ["Pause my account", "18px"],
      ["Consent history", "18px"],
      ["Delete my account", "18px"],
    ] as const) {
      const heading = page.getByRole("heading", { level: 2, name, exact: true });
      expect(await css(heading, "font-size", "font-weight")).toEqual({ "font-size": size, "font-weight": "700" });
    }
  });

  test("the delete section has a danger border and no fill", async ({ page }) => {
    await openPrivacy(page);
    const box = section(page, "Delete my account");
    const [border, fill, danger] = await box.evaluate((el) => {
      const probe = document.createElement("span");
      probe.style.color = "var(--color-danger)";
      document.body.appendChild(probe);
      const color = getComputedStyle(probe).color;
      probe.remove();
      const style = getComputedStyle(el);
      return [style.borderTopColor, style.backgroundColor, color];
    });
    expect(border).toBe(danger);
    expect(fill).toBe("rgba(0, 0, 0, 0)");
  });

  test("the Delete button is the drawn one: danger fill, bg text, radius 8, padding 8 / 14, 13 px / 600, 44 px high", async ({
    page,
  }) => {
    await openPrivacy(page);
    const trigger = page.getByTestId("delete-account-trigger");
    const [fill, text, danger, bg] = await trigger.evaluate((el) => {
      const read = (token: string): string => {
        const probe = document.createElement("span");
        probe.style.color = `var(${token})`;
        document.body.appendChild(probe);
        const color = getComputedStyle(probe).color;
        probe.remove();
        return color;
      };
      const style = getComputedStyle(el);
      return [style.backgroundColor, style.color, read("--color-danger"), read("--color-bg")];
    });
    expect(fill).toBe(danger);
    expect(text).toBe(bg);
    expect(await css(trigger, "border-top-left-radius", "padding", "font-size", "font-weight")).toEqual({
      "border-top-left-radius": "8px",
      padding: "8px 14px",
      "font-size": "13px",
      "font-weight": "600",
    });
    expect(await heightAtNormalLeading(trigger)).toBe(44);
  });

  test("the 640 / 641 px switch: the phone padding and sizes at 640, the desktop's at 641", async ({ page }) => {
    skipWhen(isPhone(page), "the switch is read at both widths on the desktop project");
    const read = async (width: number): Promise<Record<string, string>> => {
      await page.setViewportSize({ width, height: 900 });
      await openPrivacy(page);
      return {
        ...(await css(page.getByRole("heading", { level: 1 }), "font-size")),
        ...(await css(page.locator("main section").first(), "padding-top")),
      };
    };
    expect(await read(640)).toEqual({ "font-size": "30px", "padding-top": "16px" });
    expect(await read(641)).toEqual({ "font-size": "34px", "padding-top": "24px" });
  });

  test("no horizontal page scroll, and the controls are at least 44 px high", async ({ page }) => {
    await openPrivacy(page);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    for (const name of ["Save on this device", "Forget on this device", "Download", "Pause"]) {
      const box = await page.getByRole("button", { name, exact: true }).boundingBox();
      expect(box?.height).toBeGreaterThanOrEqual(44);
    }
    expect((await page.getByTestId("delete-account-trigger").boundingBox())?.height).toBeGreaterThanOrEqual(44);
  });
});

test.describe("Roles and privacy", () => {
  for (const role of ["user", "admin"] as const) {
    test(`the ${role} role gets the same page: no admin control, the AI run, CV tailoring and CV statistics switches are the only ones`, async ({
      page,
    }) => {
      await page.addInitScript((r) => {
        window.localStorage.setItem("tl.e2eRole", r);
      }, role);
      await openPrivacy(page);
      const main = page.locator("main");
      await expect(main.getByRole("switch")).toHaveCount(3);
      await expect(main.locator('a[href*="/admin"]')).toHaveCount(0);
      await expect(main.getByText(/pause my account/i)).toHaveCount(1);
    });
  }

  test("the page keeps nothing personal in the browser and logs nothing", async ({ page }) => {
    const logged: string[] = [];
    page.on("console", (message) => logged.push(message.text()));
    await openPrivacy(page);
    const kept = await page.evaluate(() =>
      JSON.stringify([Object.entries(window.localStorage), Object.entries(window.sessionStorage), document.cookie]),
    );
    expect(kept).not.toContain("ana.sample");
    expect(logged.join("\n")).not.toContain("ana.sample");
  });
});

test.describe("Contrast in both themes", () => {
  for (const scheme of ["light", "dark"] as const) {
    test(`every text on the Privacy center and its dialog meets AA in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await openPrivacy(page);
      expect(await lowContrast(page, "main")).toEqual([]);
      await page.getByRole("button", { name: "Delete my account" }).click();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toBeVisible();
      await dialog.getByLabel("Type DELETE to confirm").fill("DELETE");
      expect(await lowContrast(page, '[role="dialog"]')).toEqual([]);
    });

    test(`the paused banner and the paused Pause card meet AA in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await openPrivacy(page);
      await page.getByRole("button", { name: "Pause", exact: true }).click();
      await expect(page.getByTestId("paused-banner")).toBeVisible();
      expect(await lowContrast(page, '[data-testid="paused-banner"]')).toEqual([]);
      expect(await lowContrast(page, "main")).toEqual([]);
    });
  }
});

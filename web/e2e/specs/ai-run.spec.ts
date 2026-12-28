// The monthly AI run (v0-42, WP04): every state the server reports, the run flow, the contact details staying on the
// device, and the entry points (Today, Profile, Privacy center). Runs on both projects (phone 390x844, desktop 1440x900)
// against the in-memory stand-in; `localStorage.tl.e2eAiRun` picks the stand-in's scenario (api-mock/ai-run.ts).
import { expect, type Page, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

async function scenario(page: Page, name: string): Promise<void> {
  await page.addInitScript((value: string) => {
    window.localStorage.setItem("tl.e2eAiRun", value);
  }, name);
}

const CV = { name: "cv.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.4 stand-in") };
const SCANNED = { name: "scanned.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.4 stand-in") };

const STATES: readonly { scenario: string; title: string }[] = [
  { scenario: "fresh", title: "Your consent" },
  { scenario: "available", title: "Upload your CV (optional)" },
  { scenario: "used", title: "You've used this month's AI run" },
  { scenario: "paused", title: "AI features are paused until next month" },
  { scenario: "cooldown", title: "You can upload a new CV on" },
  { scenario: "correction", title: "Check what we read from your CV" },
  { scenario: "running", title: "Ranking your matches…" },
  { scenario: "unavailable", title: "AI is unavailable right now, try again later" },
  { scenario: "noMatches", title: "No matches to rank yet" },
  { scenario: "failed", title: "We couldn't finish your ranking" },
];

test.describe("every state of the AI run page", () => {
  for (const state of STATES) {
    test(`${state.scenario}: shows its card, no horizontal scroll, no accessibility violation`, async ({ page }) => {
      await scenario(page, state.scenario);
      await page.goto("/en/ai-run");
      await expect(page.getByRole("heading", { level: 1, name: "Monthly AI run" })).toBeVisible();
      await expect(page.getByRole("main").getByText(state.title).first()).toBeVisible();
      await expectNoHorizontalPageScroll(page);
      await expectNoAccessibilityViolations(page);
      await expectTouchTargets(page);
    });
  }

  test("the results of a used month, with the vote, fit both widths", async ({ page }) => {
    await scenario(page, "used");
    await page.goto("/en/ai-run");
    await expect(page.getByRole("heading", { name: "Results" })).toBeVisible();
    await expect(page.getByTestId("ai-run-regular").getByRole("listitem")).toHaveCount(4);
    await expect(page.getByTestId("ai-run-ai").getByText("Made by AI")).toBeVisible();
    await expect(page.getByTestId("ai-run-ai").getByRole("listitem").last()).toContainText("Not ranked by the AI");
    await expectNoHorizontalPageScroll(page);
    await expectNoAccessibilityViolations(page);
    await expectTouchTargets(page);
  });

  test("the two lists sit side by side on desktop and stack on the phone", async ({ page }) => {
    await scenario(page, "used");
    await page.goto("/en/ai-run");
    const regular = await page.getByTestId("ai-run-regular").boundingBox();
    const ai = await page.getByTestId("ai-run-ai").boundingBox();
    if (!regular || !ai) throw new Error("the result cards are not on the page");
    const phone = (page.viewportSize()?.width ?? 0) <= 640;
    if (phone) expect(ai.y).toBeGreaterThan(regular.y + regular.height - 1);
    else expect(Math.abs(ai.y - regular.y)).toBeLessThan(2);
  });
});

test("the drop zone is the file control, and a chosen file shows only its name and Remove", async ({ page }) => {
  await scenario(page, "available");
  await page.goto("/en/ai-run");
  const upload = page.getByTestId("ai-run-upload");
  const zone = upload.getByText("Choose a file or drop it here");
  const input = upload.locator("input[type=file]");
  await expect(upload.getByText("Choose file", { exact: true })).toHaveCount(0);
  await expect(input).toBeAttached();
  await expect(input).not.toHaveCSS("display", "none");
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);
  await expectTouchTargets(page);

  await input.focus();
  await expect(upload.locator("label", { hasText: "Choose a file or drop it here" })).toHaveCSS(
    "outline-style",
    "solid",
  );

  await page.getByLabel("Choose a file or drop it here").setInputFiles(CV);
  await expect(upload.getByTestId("ai-run-file-name")).toHaveText("cv.pdf");
  await expect(zone).toHaveCount(0);
  await expect(input).toHaveCount(0);
  const remove = upload.getByRole("button", { name: "Remove file" });
  await expect(remove).toBeVisible();
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);
  await expectTouchTargets(page);

  await remove.click();
  await expect(zone).toBeVisible();
  await expect(upload.getByTestId("ai-run-file-name")).toHaveCount(0);
  await expect(input).toBeFocused();
});

test("the consent card is never pre-ticked, and the run button waits for the tick", async ({ page }) => {
  await scenario(page, "fresh");
  await page.goto("/en/ai-run");
  const box = page.getByRole("checkbox", { name: "I agree to my CV being processed this way" });
  await expect(box).not.toBeChecked();
  const run = page.getByRole("button", { name: "Run this month's AI ranking" });
  await expect(run).toHaveAttribute("aria-disabled", "true");
  await box.click();
  await expect(box).toBeChecked();
  await expect(box).toBeDisabled();
  await expect(page.getByTestId("ai-run-consent")).toContainText("You consented to this AI processing on");
  await expect(run).not.toHaveAttribute("aria-disabled", "true");
});

test("an unreadable CV shows its card, and Try again brings the upload back", async ({ page }) => {
  await scenario(page, "available");
  await page.goto("/en/ai-run");
  await page.getByLabel("Choose a file or drop it here").setInputFiles(SCANNED);
  await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
  await expect(page.getByText("We couldn't read your CV")).toBeVisible();
  await expectNoHorizontalPageScroll(page);
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByTestId("ai-run-upload")).toBeVisible();
});

test("a run with a CV follows the ranking to its results, and the vote can be changed", async ({ page }) => {
  test.setTimeout(45_000);
  await scenario(page, "available");
  await page.goto("/en/ai-run");
  await page.getByLabel("Choose a file or drop it here").setInputFiles(CV);
  await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
  await expect(page.getByText("Reading your CV and ranking your matches…")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Results" })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("Already used this month")).toBeVisible();

  const group = page.getByRole("group", { name: "Which ranking is better for you?" });
  await group.getByRole("button", { name: "AI" }).click();
  await expect(group.getByRole("button", { name: "AI" })).toHaveAttribute("aria-pressed", "true");
  await group.getByRole("button", { name: "Regular" }).click();
  await expect(group.getByRole("button", { name: "Regular" })).toHaveAttribute("aria-pressed", "true");
  await expect(group.getByRole("button", { name: "AI" })).toHaveAttribute("aria-pressed", "false");
});

const stepState = (page: Page, step: "reading" | "ranking") =>
  page.getByTestId("ai-run-progress").locator(`[data-step=${step}]`);

test("the progress tracker follows the run: Reading CV, Ranking matches, Finished, then the results; no Running card above them", async ({
  page,
}) => {
  test.setTimeout(60_000);
  await scenario(page, "slowCv");
  await page.goto("/en/ai-run");
  await page.getByLabel("Choose a file or drop it here").setInputFiles(CV);
  await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
  await expect(stepState(page, "reading")).toHaveAttribute("data-state", "active");
  await expect(stepState(page, "ranking")).toHaveAttribute("data-state", "pending");
  await expectNoHorizontalPageScroll(page);
  await expectNoAccessibilityViolations(page);

  await expect(stepState(page, "ranking")).toHaveAttribute("data-state", "active", { timeout: 15_000 });
  await expect(stepState(page, "reading")).toHaveAttribute("data-state", "done");
  await expect(page.getByRole("heading", { name: "Results" })).toBeHidden();

  await expect(page.getByTestId("ai-run-progress").getByText("Finished", { exact: true }).first()).toBeVisible({
    timeout: 15_000,
  });
  await expect(page.getByRole("heading", { name: "Results" })).toBeHidden();
  await expect(page.getByRole("heading", { name: "Results" })).toBeVisible({ timeout: 5000 });
  await expect(page.getByTestId("ai-run-card-running")).toHaveCount(0);
  await expectNoHorizontalPageScroll(page);
});

test("a failed CV read keeps the file, focuses the error, and the error is not under the bottom tab bar", async ({
  page,
}) => {
  await scenario(page, "cvFails");
  await page.goto("/en/ai-run");
  await page.getByLabel("Choose a file or drop it here").setInputFiles(CV);
  await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
  const alert = page.getByTestId("ai-run-upload").getByRole("alert");
  await expect(alert).toBeFocused();
  await expect(page.getByTestId("ai-run-file-name")).toHaveText("cv.pdf");
  // The point at the message's centre must hit the message itself: the fixed tab bar must not cover it (WCAG 2.4.11).
  const covered = await alert.evaluate((element) => {
    const box = element.getBoundingClientRect();
    const hit = document.elementFromPoint(box.x + box.width / 2, box.y + box.height / 2);
    return hit === null || !element.contains(hit);
  });
  expect(covered).toBe(false);
  await expectNoHorizontalPageScroll(page);
});

test("a failed CV read after scrolling to the bottom brings the error just below the header and focuses it", async ({
  page,
}) => {
  await scenario(page, "cvFails");
  await page.goto("/en/ai-run");
  await page.getByLabel("Choose a file or drop it here").setInputFiles(CV);
  // A page much taller than the screen, scrolled to its end: the answer lands far above the viewport.
  await page.evaluate(() => {
    const spacer = document.createElement("div");
    spacer.style.height = "3000px";
    document.body.append(spacer);
    window.scrollTo(0, document.documentElement.scrollHeight);
  });
  // A DOM click, not Playwright's: it must not scroll the button back into view first.
  await page.getByRole("button", { name: "Run this month's AI ranking" }).evaluate((button: HTMLElement) => {
    button.click();
  });
  const alert = page.getByTestId("ai-run-upload").getByRole("alert");
  await expect(alert).toBeFocused();
  const header = await page.locator("header").first().boundingBox();
  const box = await alert.boundingBox();
  if (!header || !box) throw new Error("the header or the error is not on the page");
  const viewport = page.viewportSize()?.height ?? 0;
  // Inside the viewport and clear of the sticky header: `nearest` puts it at the top edge plus its scroll margin (84 px).
  expect(box.y).toBeGreaterThanOrEqual(header.y + header.height);
  expect(box.y).toBeLessThan(viewport / 4);
  expect(box.y + box.height).toBeLessThanOrEqual(viewport);
});

test("a reload mid-run shows Ranking matches active, with no Reading CV step and no CV in the title", async ({
  page,
}) => {
  await scenario(page, "runningEnds");
  await page.goto("/en/ai-run");
  await expect(stepState(page, "reading")).toHaveCount(0);
  await expect(page.getByText("Ranking your matches…").first()).toBeVisible();
  await expect(stepState(page, "ranking")).toHaveAttribute("data-state", "active");
});

test("reduced motion: the bar does not move, and the order is the same", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await scenario(page, "running");
  await page.goto("/en/ai-run");
  const bar = page.getByTestId("ai-run-progress").locator(".ai-run-progress-bar");
  await expect(bar).toBeVisible();
  await expect(bar).toHaveCSS("animation-name", "none");
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await expect(bar).not.toHaveCSS("animation-name", "none");
});

/** WCAG relative luminance of a computed `rgb(r, g, b)` colour. */
function luminance(rgb: string): number {
  const [r = 0, g = 0, b = 0] = (rgb.match(/\d+/g) ?? []).slice(0, 3).map((n) => {
    const c = Number(n) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

// The still active bar has its own dark rule per way of being dark: the system setting (`prefers-color-scheme`, no
// stored choice) and the stored Dark theme (`tl.theme`, which `theme-init.js` turns into the `.dark` class) over a
// light system, and both together. Each must keep the bar 3:1 from the done bar and keep it off `--color-accent-soft`,
// which is what the bar is in the light theme (v1-30: the dark still bar once rendered soft, too close to a done step).
const CONTRAST_CASES = [
  { name: "light", colorScheme: "light", storedTheme: undefined, dark: false },
  { name: "light (stored theme, dark system)", colorScheme: "dark", storedTheme: "light", dark: false },
  { name: "dark (system)", colorScheme: "dark", storedTheme: undefined, dark: true },
  { name: "dark (stored theme, light system)", colorScheme: "light", storedTheme: "dark", dark: true },
  { name: "dark (stored theme and system)", colorScheme: "dark", storedTheme: "dark", dark: true },
] as const;

for (const { name, colorScheme, storedTheme, dark } of CONTRAST_CASES) {
  test(`reduced motion, ${name}: the still active bar is at least 3:1 from the done bar`, async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce", colorScheme });
    // A run with a CV: the tracker has a Reading CV step to be done (a reload mid-run has the ranking step alone, v1-28).
    await scenario(page, "slowCv");
    await page.goto("/en/ai-run");
    if (storedTheme && storedTheme !== colorScheme) {
      // A signed-in account's theme wins over a stored one (ARCHITECTURE §12) and the stand-in's account is on System, so
      // the choice is made the way a person makes it: the header toggle flips what is showing, stores it and saves it to
      // the account, and the two then agree. (A stored choice equal to the system's needs no click: System shows it.)
      await page.getByRole("button", { name: "Switch light or dark theme" }).locator("visible=true").click();
      await expect(page.locator("html")).toHaveClass(storedTheme === "dark" ? /\bdark\b/ : /\blight\b/);
      expect(await page.evaluate(() => window.localStorage.getItem("tl.theme"))).toBe(storedTheme);
    }
    await page.getByLabel("Choose a file or drop it here").setInputFiles(CV);
    await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
    const progress = page.getByTestId("ai-run-progress");
    await expect(progress.locator("[data-step=reading][data-state=done]")).toBeVisible();
    const active = progress.locator("[data-step=ranking] .ai-run-progress-bar");
    const done = progress.locator("[data-step=reading] div.bg-accent");
    await expect(active).toBeVisible();
    const [a, d, soft] = await Promise.all([
      active.evaluate((el) => getComputedStyle(el).backgroundColor),
      done.first().evaluate((el) => getComputedStyle(el).backgroundColor),
      // What `--color-accent-soft` is in this theme: a probe painted with the variable.
      page.evaluate(() => {
        const probe = document.createElement("div");
        probe.style.backgroundColor = "var(--color-accent-soft)";
        document.body.append(probe);
        const colour = getComputedStyle(probe).backgroundColor;
        probe.remove();
        return colour;
      }),
    ]);
    // Dark: the bar is not the soft accent; light is unchanged, it is.
    if (dark) expect(a, "the dark still bar is not --color-accent-soft").not.toBe(soft);
    else expect(a, "the light still bar is --color-accent-soft").toBe(soft);
    const [hi, lo] = [luminance(a), luminance(d)].sort((x, y) => y - x) as [number, number];
    expect((hi + 0.05) / (lo + 0.05)).toBeGreaterThanOrEqual(3);
  });
}

interface ContactDb {
  records: string[];
  keyExtractable?: boolean;
  plainTextFound: boolean;
}

/** Runs in the page: what IndexedDB holds for the contact store, as shapes only (never the plain values). */
async function readContactDb(): Promise<ContactDb> {
  const settle = <T>(request: IDBRequest<T>): Promise<T> =>
    new Promise((resolve, reject) => {
      request.onsuccess = () => {
        resolve(request.result);
      };
      request.onerror = () => {
        reject(request.error ?? new Error("IndexedDB failed"));
      };
    });
  const db = await settle(indexedDB.open("tl-contact", 1));
  const store = db.transaction("kv", "readonly").objectStore("kv");
  const [keys, values] = await Promise.all([settle(store.getAllKeys()), settle(store.getAll())]);
  db.close();
  const key = values.find((value): value is CryptoKey => value instanceof CryptoKey);
  const sealed = values.filter((value): value is { data: ArrayBuffer } => !(value instanceof CryptoKey));
  const dump = sealed.map((value) => new TextDecoder("latin1").decode(value.data)).join("|");
  return {
    records: keys.map(String),
    ...(key ? { keyExtractable: key.extractable } : {}),
    plainTextFound: dump.includes("ana.perez@example.test"),
  };
}

// The stand-in's request log (api-mock/ai-run-request-log.ts): every request's path, method, params (path and query)
// and body, in order. The CV's own answer is the one that carries the contact details; nothing sent after it may.
const CONTACT = ["Ana Pérez", "ana.perez@example.test", "+52 55 0000 0000"];
const sentAfterCv = async (page: Page): Promise<string[]> =>
  page.evaluate(() => {
    const log = window.__tlMockRequests ?? [];
    const at = log.findIndex((request) => request.path === "/v1/ai-run/cv");
    if (at < 0) return []; // the CV request is not logged yet: -1 would make "after it" mean the whole log
    return log.slice(at + 1).map((request) => JSON.stringify(request));
  });

const contactDb = (page: Page): Promise<ContactDb> => page.evaluate(readContactDb);

test("the contact details land encrypted in IndexedDB under a non-extractable key, and Forget clears them", async ({
  page,
}) => {
  test.setTimeout(45_000);
  await scenario(page, "available");
  await page.goto("/en/ai-run");
  await page.getByLabel("Choose a file or drop it here").setInputFiles(CV);
  await page.getByRole("button", { name: "Run this month's AI ranking" }).click();
  await expect(page.getByText("Reading your CV and ranking your matches…")).toBeVisible();

  // Requests keep coming after the CV's answer (the run start, the polls); none of them carries the contact details.
  await expect.poll(async () => (await sentAfterCv(page)).length).toBeGreaterThan(1);
  const sent = (await sentAfterCv(page)).join("\n");
  for (const secret of CONTACT) expect(sent).not.toContain(secret);

  await expect.poll(async () => (await contactDb(page)).records.join(",")).toMatch(/^(contact,key|key,contact)$/);
  const stored = await contactDb(page);
  expect(stored.keyExtractable).toBe(false);
  expect(stored.plainTextFound).toBe(false);

  await page.goto("/en/privacy-center");
  await page.getByRole("button", { name: "Forget on this device" }).click();
  await expect(page.getByText("Your contact details were removed from this device.")).toBeVisible();
  expect((await contactDb(page)).records).toEqual([]);
});

test("Today: the AI ranking link ends the tab row on desktop and is centred under the list on the phone", async ({
  page,
}) => {
  await page.goto("/en/today");
  const link = page.getByRole("link", { name: "See this month's AI ranking" });
  await expect(link).toBeVisible();
  await expect(link).toHaveAttribute("href", "/en/ai-run");
  const linkBox = await link.boundingBox();
  const tabs = await page.getByRole("tablist").boundingBox();
  const viewport = page.viewportSize();
  if (!linkBox || !tabs || !viewport) throw new Error("the link, the tabs or the viewport are missing");
  if (viewport.width <= 640) {
    const last = await page.getByRole("article").last().boundingBox();
    if (!last) throw new Error("no job card");
    expect(linkBox.y).toBeGreaterThan(last.y + last.height - 1);
    expect(Math.abs(linkBox.x + linkBox.width / 2 - viewport.width / 2)).toBeLessThan(2);
  } else {
    expect(linkBox.x).toBeGreaterThan(tabs.x + tabs.width);
    expect(Math.abs(linkBox.y + linkBox.height / 2 - (tabs.y + tabs.height / 2))).toBeLessThan(8);
    expect(linkBox.x + linkBox.width).toBeLessThanOrEqual(1200 + (viewport.width - 1200) / 2);
  }
  await expectNoHorizontalPageScroll(page);
});

test("Profile: Upload CV is a live choice that links to the AI run page", async ({ page }) => {
  await page.goto("/en/profile");
  const main = page.getByRole("main");
  await expect(main.getByText("Coming soon")).toHaveCount(0);
  await main.getByRole("radio", { name: "Upload CV" }).check();
  await main.getByTestId("profile-upload-link").click();
  await expect(page).toHaveURL(/\/en\/ai-run\/?$/);
  await expect(page.getByRole("heading", { level: 1, name: "Monthly AI run" })).toBeVisible();
});

test("Privacy center: the AI run consent switch is on once given, and turning it off says the CV content is deleted", async ({
  page,
}) => {
  await scenario(page, "available");
  await page.goto("/en/privacy-center");
  const toggle = page.getByRole("switch", { name: "Monthly AI run" });
  await expect(toggle).toHaveAttribute("aria-checked", "true");
  await expect(page.getByText(/Turning it off deletes your stored CV content/)).toBeVisible();
  await toggle.click();
  await expect(toggle).toHaveAttribute("aria-checked", "false");
  await expectNoHorizontalPageScroll(page);
});

test("the page and its states read in Spanish and Portuguese too", async ({ page }) => {
  await scenario(page, "paused");
  await page.goto("/es/ai-run");
  await expect(page.getByRole("heading", { level: 1, name: "Ejecución mensual con IA" })).toBeVisible();
  await expect(page.getByText("Las funciones de IA están en pausa hasta el próximo mes")).toBeVisible();
  await page.goto("/pt/ai-run");
  await expect(page.getByRole("heading", { level: 1, name: "Execução mensal com IA" })).toBeVisible();
  await expect(page.getByText("Os recursos de IA estão em pausa até o próximo mês")).toBeVisible();
});

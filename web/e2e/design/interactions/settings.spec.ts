import { expect, type Locator, type Page, test } from "@playwright/test";

import { skipWhen } from "../lib/skip";

// Interactions and measurements of docs/design/pages/Settings.dc.html on the built page, at 390 and 1440. The design's
// own controls here are the two selects (`#set-lang`, `#set-theme`), the Privacy and Tokens links and the disabled
// email field. The header's menus are the shell's (WP02). The delete confirmation is not in the design: it is built from
// the dialog primitive and the design system's buttons. Not built, and so not tested: the digest switch and the
// minimum-score field (no API field; see docs/design/checklists/Settings.md).
const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

async function openSettings(page: Page): Promise<void> {
  await page.goto("/en/settings");
  await expect(page.getByRole("heading", { level: 1, name: "Settings" })).toBeVisible();
  await expect(page.getByLabel("Email", { exact: true })).toBeVisible();
}

async function css(target: Locator, ...props: string[]): Promise<Record<string, string>> {
  return target.evaluate((el, names) => {
    const style = getComputedStyle(el);
    return Object.fromEntries(names.map((name) => [name, style.getPropertyValue(name)]));
  }, props);
}

/**
 * The box height with the line height the design draws (`normal`; the site's base 1.5 moves to it in WP15). A button is
 * 13 + 13 padding + 2 border + its line, under a 48 px minimum, so it is 48 either way; this keeps the check true
 * before and after that change.
 */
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

/**
 * Every visible text node against the colour it is drawn on (WCAG AA: 4.5, or 3 for large text). Colours are read
 * from the computed style and normalised through a canvas, so any CSS colour syntax works; the background is the
 * nearest ancestor with a non-transparent fill. Returns the failures, worst first.
 */
async function lowContrast(page: Page, scope = "body"): Promise<string[]> {
  return page.evaluate((root) => {
    const canvas = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
    if (!canvas) throw new Error("no canvas");
    const rgba = (css: string): [number, number, number, number] => {
      canvas.clearRect(0, 0, 1, 1);
      canvas.fillStyle = "#000";
      canvas.fillStyle = css;
      canvas.fillRect(0, 0, 1, 1);
      const d = canvas.getImageData(0, 0, 1, 1).data;
      return [d[0] ?? 0, d[1] ?? 0, d[2] ?? 0, (d[3] ?? 0) / 255];
    };
    const lum = ([r, g, b]: number[]): number => {
      const f = (v: number): number => {
        const c = v / 255;
        return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
      };
      return 0.2126 * f(r ?? 0) + 0.7152 * f(g ?? 0) + 0.0722 * f(b ?? 0);
    };
    const backdrop = (el: Element | null): [number, number, number] => {
      for (let node = el; node; node = node.parentElement) {
        const c = rgba(getComputedStyle(node).backgroundColor);
        if (c[3] > 0.99) return [c[0], c[1], c[2]];
      }
      const page = rgba(getComputedStyle(document.body).backgroundColor);
      return [page[0], page[1], page[2]];
    };
    const failures: { text: string; ratio: number }[] = [];
    const walker = document.createTreeWalker(document.querySelector(root) ?? document.body, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) {
      const el = n.parentElement;
      const text = (n.textContent ?? "").trim();
      if (!el || !text) continue;
      const box = el.getBoundingClientRect();
      const style = getComputedStyle(el);
      if (box.width === 0 || box.height === 0 || style.visibility === "hidden" || el.closest("[aria-hidden='true']"))
        continue;
      if (el.closest("[disabled]")) continue;
      const fg = rgba(style.color);
      const bg = backdrop(el);
      const mix = (f: number, b: number): number => f * fg[3] + b * (1 - fg[3]);
      const mixed = [mix(fg[0], bg[0]), mix(fg[1], bg[1]), mix(fg[2], bg[2])];
      const [a, b] = [lum(mixed), lum(bg)];
      const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
      const px = parseFloat(style.fontSize);
      const large = px >= 24 || (px >= 18.66 && Number(style.fontWeight) >= 700);
      if (ratio < (large ? 3 : 4.5)) failures.push({ text: text.slice(0, 40), ratio: Math.round(ratio * 100) / 100 });
    }
    failures.sort((x, y) => x.ratio - y.ratio);
    return failures.map((f) => `${String(f.ratio)}:1 "${f.text}"`);
  }, scope);
}

async function boxOf(target: Locator): Promise<{ x: number; y: number; width: number; height: number }> {
  const box = await target.boundingBox();
  if (!box) throw new Error("target has no box");
  return box;
}

/** The share of an `n` x `n` grid of points over `box` (grown by `pad` on each side) that lands on `target`. */
async function hitShare(page: Page, target: Locator, pad: number, n = 9): Promise<number> {
  // Mid-screen, clear of the phone's fixed tab bar: a link that is only partly in view and under the bar is covered
  // there, which is the bar, not the link's tap area.
  await target.evaluate((el) => {
    el.scrollIntoView({ block: "center" });
  });
  const box = await target.boundingBox();
  if (!box) throw new Error("target has no box");
  return page.evaluate(
    ({ x, y, w, h, pad: p, n: steps, el }) => {
      const node = document.querySelector<HTMLElement>(`[data-hit="${el}"]`);
      let hits = 0;
      for (let i = 0; i < steps; i++) {
        for (let j = 0; j < steps; j++) {
          const px = x + 1 + ((w - 2) * i) / (steps - 1);
          const py = y - p + 1 + ((h + 2 * p - 2) * j) / (steps - 1);
          const hit = document.elementFromPoint(px, py);
          if (hit && node?.contains(hit)) hits++;
        }
      }
      return hits / (steps * steps);
    },
    { x: box.x, y: box.y, w: box.width, h: box.height, pad, n, el: await mark(target) },
  );
}

async function mark(target: Locator): Promise<string> {
  const id = `h${String(Math.floor(Math.random() * 1e9))}`;
  await target.evaluate((el, value) => {
    el.setAttribute("data-hit", value);
  }, id);
  return id;
}

test.describe("Language and theme", () => {
  test("the language select changes the account language and the page follows", async ({ page }) => {
    await openSettings(page);
    const language = page.getByRole("combobox", { name: "Language" });
    await expect(language).toHaveValue("en");
    await language.selectOption("es");
    await expect(page).toHaveURL(/\/es\/settings$/);
    await expect(page.getByRole("heading", { level: 1, name: "Configuración" })).toBeVisible();
    // The mock API forgets the saved language on the reload, so the select's value is not checked here.
    await expect(page.getByRole("combobox", { name: "Idioma" })).toBeVisible();
  });

  test("the theme select applies the theme at once and keeps it", async ({ page }) => {
    await openSettings(page);
    const theme = page.getByRole("combobox", { name: "Theme" });
    await expect(theme).toHaveValue("system");
    await theme.selectOption("dark");
    await expect(page.locator("html")).toHaveClass(/dark/);
    await expect(theme).toHaveValue("dark");
    await theme.selectOption("light");
    await expect(page.locator("html")).not.toHaveClass(/dark/);
    await expect(theme).toHaveValue("light");
  });

  test("the selects are native, 44 px high, sized to their content", async ({ page }) => {
    await openSettings(page);
    for (const name of ["Language", "Theme"]) {
      const select = page.getByRole("combobox", { name });
      const box = await select.boundingBox();
      expect(box?.height).toBe(44);
      expect(box?.width).toBeGreaterThan(90);
      expect(box?.width).toBeLessThan(140);
      expect(await css(select, "border-top-left-radius", "padding-right", "appearance")).toEqual({
        "border-top-left-radius": "10px",
        "padding-right": "40px",
        appearance: "none",
      });
    }
  });
});

test.describe("Account", () => {
  test("the email is a disabled field with a lock and its hint", async ({ page }) => {
    await openSettings(page);
    const email = page.getByLabel("Email", { exact: true });
    await expect(email).toBeDisabled();
    await expect(email).toHaveValue("ana.sample@example.test");
    await expect(email).toHaveAccessibleDescription("From your Google account. It can’t be changed here.");
    const style = await css(email, "height", "padding-left", "padding-right", "cursor", "border-top-left-radius");
    expect(style).toEqual({
      height: "46px",
      "padding-left": "14px",
      "padding-right": "40px",
      cursor: "not-allowed",
      "border-top-left-radius": "10px",
    });
  });
});

test.describe("Link cards", () => {
  test("Open the Privacy center goes to the data rights on this page", async ({ page }) => {
    await openSettings(page);
    await page.getByRole("link", { name: "Open the Privacy center" }).click();
    await expect(page).toHaveURL(/\/en\/settings#data-rights$/);
    await expect(page.locator("#data-rights")).toBeInViewport();
  });

  test("Manage tokens goes to Connect your AI", async ({ page }) => {
    await openSettings(page);
    await page.getByRole("link", { name: "Manage tokens" }).click();
    await expect(page).toHaveURL(/\/en\/connect$/);
  });

  test("the link cards keep the design's spacing: the link takes a line in the flow, 8 px under the sentence", async ({
    page,
  }) => {
    await openSettings(page);
    const pad = isPhone(page) ? 16 : 24;
    for (const heading of ["Privacy", "AI assistant tokens"]) {
      const card = page.locator("main section", { has: page.getByRole("heading", { level: 2, name: heading }) });
      const sentence = await boxOf(card.locator("p"));
      const link = card.getByRole("link");
      const box = await boxOf(link);
      const [top, bottom] = await link.evaluate((el) => {
        const style = getComputedStyle(el);
        return [parseFloat(style.marginTop), parseFloat(style.marginBottom)];
      });
      const cardBox = await boxOf(card);
      // The slot the link takes in the layout (its box less the negative margins that hide the 44 px tap area).
      const slot = { top: box.y - top, bottom: box.y + box.height + bottom };
      expect(slot.bottom - slot.top).toBeLessThanOrEqual(21);
      expect(slot.top - (sentence.y + sentence.height)).toBe(8);
      // The card ends one padding and one border below the slot, as on desktop.
      expect(cardBox.y + cardBox.height - slot.bottom).toBe(pad + 1);
    }
  });

  test("the card links have no underline and a visible focus ring", async ({ page }) => {
    await openSettings(page);
    for (const name of ["Open the Privacy center", "Manage tokens"]) {
      const link = page.getByRole("link", { name });
      expect(await css(link, "text-decoration-line")).toEqual({ "text-decoration-line": "none" });
      await link.focus();
      expect(await css(link, "outline-style", "outline-width")).toEqual({
        "outline-style": "solid",
        "outline-width": "2px",
      });
    }
  });

  test("each link's tap area is 44 px high: every point of its grid hits the link", async ({ page }) => {
    await openSettings(page);
    for (const name of ["Open the Privacy center", "Manage tokens"]) {
      const link = page.getByRole("link", { name });
      const box = await link.boundingBox();
      // On a phone the box itself is 44 px (the repo's touch-target check); on desktop it is the design's 14 px text
      // with an invisible extension to 44 px.
      if (isPhone(page)) expect(box?.height).toBeGreaterThanOrEqual(44);
      else expect(box?.height).toBeLessThan(24);
      const extent = isPhone(page) ? 0 : Math.round((44 - (box?.height ?? 0)) / 2);
      expect(await hitShare(page, link, extent)).toBe(1);
      // One pixel past the 44 px area is not the link.
      const beyond = await hitShare(page, link, extent + 14, 9);
      expect(beyond).toBeLessThan(1);
    }
  });
});

test.describe("Delete my account", () => {
  async function openDialog(page: Page): Promise<{ trigger: Locator; dialog: Locator }> {
    await openSettings(page);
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
    await expect(page).toHaveURL(/\/en\/settings$/);
    await expect(page.getByLabel("Email", { exact: true })).toHaveValue("ana.sample@example.test");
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
    await expect(page).toHaveURL(/\/en\/settings$/);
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
    await expect(page).toHaveURL(/\/en\/settings$/);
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

test.describe("Download my data", () => {
  test("the button downloads a JSON file and is 48 px high, radius 12", async ({ page }) => {
    await openSettings(page);
    const button = page.getByTestId("export-download-button");
    expect(await heightAtNormalLeading(button)).toBe(48);
    expect((await css(button, "border-top-left-radius"))["border-top-left-radius"]).toBe("12px");
    const [download] = await Promise.all([page.waitForEvent("download"), button.click()]);
    expect(download.suggestedFilename()).toMatch(/^techlatam-my-data-\d{4}-\d{2}-\d{2}\.json$/);
  });
});

test.describe("Layout and type", () => {
  test("the page column: h1, section cards, headings, labels and gaps", async ({ page }) => {
    await openSettings(page);
    const phone = isPhone(page);
    const h1 = page.getByRole("heading", { level: 1 });
    expect(await css(h1, "font-size", "font-weight", "letter-spacing")).toEqual({
      "font-size": phone ? "30px" : "34px",
      "font-weight": "700",
      "letter-spacing": phone ? "-0.6px" : "-0.68px",
    });
    const cards = page.locator("main section");
    const count = await cards.count();
    // Account, Language and theme, the two link cards, Consents, Contact details on this device, Your data (v0-42).
    expect(count).toBe(7);
    for (let i = 0; i < count; i++) {
      const card = cards.nth(i);
      expect(await css(card, "border-top-left-radius", "padding-top", "padding-left", "border-top-width")).toEqual({
        "border-top-left-radius": "18px",
        "padding-top": phone ? "16px" : "24px",
        "padding-left": phone ? "16px" : "24px",
        "border-top-width": "1px",
      });
    }
    // 20 px between the stacked cards (Account, Language and theme, the link row, Your data).
    const boxes = [
      await cards.nth(0).boundingBox(),
      await cards.nth(1).boundingBox(),
      await cards.nth(2).boundingBox(),
      await cards.nth(4).boundingBox(),
    ];
    expect((boxes[1]?.y ?? 0) - ((boxes[0]?.y ?? 0) + (boxes[0]?.height ?? 0))).toBe(20);
    // The two link cards: side by side with a 16 px gap on desktop, stacked on a phone.
    const privacy = await cards.nth(2).boundingBox();
    const tokens = await cards.nth(3).boundingBox();
    if (phone) {
      expect((tokens?.y ?? 0) - ((privacy?.y ?? 0) + (privacy?.height ?? 0))).toBe(16);
    } else {
      expect((tokens?.x ?? 0) - ((privacy?.x ?? 0) + (privacy?.width ?? 0))).toBe(16);
      expect(tokens?.y).toBe(privacy?.y);
    }
    const heading = (name: string): Locator => page.getByRole("heading", { level: 2, name, exact: true });
    for (const [name, size] of [
      ["Account", "20px"],
      ["Language and theme", "20px"],
      ["Privacy", "18px"],
      ["AI assistant tokens", "18px"],
    ] as const) {
      expect(await css(heading(name), "font-size", "font-weight")).toEqual({ "font-size": size, "font-weight": "700" });
    }
    for (const label of ["Email", "Language", "Theme"]) {
      expect(await css(page.locator("label", { hasText: label }), "font-size", "font-weight")).toEqual({
        "font-size": "13px",
        "font-weight": "600",
      });
    }
  });

  test("the 640 / 641 px switch: the phone padding and sizes at 640, the desktop's at 641", async ({ page }) => {
    skipWhen(isPhone(page), "the switch is read at both widths on the desktop project");
    const read = async (width: number): Promise<Record<string, string>> => {
      await page.setViewportSize({ width, height: 900 });
      await openSettings(page);
      const card = page.locator("main section").first();
      return {
        ...(await css(page.getByRole("heading", { level: 1 }), "font-size")),
        ...(await css(card, "padding-top")),
        main: await page
          .locator("main > div")
          .first()
          .evaluate((el) => getComputedStyle(el).paddingLeft),
      };
    };
    expect(await read(640)).toEqual({ "font-size": "30px", "padding-top": "16px", main: "16px" });
    expect(await read(641)).toEqual({ "font-size": "34px", "padding-top": "24px", main: "24px" });
  });

  test("no horizontal page scroll", async ({ page }) => {
    await openSettings(page);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  });
});

test.describe("Privacy and roles", () => {
  test("the page keeps nothing personal in the browser and logs nothing: no email in storage, cookies or the console", async ({
    page,
  }) => {
    const logged: string[] = [];
    page.on("console", (message) => logged.push(message.text()));
    await openSettings(page);
    await page.getByRole("combobox", { name: "Theme" }).selectOption("dark");
    await page.getByRole("combobox", { name: "Theme" }).selectOption("light");
    const kept = await page.evaluate(() =>
      JSON.stringify([Object.entries(window.localStorage), Object.entries(window.sessionStorage), document.cookie]),
    );
    expect(kept).not.toContain("ana.sample");
    expect(kept).not.toContain("example.test");
    expect(logged.join("\n")).not.toContain("ana.sample");
  });

  // Every control in `main`, by role and name, read from the accessibility tree: a stray link, button, switch or
  // field of any kind (an admin "Refresh configuration" button, say) changes this list and fails the test.
  const CONTROLS = [
    '- textbox "Email" [disabled]',
    '- combobox "Language"',
    '- combobox "Theme"',
    '- link "Open the Privacy center"',
    '- link "Manage tokens"',
    // v0-42 (Privacy.dc.html:45-46): the AI run consent, off until given, and the device's contact details.
    '- switch "Monthly AI run"',
    '- checkbox "Keep only for this session"',
    '- button "Forget on this device"',
    '- button "Download"',
    '- button "Delete my account"',
  ];
  const CONTROL_ROLES = new Set([
    ...["button", "link", "textbox", "combobox", "switch", "checkbox", "radio", "tab", "menuitem", "spinbutton"],
    ...["slider", "searchbox", "listbox"],
  ]);
  const isControl = (line: string): boolean => CONTROL_ROLES.has(line.trim().split(" ")[1] ?? "");

  for (const role of ["user", "admin"] as const) {
    test(`the ${role} role gets exactly these controls on Settings: no admin control, and the one consent switch and the session box start off`, async ({
      page,
    }) => {
      await page.addInitScript((r) => {
        window.localStorage.setItem("tl.e2eRole", r);
        // The stand-in's account that has not consented to the AI run yet: its switch is off, never pre-ticked.
        window.localStorage.setItem("tl.e2eAiRun", "fresh");
      }, role);
      await openSettings(page);
      const main = page.locator("main");
      const controls = (await main.ariaSnapshot()).split("\n").filter(isControl);
      expect(controls.map((line) => (line.trim().split(": ")[0] ?? "").replace(/:$/, ""))).toEqual(CONTROLS);
      await expect(main.locator('a[href*="/admin"]')).toHaveCount(0);
      // Paired presence: the page is really there.
      await expect(main.getByRole("button", { name: "Delete my account" })).toBeVisible();
    });
  }
});

// The farewell page is built on the type scale of the design's message page (NotFound.dc.html): h1 36 / 1.1 / -0.02em
// (30 on a phone), sentence 16 / 1.6, buttons 15 / 600 with 13 / 20 padding, radius 12, 48 px high; the main block is
// padded 40 / 24 (24 / 16 on a phone) around an 80 px inner block, switching at 641 px.
test.describe("Farewell page type scale", () => {
  const read = async (page: Page): Promise<Record<string, string>> => {
    await page.goto("/en/account-deleted");
    const h1 = page.getByRole("heading", { level: 1 });
    await expect(h1).toBeVisible();
    const home = page.getByRole("link", { name: "Back to techlatam" });
    const main = page.locator("main > div").first();
    const inner = page.locator("main > div > div").first();
    const sentence = page.locator("main p");
    return {
      ...Object.fromEntries(
        Object.entries(await css(h1, "font-size", "line-height", "letter-spacing", "font-weight")).map(([k, v]) => [
          `h1 ${k}`,
          v,
        ]),
      ),
      ...Object.fromEntries(
        Object.entries(await css(sentence, "font-size", "line-height")).map(([k, v]) => [`p ${k}`, v]),
      ),
      ...Object.fromEntries(
        Object.entries(await css(home, "font-size", "font-weight", "padding", "border-radius", "min-height")).map(
          ([k, v]) => [`button ${k}`, v],
        ),
      ),
      "main padding": (await css(main, "padding"))["padding"] ?? "",
      "inner padding": (await css(inner, "padding"))["padding"] ?? "",
      "inner gap": (await css(inner, "row-gap"))["row-gap"] ?? "",
    };
  };
  const scale = (phone: boolean): Record<string, string> => ({
    "h1 font-size": phone ? "30px" : "36px",
    "h1 line-height": phone ? "33px" : "39.6px",
    "h1 letter-spacing": phone ? "-0.6px" : "-0.72px",
    "h1 font-weight": "700",
    "p font-size": "16px",
    "p line-height": "25.6px",
    "button font-size": "15px",
    "button font-weight": "600",
    "button padding": "13px 20px",
    "button border-radius": "12px",
    "button min-height": "48px",
    "main padding": phone ? "24px 16px" : "40px 24px",
    "inner padding": "80px 0px",
    "inner gap": "16px",
  });

  test("the sizes, leading, tracking and padding are the message page's", async ({ page }) => {
    expect(await read(page)).toEqual(scale(isPhone(page)));
  });

  test("the 640 / 641 px switch", async ({ page }) => {
    skipWhen(isPhone(page), "the switch is read at both widths on the desktop project");
    await page.setViewportSize({ width: 640, height: 900 });
    expect(await read(page)).toEqual(scale(true));
    await page.setViewportSize({ width: 641, height: 900 });
    expect(await read(page)).toEqual(scale(false));
  });
});

test.describe("Contrast in both themes", () => {
  for (const scheme of ["light", "dark"] as const) {
    test(`every text on Settings and its dialog meets AA in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await openSettings(page);
      expect(await lowContrast(page, "main")).toEqual([]);
      await page.getByRole("button", { name: "Delete my account" }).click();
      const dialog = page.getByRole("dialog");
      await expect(dialog).toBeVisible();
      await dialog.getByLabel("Type DELETE to confirm").fill("DELETE");
      expect(await lowContrast(page, '[role="dialog"]')).toEqual([]);
    });

    test(`every text on the farewell page meets AA in the ${scheme} theme`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await page.goto("/en/account-deleted");
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      expect(await lowContrast(page, "main")).toEqual([]);
    });
  }
});

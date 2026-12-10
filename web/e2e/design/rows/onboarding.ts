import { expect, type Locator, type Page } from "@playwright/test";

import type { ScreenRow, ScreenState } from "../lib/rows";

// Helpers shared by WP12's four screens (rows and interaction specs). They live here, in a file this WP owns, and
// the other rows and specs import them from it; the row loader reads only the default export.

/**
 * The e2e admin seed has neither a profile nor preferences; the seeded "user" is already onboarded and would be sent
 * to Today. The onboarding rows reach their pages as the blank account, then open `route`.
 */
export async function openAsBlankAccount(page: Page, route: string): Promise<void> {
  await page.addInitScript(() => {
    window.localStorage.setItem("tl.e2eRole", "admin");
  });
  await page.goto(route);
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
}

/**
 * Step 1's three required fields (v0-36): a title, a skill and a language, typed as a user would. "español nativo"
 * matches the language list in every locale.
 */
export async function fillRequiredStepOne(page: Page): Promise<void> {
  await addTags(page, "Target titles", ["Backend Engineer"]);
  await addTags(page, "Skills", ["Go"]);
  await addTags(page, "Languages", ["español nativo"]);
}

/** Types each value into a tag field and presses Enter after it. */
export async function addTags(page: Page, label: string, tags: string[]): Promise<void> {
  const input = page.getByLabel(label, { exact: true });
  for (const tag of tags) {
    await input.fill(tag);
    await input.press("Enter");
  }
}

export const isPhone = (page: Page): boolean => (page.viewportSize()?.width ?? 0) <= 640;

/**
 * The control's tap area, measured: at least `minHeight` tall (and wide), and `document.elementFromPoint` at the
 * centre and 8 px inside each corner (the corners are rounded) answers the control, a part of it, or the label it belongs to. A box that is
 * big enough on paper but covered, or clipped, fails here.
 */
export async function expectTapArea(locator: Locator, minHeight = 44, minWidth = 44): Promise<void> {
  // Mid-screen, clear of the phone's fixed tab bar (an element left at the screen's edge is covered by it there).
  await locator.evaluate((element) => {
    element.scrollIntoView({ block: "center" });
  });
  const result = await locator.evaluate((element) => {
    const box = element.getBoundingClientRect();
    const owner = element.closest("label") ?? element;
    const points: [number, number][] = [
      [box.left + box.width / 2, box.top + box.height / 2],
      [box.left + 8, box.top + 8],
      [box.right - 8, box.top + 8],
      [box.left + 8, box.bottom - 8],
      [box.right - 8, box.bottom - 8],
    ];
    const hits = points.map(([x, y]) => {
      const hit = document.elementFromPoint(x, y);
      return hit !== null && (owner.contains(hit) || hit.closest("label") === element.closest("label"));
    });
    return { width: box.width, height: box.height, hits };
  });
  expect(result.height, "tap area height").toBeGreaterThanOrEqual(minHeight);
  expect(result.width, "tap area width").toBeGreaterThanOrEqual(minWidth);
  expect(result.hits, "elementFromPoint at the centre and the four corners").toEqual([true, true, true, true, true]);
}

/**
 * WCAG 2.5.3, label in name: each button, link or field with a visible label has an accessible name that contains it.
 * A control named by its own text trivially does; an `aria-label` or `aria-labelledby` that replaces the text is the
 * case this catches. Returns how many controls were compared.
 */
export async function expectLabelInName(page: Page, scope: Locator = page.locator("main")): Promise<number> {
  const pairs = await scope.evaluate((root) =>
    Array.from(root.querySelectorAll<HTMLElement>("button, a[href], [role='button'], input, select")).map((element) => {
      const labelledBy = element.getAttribute("aria-labelledby");
      const labelledText = labelledBy === null ? "" : (document.getElementById(labelledBy)?.textContent ?? "");
      const label = "labels" in element ? (element as HTMLInputElement).labels?.[0] : undefined;
      return {
        name: element.getAttribute("aria-label") ?? labelledText,
        visible: label ? label.textContent : element.innerText,
      };
    }),
  );
  // Punctuation and case do not count: "Discard…" is contained in "Discard Senior Engineer at Acme".
  const plain = (text: string): string =>
    text
      .replace(/[^\p{L}\p{N}\s]/gu, "")
      .replace(/\s+/g, " ")
      .trim()
      .toLowerCase();
  const compared = pairs.map((pair) => ({ name: plain(pair.name), visible: plain(pair.visible) }));
  const both = compared.filter((pair) => pair.name !== "" && pair.visible !== "");
  const bad = both.filter((pair) => !pair.visible.includes(pair.name) && !pair.name.includes(pair.visible));
  expect(bad).toEqual([]);
  return both.length;
}

/** A keyboard user can reach the control and sees where focus is: a non-zero outline or a box shadow on :focus-visible. */
export async function expectFocusRing(page: Page, locator: Locator): Promise<void> {
  await page.keyboard.press("Tab");
  await locator.focus();
  await expect(locator).toBeFocused();
  // The ring is on the control, or on the box that holds it while it has focus (a tag field's frame, a check row).
  const ring = await locator.evaluate((element) => {
    for (
      let node: Element | null = element, depth = 0;
      node !== null && depth < 3;
      node = node.parentElement, depth += 1
    ) {
      const css = getComputedStyle(node);
      const outline = css.outlineStyle !== "none" && parseFloat(css.outlineWidth) > 0;
      if ((outline || css.boxShadow !== "none") && node.matches(":focus-visible, :focus-within")) {
        return { depth, outline, shadow: css.boxShadow !== "none" };
      }
    }
    return null;
  });
  expect(ring, `a focus ring on the control or the box around it`).not.toBeNull();
}

/** Computed style values of one element, as numbers where they are pixels. */
export function computed(locator: Locator, properties: readonly string[]): Promise<Record<string, string>> {
  return locator.evaluate((element, names) => {
    const css = getComputedStyle(element);
    return Object.fromEntries(names.map((name) => [name, css.getPropertyValue(name)]));
  }, properties);
}

/** The page never scrolls sideways. */
export async function expectNoHorizontalScroll(page: Page): Promise<void> {
  const widths = await page.evaluate(() => ({
    scroll: document.documentElement.scrollWidth,
    client: document.documentElement.clientWidth,
  }));
  expect(widths.scroll).toBeLessThanOrEqual(widths.client);
}

/**
 * Pins the phone/desktop switch at 640 and 641 px: `read` measures a property that differs between the two layouts, and
 * the phone value must hold at exactly 640 and the desktop value at exactly 641. Moving the breakpoint by one pixel
 * either way fails one of the two.
 */
export async function expectSwitchAt640(
  page: Page,
  read: () => Promise<string>,
  phoneValue: string,
  desktopValue: string,
): Promise<void> {
  await page.setViewportSize({ width: 640, height: 900 });
  expect(await read(), "at 640 px (phone layout)").toBe(phoneValue);
  await page.setViewportSize({ width: 641, height: 900 });
  expect(await read(), "at 641 px (desktop layout)").toBe(desktopValue);
}

/**
 * The page's own column (`max-w-[1200px]`, inside the shell's main) pads 16 px sideways up to 640 px and 24 px from
 * 641 px, and its top by `top` (phone, desktop). Reads "left top" so one assertion pins both.
 */
export async function expectColumnPaddingSwitch(page: Page, top: readonly [string, string]): Promise<void> {
  const column = page.locator("main div.mx-auto.w-full.max-w-\\[1200px\\]").first();
  await expectSwitchAt640(
    page,
    async () => {
      const style = await computed(column, ["padding-left", "padding-top"]);
      return `${style["padding-left"] ?? ""} ${style["padding-top"] ?? ""}`;
    },
    `16px ${top[0]}`,
    `24px ${top[1]}`,
  );
}

// docs/design/pages/Onboarding.dc.html: step 1. The seeded "user" account is already onboarded and would be sent to
// Today, so the page is reached as the blank account (the e2e admin seed has neither a profile nor preferences).
// The design page draws its card filled with example data (tags, seniority, years); `filled` types the same into
// the built form, as a user would. `acctOpen` and `menuOpen` are the shell's (WP02): the header menus the design
// carries on every page.
const CONNECT_PANEL_ID = "connect-panel";
const CONNECT_CARD = "Connect your AI";
const SUBMIT_ID = "profile-submit";
const PASTE_CARD = "Paste a profile";
const blankAccount = (page: Page): Promise<void> => openAsBlankAccount(page, "/en/onboarding");

/** The method cards' names and the prompt boxes in es and pt (v0-37): the prompt is in the page's language. */
const METHOD_CARDS = {
  es: { connect: "Conectar tu IA", paste: "Pegar perfil" },
  pt: { connect: "Conectar sua IA", paste: "Colar perfil" },
} as const;

function localizedPromptStates(locale: keyof typeof METHOD_CARDS): ScreenState[] {
  // eslint-disable-next-line security/detect-object-injection -- locale is a key of METHOD_CARDS, never input
  const card = METHOD_CARDS[locale];
  const suffix = locale === "es" ? "Es" : "Pt";
  const open = async (page: Page, method: string, panel: string): Promise<void> => {
    await openAsBlankAccount(page, `/${locale}/onboarding`);
    await page.getByRole("radio", { name: method }).check();
    await expect(page.getByTestId(panel)).toBeVisible();
  };
  return [
    {
      name: `connectIdle${suffix}`,
      prepare: (page: Page): Promise<void> => open(page, card.connect, CONNECT_PANEL_ID),
    },
    {
      name: `pasteSelected${suffix}`,
      prepare: (page: Page): Promise<void> => open(page, card.paste, "prompt-box"),
    },
  ];
}

const row: ScreenRow = {
  screen: "onboarding",
  design: "Onboarding.dc.html",
  checklist: "Onboarding.md",
  reference: "Onboarding.png",
  route: "/en/onboarding",
  states: [
    { name: "default", prepare: blankAccount },
    {
      name: "filled",
      prepare: async (page: Page): Promise<void> => {
        await blankAccount(page);
        await addTags(page, "Target titles", ["Senior Backend Engineer", "Tech Lead"]);
        await page.getByLabel("Seniority", { exact: true }).selectOption({ label: "Senior" });
        await page.getByLabel("Years of experience", { exact: true }).fill("8");
        await addTags(page, "Skills", ["Go", "Python", "PostgreSQL", "AWS"]);
        await addTags(page, "Languages", ["Spanish (native)", "English (C1)"]);
      },
    },
    {
      // Continue pressed on the empty form: each required field names itself (E, `Field` error look), focus on the first.
      name: "requiredErrors",
      prepare: async (page: Page): Promise<void> => {
        await blankAccount(page);
        await page.getByTestId(SUBMIT_ID).click();
        await expect(page.getByText("Add at least one target title.")).toBeVisible();
        await page.evaluate(() => {
          window.scrollTo(0, 0);
        });
      },
    },
    {
      // No render shows the connect panel (v0-36): stacked cards, numbered h3 steps, built from the design system.
      name: "connectIdle",
      prepare: async (page: Page): Promise<void> => {
        await blankAccount(page);
        await page.getByRole("radio", { name: CONNECT_CARD }).check();
        await expect(page.getByTestId(CONNECT_PANEL_ID)).toBeVisible();
      },
    },
    {
      name: "connectTokenCreated",
      prepare: async (page: Page): Promise<void> => {
        await blankAccount(page);
        await page.getByRole("radio", { name: CONNECT_CARD }).check();
        await page.getByTestId("token-name").fill("Claude on my laptop");
        await page.getByTestId("token-submit").click();
        await expect(page.getByTestId("token-value")).toBeVisible();
      },
    },
    {
      // Continue with no profile from the assistant: the alert under the panel (discard dialog's pattern).
      name: "connectError",
      prepare: async (page: Page): Promise<void> => {
        await blankAccount(page);
        await page.getByRole("radio", { name: CONNECT_CARD }).check();
        await page.getByTestId(SUBMIT_ID).click();
        await expect(page.getByTestId(CONNECT_PANEL_ID)).toHaveAttribute("aria-invalid", "true");
      },
    },
    {
      // A CV-only paste on an empty account: the refusal names the missing preferences.
      name: "pasteRefused",
      prepare: async (page: Page): Promise<void> => {
        await blankAccount(page);
        await page.getByRole("radio", { name: PASTE_CARD }).check();
        await page.getByLabel("Your profile as JSON").fill(
          JSON.stringify({
            schema: "profile.v1",
            target_titles: ["Backend Engineer"],
            skills: [{ name: "Go" }],
            languages: [{ code: "es", level: "native" }],
          }),
        );
        await page.getByTestId(SUBMIT_ID).click();
        await expect(page.getByTestId("profile-issues")).toBeVisible();
      },
    },
    ...(["es", "pt"] as const).flatMap((locale) => localizedPromptStates(locale)),
    {
      name: "pasteSelected",
      prepare: async (page: Page): Promise<void> => {
        await blankAccount(page);
        await page.getByRole("radio", { name: PASTE_CARD }).check();
        await expect(page.getByRole("radio", { name: PASTE_CARD })).toBeChecked();
      },
    },
  ],
};

export default row;

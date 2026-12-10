import { expect, type Locator, type Page, type Request } from "@playwright/test";

import type { ScreenRow } from "../lib/rows";

// docs/design/pages/ConnectAI.dc.html. This file also holds the helpers the four dialog rows share (token-create,
// token-shown, token-revoke, setup-steps): loadRows() only needs a default export, so named exports are free.

export const CONNECT_ROUTE = "/en/connect";

/** The name TokenCreate.dc.html / TokenShown.dc.html show typed in the field. */
export const DESIGN_TOKEN_NAME = "Claude Desktop on my laptop";

/**
 * The design draws each dialog on a page of its own, over the scrim only. A full-page capture of the built page would
 * show the Connect page below the dialog (and cut a full-screen phone dialog off at the viewport), so grow the
 * viewport to the dialog's content height, scroll to the top and hide the page: the capture is the dialog over its
 * scrim, at its full height. Evidence only; nothing the user sees changes.
 */
export async function fitDialog(page: Page): Promise<void> {
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible();
  const size = page.viewportSize();
  if (!size) return;
  const needed = await dialog.evaluate((node) => Math.ceil(node.scrollHeight + node.getBoundingClientRect().top) + 8);
  const height = Math.max(size.height, needed);
  await page.setViewportSize({ width: size.width, height });
  // Hide the rest of the page: everything in <body> but the dialog and its scrim (two siblings of the portal).
  await page.evaluate(() => {
    window.scrollTo(0, 0);
    const dialogNode = document.querySelector('[role="dialog"]');
    for (const child of Array.from(document.body.children)) {
      const isDialogPart = child.contains(dialogNode) || child.getAttribute("data-state") === "open";
      if (child instanceof HTMLElement && !isDialogPart) child.style.display = "none";
    }
  });
}

export async function openCreate(page: Page, name: string = DESIGN_TOKEN_NAME): Promise<void> {
  await page.getByTestId("token-create-trigger").click();
  await page.getByTestId("token-name").fill(name);
}

/** Opens the creation dialog, submits the design's name and waits for the "Copy your token" dialog. */
export async function createToken(page: Page): Promise<void> {
  await openCreate(page);
  await page.getByTestId("token-submit").click();
  await expect(page.getByTestId("token-value")).toBeVisible();
}

export interface HitArea {
  /** Contiguous width and height, in CSS px, around the element's centre where a pointer lands on the element. */
  readonly width: number;
  readonly height: number;
  /** Where the hit area starts and ends on the vertical axis (viewport px), for neighbours that must touch. */
  readonly top: number;
  readonly bottom: number;
}

/**
 * The REAL hit area of a control: walk out from its centre in half-pixel steps with `document.elementFromPoint` and
 * count how far a pointer still lands on the control (or something inside it). A box size is not a tap area: a pseudo
 * element can enlarge it, and a neighbour that overlaps it can shrink it. At most 40 px each way is probed.
 */
export async function hitArea(locator: Locator): Promise<HitArea> {
  return locator.evaluate((el) => {
    // Centre it: at the edge of the viewport the sticky header or the phone tab bar would cover part of it.
    el.scrollIntoView({ block: "center" });
    const box = el.getBoundingClientRect();
    const cx = box.left + box.width / 2;
    const cy = box.top + box.height / 2;
    const lands = (x: number, y: number): boolean => {
      const hit = document.elementFromPoint(x, y);
      return hit !== null && (hit === el || el.contains(hit));
    };
    const reach = (dx: number, dy: number): number => {
      let steps = 0;
      while (steps < 80 && lands(cx + dx * (steps + 1) * 0.5, cy + dy * (steps + 1) * 0.5)) steps += 1;
      return steps * 0.5;
    };
    const up = reach(0, -1);
    const down = reach(0, 1);
    return { width: reach(-1, 0) + reach(1, 0), height: up + down, top: cy - up, bottom: cy + down };
  });
}

/** Tabs forward `presses` times, then back `presses` times; fails the first time the focus is outside the dialog. */
export async function expectFocusTrapped(page: Page, presses: number): Promise<void> {
  const dialog = page.getByRole("dialog");
  for (const key of ["Tab", "Shift+Tab"]) {
    for (let i = 0; i < presses; i += 1) {
      await page.keyboard.press(key);
      expect(await dialog.evaluate((node) => node.contains(document.activeElement)), `${key} #${String(i + 1)}`).toBe(
        true,
      );
    }
  }
}

/** Replaces navigator.clipboard (a plain context has none to copy to) and records what was written. */
export async function stubClipboard(page: Page): Promise<() => Promise<string[]>> {
  await page.addInitScript(() => {
    const written: string[] = [];
    Object.defineProperty(window, "__copied", { value: written });
    Object.defineProperty(navigator, "clipboard", {
      value: {
        writeText: (text: string): Promise<void> => {
          written.push(text);
          return Promise.resolve();
        },
      },
      configurable: true,
    });
  });
  return () => page.evaluate(() => (window as unknown as { __copied: string[] }).__copied);
}

/**
 * Everything a secret could leak into, read back after a flow: both storages, the URL, the cookies, the DOM and every
 * console line or page error seen so far, and every request the page has made (URL, headers and body). Returns the
 * places that contain `secret` (empty when it never left). A response is not a request: the create call's own response
 * carries the token to the page, which is how it got there.
 */
export async function leaksOf(
  page: Page,
  secret: string,
  consoleLines: readonly string[],
  requests: readonly Request[],
): Promise<string[]> {
  const found: string[] = [];
  const inPage = await page.evaluate((needle) => {
    const holds = (store: Storage): boolean =>
      Array.from({ length: store.length }, (_, i) => store.key(i) ?? "").some(
        (key) => key.includes(needle) || (store.getItem(key) ?? "").includes(needle),
      );
    const stores = [holds(localStorage), holds(sessionStorage)];
    return { local: stores[0], session: stores[1], dom: document.documentElement.innerHTML.includes(needle) };
  }, secret);
  if (inPage.local) found.push("localStorage");
  if (inPage.session) found.push("sessionStorage");
  if (inPage.dom) found.push("DOM");
  if (page.url().includes(secret)) found.push("URL");
  if ((await page.context().cookies()).some((cookie) => cookie.value.includes(secret) || cookie.name.includes(secret)))
    found.push("cookies");
  if (consoleLines.some((line) => line.includes(secret))) found.push("console");
  const sent = await Promise.all(
    requests.map(
      async (request) => `${request.url()}\n${JSON.stringify(await request.allHeaders())}\n${request.postData() ?? ""}`,
    ),
  );
  if (sent.some((text) => text.includes(secret))) found.push("requests");
  return found;
}

/** Every request the page makes from now on (kept as `Request` objects: headers are read when `leaksOf` asks). */
export function recordRequests(page: Page): Request[] {
  const requests: Request[] = [];
  page.on("request", (request) => requests.push(request));
  return requests;
}

/** Collects console output and page errors, as text, for `leaksOf`. */
export function recordConsole(page: Page): string[] {
  const lines: string[] = [];
  page.on("console", (message) => lines.push(message.text()));
  page.on("pageerror", (error) => lines.push(error.message));
  return lines;
}

/** The computed background of the dialog's scrim (the open overlay, the one `data-state` element that is not the dialog). */
export async function scrimColor(page: Page): Promise<string> {
  return page.evaluate(() => {
    const overlay = Array.from(document.querySelectorAll<HTMLElement>('[data-state="open"]')).find(
      (el) => el.getAttribute("role") === null && getComputedStyle(el).position === "fixed",
    );
    if (!overlay) throw new Error("no open scrim");
    return getComputedStyle(overlay).backgroundColor;
  });
}

/** The computed `rgb()` of a `colors.css` variable in the page's current theme (a probe element, not a literal). */
export async function cssColor(page: Page, variable: string): Promise<string> {
  return page.evaluate((name) => {
    const probe = document.createElement("span");
    probe.style.color = `var(${name})`;
    document.body.append(probe);
    const value = getComputedStyle(probe).color;
    probe.remove();
    return value;
  }, variable);
}

function channels(color: string): [number, number, number] {
  const match = /rgba?\((\d+)[ ,]+(\d+)[ ,]+(\d+)/.exec(color);
  if (!match) throw new Error(`not an rgb() colour: ${color}`);
  return [Number(match[1]), Number(match[2]), Number(match[3])];
}

function luminance(color: string): number {
  const [r, g, b] = channels(color).map((value) => {
    const c = value / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  }) as [number, number, number];
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG contrast ratio of two computed `rgb()` colours. */
export function contrastRatio(foreground: string, background: string): number {
  const [light, dark] = [luminance(foreground), luminance(background)].sort((x, y) => y - x) as [number, number];
  return (light + 0.05) / (dark + 0.05);
}

/** Computed style values of one element, by CSS property name. */
export async function styleOf<K extends string>(locator: Locator, ...props: K[]): Promise<Record<K, string>> {
  return locator.evaluate((el, names) => {
    const style = getComputedStyle(el);
    return Object.fromEntries(names.map((name) => [name, style.getPropertyValue(name)]));
  }, props) as Promise<Record<K, string>>;
}

/**
 * WCAG 2.5.3 Label in Name: every control in `scope` whose accessible name is set with `aria-label` must contain the
 * text drawn on it. Returns the offenders (empty when the names are fine).
 */
export async function labelInNameOffenders(scope: Locator): Promise<string[]> {
  return scope.evaluate((root) => {
    const bad: string[] = [];
    for (const el of root.querySelectorAll<HTMLElement>("button, a[href], [role=tab], [role=button]")) {
      const label = el.getAttribute("aria-label");
      const text = (el.innerText || "").replace(/\s+/g, " ").trim().toLowerCase();
      if (label !== null && text !== "" && !label.toLowerCase().includes(text)) bad.push(`${text} -> ${label}`);
    }
    return bad;
  });
}

const row: ScreenRow = {
  screen: "connect",
  design: "ConnectAI.dc.html",
  checklist: "ConnectAI.md",
  reference: "ConnectAI.png",
  route: CONNECT_ROUTE,
  states: [
    { name: "default" },
    {
      // v0-40: the "Run your own agent" section (no render draws it), scrolled into view.
      name: "agent",
      prepare: async (page: Page): Promise<void> => {
        await page.locator("#agent").scrollIntoViewIfNeeded();
        await expect(page.getByRole("heading", { name: "Run your own agent" })).toBeVisible();
      },
    },
  ],
};

export default row;

/**
 * A dialog button is drawn 48 px high (`min-height: 48px`, padding 13, 15 px text at the design's `normal` line height).
 * The site's base line height is 1.5 until WP15 moves it to `normal`, which makes the text line 22.5 px and the button
 * 50.5 px. Both are accepted here; anything under 48 or over 51 means the button changed.
 */
export function expectDialogButtonHeight(height: number | undefined): void {
  expect(height).toBeGreaterThanOrEqual(48);
  expect(height).toBeLessThanOrEqual(51);
}

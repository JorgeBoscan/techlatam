import { expect, test } from "@playwright/test";

import { expectNoAccessibilityViolations, expectNoHorizontalPageScroll } from "../../helpers";
import { CONNECT_ROUTE, contrastRatio, cssColor, hitArea, labelInNameOffenders, styleOf } from "../rows/connect";

// Interactions and must-match measurements of docs/design/pages/ConnectAI.dc.html on the built page.
const SECTIONS = [
  ["quick", "Quick start"],
  ["tokens", "Your tokens"],
  ["tools", "Tools and prompts"],
  ["source", "The source object"],
  ["limits", "Limits"],
] as const;

test.beforeEach(async ({ page }) => {
  await page.goto(CONNECT_ROUTE);
  // The page while the session loads has its own heading (v1-28): read the page once it has settled.
  await expect(page.getByTestId("token-create-trigger")).toBeVisible();
});

test("the docs nav lists the five sections and each link jumps to its own", async ({ page }) => {
  const nav = page.getByRole("navigation", { name: "On this page" });
  await expect(nav.getByRole("link")).toHaveText(SECTIONS.map(([, label]) => label));
  await expect(nav).toContainText("Docs");
  for (const [id, label] of SECTIONS) {
    await nav.getByRole("link", { name: label }).click();
    await expect(page).toHaveURL((url) => url.hash === `#${id}`);
    await expect(page.locator(`#${id} h2`)).toBeInViewport();
    // The link of the section the visitor is in is the one on `panel`.
    await expect(nav.getByRole("link", { name: label })).toHaveAttribute("aria-current", "location");
    await expect(nav.locator('[aria-current="location"]')).toHaveCount(1);
  }
});

test("the 'Run your own agent' section links the agent repository and shows the install line", async ({ page }) => {
  const section = page.locator("#agent");
  await section.scrollIntoViewIfNeeded();
  await expect(section.getByRole("heading", { name: "Run your own agent" })).toBeVisible();
  await expect(section.getByTestId("agent-install")).toHaveText(
    "uv tool install git+https://github.com/JorgeBoscan/techlatam-agent",
  );
  const link = section.getByRole("link", { name: /techlatam-agent on GitHub/ });
  await expect(link).toHaveAttribute("href", "https://github.com/JorgeBoscan/techlatam-agent");
  expect((await link.boundingBox())?.height).toBeGreaterThanOrEqual(44);
});

test("the docs nav is a 240 px column beside the content on desktop and stacks above it on phone", async ({
  page,
}, testInfo) => {
  const nav = await page.getByRole("navigation", { name: "On this page" }).boundingBox();
  const article = await page.locator("article").boundingBox();
  if (!nav || !article) throw new Error("nav and article must be laid out");
  if (testInfo.project.name === "phone") {
    expect(nav.y + nav.height).toBeLessThanOrEqual(article.y);
  } else {
    expect(nav.width).toBeLessThanOrEqual(240);
    expect(nav.x + nav.width).toBeLessThanOrEqual(article.x);
  }
});

test("the docs links are drawn at the design's size and their hit areas fill the gaps between them", async ({
  page,
}) => {
  const links = page.getByRole("navigation", { name: "On this page" }).getByRole("link");
  const areas = [];
  for (let i = 0; i < SECTIONS.length; i += 1) {
    const link = links.nth(i);
    const box = await link.boundingBox();
    const hit = await hitArea(link);
    // The 2 px gap of the design between two links belongs to one of them: the hit area is the box plus that gap.
    expect(hit.height).toBeGreaterThanOrEqual((box?.height ?? 0) + 1.5);
    // Under 44 px at every width: the design's size is kept on a phone too and the hit areas make up the difference.
    expect(box?.height ?? 0).toBeLessThan(44);
    areas.push(hit);
  }
  // Neighbours touch: one link's hit area ends where the next one's begins.
  for (const [i, area] of areas.slice(1).entries()) {
    expect(areas.at(i)?.bottom ?? 0).toBeGreaterThanOrEqual(area.top - 0.5);
  }
  const first = links.first();
  expect(await styleOf(first, "font-size", "border-top-left-radius", "padding-left", "padding-top")).toStrictEqual({
    "font-size": "14px",
    "border-top-left-radius": "6px",
    "padding-left": "10px",
    "padding-top": "8px",
  });
});

test("an elementFromPoint grid over the docs column finds no dead pixel between or around the links", async ({
  page,
}, testInfo) => {
  const nav = page.getByRole("navigation", { name: "On this page" });
  // Every half pixel from the first link's top to the last link's bottom, at three x positions across the links.
  const grid = await nav.evaluate((el) => {
    el.scrollIntoView({ block: "center" });
    const links = Array.from(el.querySelectorAll("a"));
    const first = links[0]?.getBoundingClientRect();
    const last = links.at(-1)?.getBoundingClientRect();
    if (!first || !last) throw new Error("the docs nav has no links");
    const owned = new Map<Element, number>();
    const dead: number[] = [];
    for (let y = first.top; y < last.bottom; y += 0.5) {
      for (const fraction of [0.1, 0.5, 0.9]) {
        const hit = document.elementFromPoint(first.left + first.width * fraction, y)?.closest("a");
        if (hit && links.includes(hit)) owned.set(hit, (owned.get(hit) ?? 0) + 1 / 6);
        else dead.push(y);
      }
    }
    // Hit-area height per link, in px: the half-pixel samples it owns (each sample is 0.5 px, read at three x).
    return { dead, links: links.map((a) => ({ box: a.getBoundingClientRect().height, hit: owned.get(a) ?? 0 })) };
  });
  await testInfo.attach("docs-link-hit-areas", { body: JSON.stringify(grid), contentType: "application/json" });
  expect(grid.dead).toStrictEqual([]);
  for (const [i, link] of grid.links.entries()) {
    expect(link.hit, `link ${String(i + 1)}`).toBeGreaterThanOrEqual(link.box - 0.5);
  }
});

test("every button of the page has a real tap area of at least 44 px", async ({ page }) => {
  const buttons = [
    page.getByTestId("setup-steps-trigger"),
    page.getByTestId("token-create-trigger"),
    page.locator('[data-testid^="token-revoke-"]').first(),
  ];
  for (const button of buttons) {
    const hit = await hitArea(button);
    expect(hit.height).toBeGreaterThanOrEqual(44);
    expect(hit.width).toBeGreaterThanOrEqual(44);
  }
  const [setup, create] = [await buttons[0]?.boundingBox(), await buttons[1]?.boundingBox()];
  // Drawn at 40 px, built at 44 (maintainer, 2026-12-04); radius 8, the design's.
  expect(setup?.height).toBe(44);
  expect(create?.height).toBe(44);
  expect(await styleOf(page.getByTestId("token-create-trigger"), "border-top-left-radius", "font-size")).toStrictEqual({
    "border-top-left-radius": "8px",
    "font-size": "14px",
  });
});

test("the phone layout switches at 640 / 641 px, not at 639 or 642", async ({ page }) => {
  const nav = page.getByRole("navigation", { name: "On this page" });
  const expected: [number, string, number][] = [
    [640, "30px", 16],
    [641, "34px", 24],
  ];
  for (const [width, h1Size, sidePadding] of expected) {
    await page.setViewportSize({ width, height: 900 });
    expect((await styleOf(page.locator("h1"), "font-size"))["font-size"]).toBe(h1Size);
    expect((await nav.boundingBox())?.x).toBe(sidePadding);
    await page.getByTestId("token-create-trigger").click();
    const dialog = page.getByRole("dialog");
    const box = await dialog.boundingBox();
    if (width === 640) {
      // Full screen: the viewport, no radius.
      expect(box).toMatchObject({ x: 0, y: 0, width: 640 });
      expect((await styleOf(dialog, "border-top-left-radius"))["border-top-left-radius"]).toBe("0px");
    } else {
      expect(box?.width).toBe(520);
      expect((await styleOf(dialog, "border-top-left-radius"))["border-top-left-radius"]).toBe("18px");
    }
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
  }
});

test("the tools table has a WRITE or READ badge, a mono name and a description per tool", async ({ page }) => {
  const rows = page.locator("#tools tbody tr");
  await expect(rows).toHaveCount(12);
  const tools = [
    ["WRITE", "set_profile"],
    ["WRITE", "set_preferences"],
    ["READ", "get_profile"],
    ["READ", "list_new_jobs"],
    ["READ", "search_jobs"],
    ["READ", "get_job"],
    ["WRITE", "update_job_status"],
    ["READ", "get_apply_kit"],
    ["WRITE", "report_job"],
    ["WRITE", "add_job"],
    ["PROMPT", "profile_from_cv"],
    ["PROMPT", "draft_application"],
  ] as const;
  for (const [i, [kind, name]] of tools.entries()) {
    const cells = rows.nth(i).getByRole("cell");
    await expect(cells.nth(0)).toHaveText(kind, { ignoreCase: true });
    await expect(cells.nth(1)).toHaveText(name);
  }
  const badge = rows.first().locator("span");
  expect(await styleOf(badge, "font-size", "font-weight", "border-top-left-radius", "text-transform")).toStrictEqual({
    "font-size": "11px",
    "font-weight": "700",
    "border-top-left-radius": "4px",
    "text-transform": "uppercase",
  });
  expect((await styleOf(rows.first().getByRole("cell").nth(1), "font-size"))["font-size"]).toBe("13px");
});

test("the tokens card lists name, created and last used with a Revoke button per row", async ({ page }) => {
  const card = page.locator("#tokens");
  await expect(card.getByRole("columnheader")).toHaveText(["Name", "Created", "Last used", "Actions"]);
  await expect(card.locator("tbody tr")).toHaveCount(2);
  await expect(card.getByRole("button", { name: /^Revoke / })).toHaveCount(2);
  expect(await styleOf(card, "border-top-left-radius", "padding-top", "padding-bottom")).toStrictEqual({
    "border-top-left-radius": "16px",
    "padding-top": "20px",
    "padding-bottom": "8px",
  });
});

test("the code block is ink with panel text, mono 13 px, radius 10, and passes AA in both themes", async ({ page }) => {
  const block = page.getByTestId("source-example");
  for (const scheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme: scheme });
    const style = await styleOf(block, "background-color", "color", "font-size", "border-top-left-radius");
    expect(style["background-color"]).toBe(await cssColor(page, "--color-text"));
    expect(style.color).toBe(await cssColor(page, "--color-panel"));
    expect(style["font-size"]).toBe("13px");
    expect(style["border-top-left-radius"]).toBe("10px");
    expect(contrastRatio(style.color, style["background-color"])).toBeGreaterThanOrEqual(4.5);
  }
  // A scrollable block takes keyboard focus so it can be scrolled without a mouse.
  await expect(block).toHaveAttribute("tabindex", "0");
});

test("no horizontal page scroll, controls named by their visible text, no accessibility violations", async ({
  page,
}) => {
  await expectNoHorizontalPageScroll(page);
  expect(await labelInNameOffenders(page.locator("article"))).toStrictEqual([]);
  await expectNoAccessibilityViolations(page);
  await page.emulateMedia({ colorScheme: "dark" });
  await expectNoAccessibilityViolations(page);
});

// The Quality page (v1-35 FR-007/FR-008) in a real browser, against the built static export: no horizontal page scroll
// at phone and desktop, the numbers equal the newest committed `evals/*.json` (read here from the file, not from the
// page's own loader), the footer link reaches the page, a 44 px target for every link, and no job text.
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { expect, test } from "@playwright/test";

import { expectNoHorizontalPageScroll, expectTouchTargets } from "../helpers";

interface Release {
  features: { work_mode: { accuracy: number } };
  country_accuracy: number;
  ranking: { sales_mx: { ndcg_at_10: number; top10: string[] } };
}

const EVALS = join(process.cwd(), "..", "evals");
const newestVersion = readdirSync(EVALS)
  .map((name) => /^(\d+)\.(\d+)\.(\d+)\.json$/u.exec(name))
  .filter((m) => m !== null)
  .map((m) => ({ name: m[0], parts: m.slice(1).map(Number) }))
  .sort((a, b) => a.parts.reduce((d, p, i) => d || p - (b.parts.at(i) ?? 0), 0))
  .at(-1)?.name;
if (newestVersion === undefined) throw new Error("evals/ has no release file");
// eslint-disable-next-line security/detect-non-literal-fs-filename -- newestVersion is a file name read from the evals folder.
const newest = JSON.parse(readFileSync(join(EVALS, newestVersion), "utf8")) as Release;

const percent = (v: number): string =>
  new Intl.NumberFormat("en", { style: "percent", minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(v);

test("shows the newest file's numbers: one metric from each group", async ({ page }) => {
  await page.goto("/en/quality");
  await expect(page.locator("main").getByRole("heading", { level: 1, name: "Quality numbers" })).toBeVisible();
  // The AI card repeats the Ranking rows' names, so the ranking row is looked up inside the Ranking card only.
  const rankingCard = page
    .locator("main section")
    .filter({ has: page.getByRole("heading", { name: "Ranking", exact: true }) });
  const row = (label: string, metric: string) =>
    page
      .locator("main")
      .getByRole("listitem")
      .filter({ hasText: `${label} · ${metric}` });
  await expect(row("Work mode", "accuracy")).toContainText(percent(newest.features.work_mode.accuracy));
  await expect(row("Country eligibility", "accuracy")).toContainText(percent(newest.country_accuracy));
  await expect(rankingCard.getByRole("listitem").filter({ hasText: "Sales, Mexico · NDCG at 10" })).toContainText(
    percent(newest.ranking.sales_mx.ndcg_at_10),
  );
});

test("no horizontal page scroll, in every language", async ({ page }) => {
  for (const locale of ["en", "es", "pt"]) {
    await page.goto(`/${locale}/quality`);
    await expect(page.locator("main h1")).toBeVisible();
    await expectNoHorizontalPageScroll(page);
  }
});

test("every link and control is a 44 px target", async ({ page }) => {
  await page.goto("/en/quality");
  await expectTouchTargets(page, "main a, footer a");
});

test("the Coverage page's link reaches the page", async ({ page }) => {
  await page.goto("/en/coverage");
  const link = page.locator("main").getByRole("link", { name: "How accurately we read these jobs" });
  await link.click();
  await expect(page).toHaveURL(/\/en\/quality$/u);
  await expect(page.locator("main").getByRole("heading", { level: 1, name: "Quality numbers" })).toBeVisible();
});

test("shows no job text: no job id, no job link", async ({ page }) => {
  await page.goto("/en/quality");
  const text = await page.locator("main").innerText();
  for (const id of newest.ranking.sales_mx.top10) expect(text).not.toContain(id);
  expect(text).not.toMatch(/role #\d+/u);
  const hrefs = await page.locator("main a[href]").evaluateAll((els) => els.map((el) => el.getAttribute("href") ?? ""));
  for (const href of hrefs) expect(href).not.toMatch(/\/(jobs|today|applications)(\/|$)/u);
});

test("each sparkline has a text alternative naming its releases", async ({ page }) => {
  await page.goto("/en/quality");
  const charts = page.locator("main").getByRole("img", { name: /through \d+\.\d+\.\d+/u });
  expect(await charts.count()).toBeGreaterThan(20);
  await expect(page.locator("main svg[role='img']").first()).toHaveAttribute("aria-label", /: [\d.]+%/u);
});

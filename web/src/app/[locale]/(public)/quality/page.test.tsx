import { readFileSync } from "node:fs";
import { join } from "node:path";

import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { t, tOptional } from "@/i18n/dictionaries";
import { formatNumber } from "@/i18n/format";
import { type Locale, SUPPORTED_LOCALES } from "@/i18n/locales";
import { buildQuality, quality } from "@/lib/quality/quality-source";

import { QualityPageContent } from "./content";

// The build test of the Quality page (SC-003): the numbers on the page are the committed file's, in all three
// languages; every key of the newest release has a label in each; the change never relies on color alone; the sparkline
// has a text alternative; and nothing but aggregates reaches the page. No @testing-library/jest-dom: plain queries.

const data = quality();
// eslint-disable-next-line security/detect-non-literal-fs-filename -- the path is the evals folder and the loader's own version.
const newest = JSON.parse(readFileSync(join(process.cwd(), "..", "evals", `${data.current}.json`), "utf8")) as {
  features: { work_mode: { accuracy: number } };
  country_accuracy: number;
  ranking: { sales_mx: { ndcg_at_10: number; top10: string[] } };
};

const pct = (locale: Locale, value: number): string =>
  formatNumber(locale, value, { style: "percent", minimumFractionDigits: 1, maximumFractionDigits: 1 });

function renderPage(locale: Locale, view = data): HTMLElement {
  return render(<QualityPageContent locale={locale} data={view} />).container;
}

/** The list item whose text starts with this label and metric. */
function rowOf(container: HTMLElement, label: string, metric: string): HTMLElement {
  const li = [...container.querySelectorAll("li")].find((item) => item.textContent.startsWith(`${label} · ${metric}`));
  if (li === undefined) throw new Error(`no row "${label} · ${metric}"`);
  return li;
}

describe.each(SUPPORTED_LOCALES)("QualityPageContent in %s", (locale) => {
  it("shows the newest file's number for one metric of each group", () => {
    const container = renderPage(locale);
    const m = (key: "accuracy" | "ndcg_at_10"): string => t(locale, "quality", `metrics.${key}`);
    const mode = rowOf(container, t(locale, "quality", "fields.work_mode"), m("accuracy"));
    expect(mode.textContent).toContain(pct(locale, newest.features.work_mode.accuracy));
    const country = rowOf(container, t(locale, "quality", "fields.country"), m("accuracy"));
    expect(country.textContent).toContain(pct(locale, newest.country_accuracy));
    const sales = rowOf(container, t(locale, "quality", "personas.sales_mx"), m("ndcg_at_10"));
    expect(sales.textContent).toContain(pct(locale, newest.ranking.sales_mx.ndcg_at_10));
  });

  it("has a label for every field, region and persona of the newest release", () => {
    for (const row of [...data.parser, ...data.eligibility, ...data.ranking]) {
      expect(tOptional(locale, "quality", row.labelKey), `${locale}: ${row.labelKey}`).toBeDefined();
    }
  });

  it("opens with the invented-jobs note, three cards, the release list and the measured line", () => {
    renderPage(locale);
    expect(screen.getByRole("heading", { level: 1, name: t(locale, "quality", "heading") })).toBeDefined();
    expect(screen.getByText(t(locale, "quality", "note"))).toBeDefined();
    for (const group of ["parser", "eligibility", "ranking"] as const) {
      expect(
        screen.getByRole("heading", { level: 2, name: t(locale, "quality", `groups.${group}.heading`) }),
      ).toBeDefined();
    }
    const releases = screen.getByRole("list", { name: t(locale, "quality", "releases.label") });
    expect(
      within(releases)
        .getAllByRole("listitem")
        .map((li) => li.textContent),
    ).toEqual(data.releases);
    expect(screen.getByText("make eval").tagName).toBe("CODE");
  });

  it("carries the direction in words and an arrow, and every sparkline has a text alternative", () => {
    const view = buildQuality([
      { name: "1.0.0.json", data: { features: { seniority: { accuracy: 0.9, unknown_share: 0.2 } } } },
      { name: "1.1.0.json", data: { features: { seniority: { accuracy: 0.95, unknown_share: 0.3 } } } },
    ]);
    const container = renderPage(locale, view);
    const accuracy = rowOf(
      container,
      t(locale, "quality", "fields.seniority"),
      t(locale, "quality", "metrics.accuracy"),
    );
    expect(accuracy.textContent).toContain(t(locale, "quality", "change.better"));
    expect(accuracy.querySelector("svg[aria-hidden='true']")).not.toBeNull();
    // Unknown share rose: worse, though the number went up.
    const unknown = rowOf(
      container,
      t(locale, "quality", "fields.seniority"),
      t(locale, "quality", "metrics.unknown_share"),
    );
    expect(unknown.textContent).toContain(t(locale, "quality", "change.worse"));
    const chart = accuracy.querySelector("svg[role='img']");
    expect(chart?.getAttribute("aria-label")).toContain(`1.0.0: ${pct(locale, 0.9)}, 1.1.0: ${pct(locale, 0.95)}`);
    for (const svg of container.querySelectorAll("svg[role='img']")) {
      expect((svg.getAttribute("aria-label") ?? "").length).toBeGreaterThan(0);
    }
  });

  it("shows a dash and says so when there is no earlier release", () => {
    const view = buildQuality([{ name: "1.0.0.json", data: { country_accuracy: 0.9 } }]);
    const container = renderPage(locale, view);
    const country = rowOf(container, t(locale, "quality", "fields.country"), t(locale, "quality", "metrics.accuracy"));
    expect(country.textContent).toContain("—");
    expect(country.textContent).toContain(t(locale, "quality", "change.none"));
  });

  it("holds aggregates only: no job id, and the only links are the trail and the README", () => {
    const container = renderPage(locale);
    for (const id of newest.ranking.sales_mx.top10) expect(container.textContent).not.toContain(id);
    const hrefs = [...container.querySelectorAll("a")].map((a) => a.getAttribute("href"));
    expect(hrefs).toEqual([`/${locale}`, "https://github.com/JorgeBoscan/techlatam#quality-numbers"]);
  });
});

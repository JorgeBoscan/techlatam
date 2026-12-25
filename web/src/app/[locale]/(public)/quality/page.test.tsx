import { readFileSync } from "node:fs";
import { join } from "node:path";

import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { t, tOptional } from "@/i18n/dictionaries";
import { formatDate, formatNumber } from "@/i18n/format";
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

// A newest release with a recorded AI comparison: sales_mx AI above the rules on p@10, below on NDCG@10, and a job id
// the page must never print (the AI figures are aggregates, C-004).
function aiView(overrides: Record<string, unknown> = {}): typeof data {
  const ai = {
    model: "openai/gpt-6-luna",
    model_display: "GPT Luna",
    recorded: "2026-12-24",
    usd_per_ranking: 0.0017,
    cost_source: "realsize",
    rules_pool_current: true,
    personas: { sales_mx: { p_at_10: 0.9, ndcg_at_10: 0.6, top10: ["job-secret-42"], failed_runs: 0 } },
    ...overrides,
  };
  return buildQuality([
    {
      name: "1.0.0.json",
      data: { ranking: { sales_mx: { p_at_10: 0.7, ndcg_at_10: 0.8, top10: ["job-secret-42"] } }, ai_ranking: ai },
    },
  ]);
}

const FAILED_CALLS_INCLUDED = new Map<Locale, string>([
  ["en", "failed calls included"],
  ["es", "incluidas las llamadas fallidas"],
  ["pt", "incluindo as chamadas que falharam"],
]);

const aiHeading = (locale: Locale): string => t(locale, "quality", "ai.heading");

describe.each(SUPPORTED_LOCALES)("AI card in %s", (locale) => {
  it("shows both figures and the difference as an arrow, points and a word, per persona and metric", () => {
    const container = renderPage(locale, aiView());
    expect(screen.getByRole("heading", { level: 2, name: aiHeading(locale) })).toBeDefined();
    const sales = t(locale, "quality", "personas.sales_mx");
    const p10 = rowOf(container, sales, t(locale, "quality", "metrics.p_at_10"));
    // The ranking card's row of the same label has the rules figure; the AI card's row is the second one.
    const rows = [...container.querySelectorAll("li")].filter((li) =>
      li.textContent.startsWith(`${sales} · ${t(locale, "quality", "metrics.p_at_10")}`),
    );
    expect(rows).toHaveLength(2);
    const aiRow = rows[1] as HTMLElement;
    expect(p10).toBeDefined();
    expect(aiRow.textContent).toContain(pct(locale, 0.7));
    expect(aiRow.textContent).toContain(pct(locale, 0.9));
    expect(aiRow.textContent).toContain(t(locale, "quality", "change.better"));
    expect(aiRow.querySelector("svg[aria-hidden='true']")).not.toBeNull();
    const ndcgRows = [...container.querySelectorAll("li")].filter((li) =>
      li.textContent.startsWith(`${sales} · ${t(locale, "quality", "metrics.ndcg_at_10")}`),
    );
    const worse = ndcgRows[1] as HTMLElement;
    expect(worse.textContent).toContain(t(locale, "quality", "change.worse"));
    expect(worse.querySelector("svg[aria-hidden='true']")).not.toBeNull();
    // Screen readers get a name for each figure, the header row being hidden from them.
    for (const key of ["rules", "ai", "difference"] as const) {
      const label = t(locale, "quality", `ai.columns.${key}`);
      expect(aiRow.textContent).toContain(`${label}: `);
    }
  });

  it("ends with the cost per ranking, the model's display name and the recording date", () => {
    const container = renderPage(locale, aiView());
    const cost = formatNumber(locale, 0.0017, { minimumFractionDigits: 4, maximumFractionDigits: 4 });
    const date = formatDate(locale, new Date("2026-12-24T00:00:00Z"), { dateStyle: "medium", timeZone: "UTC" });
    const footer = t(locale, "quality", "ai.footer", { cost, model: "GPT Luna", date }).replace(/\s/gu, " ");
    expect(screen.getByText(footer)).toBeDefined();
    expect(container.textContent).not.toContain(t(locale, "quality", "ai.earlier"));
    expect(container.textContent).not.toContain("openai/gpt-6-luna");
    // The site's money convention: "US$" before the locale-formatted number, never the code "USD".
    expect(container.textContent).toContain(`US$${cost}`);
    expect(container.textContent).not.toContain("USD");
    // The cost is a mean over every request, failed calls included: the label must say so, in each language.
    expect(container.textContent).toContain(FAILED_CALLS_INCLUDED.get(locale));
  });

  it("says when the cost is from the test set, and when the recording is against earlier rules", () => {
    renderPage(locale, aiView({ cost_source: "test_set", rules_pool_current: false }));
    const footer = t(locale, "quality", "ai.footerTestSet", { cost: "COST", model: "GPT Luna", date: "DATE" });
    const [before = "", after = ""] = footer.split("COST");
    const text = [...document.querySelectorAll("p")].map((p) => p.textContent.replace(/\s/gu, " "));
    expect(text.some((p) => p.startsWith(before) && p.includes(after.split("DATE")[0] ?? ""))).toBe(true);
    expect(screen.getByText(t(locale, "quality", "ai.earlier"))).toBeDefined();
  });

  it("keeps the card with one line when no AI comparison is recorded, for null and for a missing key", () => {
    for (const extra of [{ ai_ranking: null, ai_ranking_absent: "no recording" }, {}]) {
      const view = buildQuality([{ name: "1.0.0.json", data: { country_accuracy: 0.9, ...extra } }]);
      const { container, unmount } = render(<QualityPageContent locale={locale} data={view} />);
      expect(screen.getByRole("heading", { level: 2, name: aiHeading(locale) })).toBeDefined();
      expect(screen.getByText(t(locale, "quality", "ai.empty"))).toBeDefined();
      expect(container.textContent).not.toContain("no recording");
      unmount();
    }
  });

  it("holds no job id or model name that is not display text", () => {
    const container = renderPage(locale, aiView());
    expect(container.textContent).not.toContain("job-secret-42");
  });
});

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

import { describe, expect, it } from "vitest";

import { buildQuality, compareVersions, type EvalFile, loadEvalFiles } from "./quality-source";

function file(version: string, overrides: Record<string, unknown> = {}): EvalFile {
  return {
    name: `${version}.json`,
    data: {
      features: { work_mode: { accuracy: 0.9, unknown_share: 0.5 }, red_flags: { accuracy: 1, unknown_share: null } },
      requirements: { tz_window: { accuracy: 0.8, unknown_share: 0.2 } },
      country_accuracy: 0.95,
      regions: [{ name: "LATAM", precision: 1, recall: 0.5 }],
      ranking: { sales_mx: { p_at_10: 0.7, ndcg_at_10: 0.8, relevant: 9, top10: ["j001"] } },
      ...overrides,
    },
  };
}

describe("compareVersions", () => {
  it("orders by semver, not as text", () => {
    expect(["1.10.0", "1.9.6", "1.2.0"].sort(compareVersions)).toEqual(["1.2.0", "1.9.6", "1.10.0"]);
  });
});

describe("buildQuality", () => {
  it("puts 1.10.0 after 1.9.6 and makes the newest file current", () => {
    const view = buildQuality([file("1.10.0"), file("1.9.6")]);
    expect(view.releases).toEqual(["1.9.6", "1.10.0"]);
    expect(view.current).toBe("1.10.0");
  });

  it("reads a missing field as null", () => {
    const view = buildQuality([file("1.0.0", { country_accuracy: undefined }), file("1.0.1")]);
    const country = view.eligibility.find((r) => r.key === "country");
    expect(country?.history).toEqual([null, 0.95]);
    expect(country?.previous).toBeNull();
  });

  it("has no previous value when there is only one file", () => {
    const view = buildQuality([file("1.0.0")]);
    expect(view.parser.every((r) => r.previous === null)).toBe(true);
    expect(view.parser[0]?.current).toBeCloseTo(0.9);
  });

  it("gives parser rows both accuracy and unknown share, with unknown share marked higher-is-worse", () => {
    const view = buildQuality([
      file("1.0.0"),
      file("1.0.1", { features: { work_mode: { accuracy: 0.95, unknown_share: 0.4 } } }),
    ]);
    const accuracy = view.parser.find((r) => r.key === "work_mode" && r.metric === "accuracy");
    const unknown = view.parser.find((r) => r.key === "work_mode" && r.metric === "unknown_share");
    expect(accuracy).toMatchObject({ current: 0.95, previous: 0.9, higherIsWorse: false });
    expect(unknown).toMatchObject({ current: 0.4, previous: 0.5, higherIsWorse: true });
  });

  it("groups regions, the country figure and personas", () => {
    const view = buildQuality([file("1.0.0")]);
    expect(view.eligibility.map((r) => `${r.key}:${r.metric}`)).toEqual([
      "country:accuracy",
      "LATAM:precision",
      "LATAM:recall",
    ]);
    expect(view.ranking.map((r) => `${r.key}:${r.metric}`)).toEqual(["sales_mx:p_at_10", "sales_mx:ndcg_at_10"]);
  });
});

const AI = {
  model: "openai/gpt-6-luna",
  model_display: "GPT Luna",
  recorded: "2026-12-24",
  effort: "none",
  runs_per_persona: 3,
  usd_per_ranking: 0.0017,
  cost_source: "realsize",
  rules_pool_current: true,
  personas: { sales_mx: { p_at_10: 0.9, ndcg_at_10: 0.6, failed_runs: 0 } },
};

describe("buildQuality AI comparison", () => {
  it("reads the AI figures against the rules, difference = AI minus rules", () => {
    const ai = buildQuality([file("1.0.0", { ai_ranking: AI })]).ai;
    expect(ai).toMatchObject({
      model: "openai/gpt-6-luna",
      modelDisplay: "GPT Luna",
      recorded: "2026-12-24",
      usdPerRanking: 0.0017,
      costSource: "realsize",
      rulesPoolCurrent: true,
    });
    const [p10, ndcg] = ai?.rows ?? [];
    expect(p10).toMatchObject({
      key: "sales_mx",
      labelKey: "personas.sales_mx",
      metric: "p_at_10",
      rules: 0.7,
      ai: 0.9,
    });
    expect(p10?.delta).toBeCloseTo(0.2);
    expect(ndcg).toMatchObject({ metric: "ndcg_at_10", rules: 0.8, ai: 0.6 });
    expect(ndcg?.delta).toBeCloseTo(-0.2);
  });

  it("is null for ai_ranking null, with the reason, and for a file with no key at all", () => {
    const absent = buildQuality([file("1.0.0", { ai_ranking: null, ai_ranking_absent: "no recording" })]);
    expect(absent.ai).toBeNull();
    expect(absent.aiAbsent).toBe("no recording");
    const none = buildQuality([file("1.0.0")]);
    expect(none.ai).toBeNull();
    expect(none.aiAbsent).toBeNull();
  });

  it("reads only the newest release: an older release's AI figures are not shown", () => {
    const view = buildQuality([file("1.0.0", { ai_ranking: AI }), file("1.0.1", { ai_ranking: null })]);
    expect(view.ai).toBeNull();
    expect(buildQuality([file("1.0.0"), file("1.0.1", { ai_ranking: AI })]).ai).not.toBeNull();
  });

  it("fails with the file name on a malformed ai_ranking", () => {
    for (const bad of [
      "nope",
      { ...AI, personas: { sales_mx: { p_at_10: "x", ndcg_at_10: 0.5 } } },
      { ...AI, cost_source: "?" },
    ]) {
      expect(() => buildQuality([file("1.0.1", { ai_ranking: bad })])).toThrow("1.0.1.json");
    }
  });
});

describe("loadEvalFiles", () => {
  it("fails the build with the file name on a malformed file", () => {
    expect(() => loadEvalFiles("/nonexistent-evals-dir")).toThrow();
    expect(() => buildQuality([{ name: "1.0.0.json", data: "nope" }])).toThrow("1.0.0.json");
  });
});

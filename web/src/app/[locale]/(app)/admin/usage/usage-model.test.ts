import { describe, expect, it } from "vitest";

import {
  barHeights,
  changeParts,
  directReferrer,
  errorRate,
  findHiddenK,
  funnelRows,
  hasValues,
  per100,
  ratioChange,
  retentionCell,
  retentionStrength,
  sortSourceValue,
  splitCountries,
  stepShare,
  type UsageOperations,
} from "./usage-model";

const series = (total: number | null, previous: number | null) => ({
  points: [],
  total,
  previous_total: previous,
  change: null,
});

describe("ratioChange", () => {
  it("is the relative change of two shown counts", () => {
    expect(ratioChange(120, 100)).toBeCloseTo(0.2);
  });
  it("is null when either side is hidden, missing or the previous is 0", () => {
    expect(ratioChange({ lt: 5 }, 100)).toBeNull();
    expect(ratioChange(100, { lt: 5 })).toBeNull();
    expect(ratioChange(100, null)).toBeNull();
    expect(ratioChange(100, 0)).toBeNull();
  });
});

describe("changeParts", () => {
  it("rounds a relative change to a whole percent with its arrow", () => {
    expect(changeParts(0.124, "pct")).toEqual({ arrow: "▲", value: 12 });
    expect(changeParts(-0.031, "pct")).toEqual({ arrow: "▼", value: 3 });
  });
  it("keeps one decimal for points", () => {
    expect(changeParts(-2.04, "pts")).toEqual({ arrow: "▼", value: 2 });
    expect(changeParts(1.26, "pts")).toEqual({ arrow: "▲", value: 1.3 });
  });
  it("has no arrow at zero and no parts for null", () => {
    expect(changeParts(0, "pct")).toEqual({ arrow: "", value: 0 });
    expect(changeParts(null, "pct")).toBeNull();
  });
});

describe("hasValues", () => {
  it("is false when every point is null and none carries lt", () => {
    expect(hasValues([{ date: "2026-12-01", value: null }])).toBe(false);
  });
  it("is true for a value, a zero or a hidden day", () => {
    expect(hasValues([{ date: "2026-12-01", value: 0 }])).toBe(true);
    expect(hasValues([{ date: "2026-12-01", value: null, lt: 5 }])).toBe(true);
  });
});

describe("barHeights", () => {
  it("scales to the largest value and gives null days and hidden days no bar", () => {
    const h = barHeights([
      { date: "a", value: 10 },
      { date: "b", value: 5 },
      { date: "c", value: null },
      { date: "d", value: null, lt: 5 },
      { date: "e", value: 0 },
    ]);
    expect(h).toEqual([100, 50, null, null, 0]);
  });
});

describe("errorRate", () => {
  const req = (api: number | null, mcp: number | null, e5: number | null, m5: number | null) =>
    ({
      api: series(api, api === null ? null : 10),
      mcp: series(mcp, mcp === null ? null : 10),
      api_errors_4xx: series(0, 0),
      api_errors_5xx: series(e5, 1),
      mcp_errors_4xx: series(0, 0),
      mcp_errors_5xx: series(m5, 1),
    }) as UsageOperations["requests"];
  it("is 5xx over all requests, as a percentage, with the previous one", () => {
    expect(errorRate(req(900, 100, 8, 2))).toEqual({ rate: 1, previous: 10 });
  });
  it("is null with no requests or a missing total", () => {
    expect(errorRate(req(0, 0, 0, 0)).rate).toBeNull();
    expect(errorRate(req(null, null, null, null)).rate).toBeNull();
  });
});

describe("directReferrer", () => {
  it("is visits minus every referrer row, with its previous derived the same way", () => {
    const rows = [
      { host: "a.com", visits: 30, previous: 20 },
      { host: "other", visits: 10, previous: null },
    ];
    const direct = directReferrer({ total: 100, previous_total: 80 }, rows);
    expect(direct).toEqual({ visits: 60, previous: 60 });
  });
  it("is never negative and null without a total", () => {
    expect(directReferrer({ total: 5, previous_total: null }, [{ visits: 9, previous: null }])).toEqual({
      visits: 0,
      previous: null,
    });
    expect(directReferrer({ total: null, previous_total: null }, [])).toEqual({ visits: null, previous: null });
  });
});

describe("splitCountries", () => {
  it("names the top rows and folds the rest and unknown into one Other row", () => {
    const rows = [
      { country: "BR", visits: 50, previous: 40 },
      { country: "MX", visits: 40, previous: null },
      { country: "AR", visits: 30, previous: 30 },
      { country: "unknown", visits: 4, previous: null },
      { country: "CL", visits: 3, previous: null },
    ];
    const { named, other } = splitCountries(rows, 2);
    expect(named.map((r) => r.country)).toEqual(["BR", "MX"]);
    expect(other).toEqual({ visits: 37, count: 3 });
  });
  it("has no Other row when nothing is left over", () => {
    expect(splitCountries([{ country: "BR", visits: 1, previous: null }], 6).other).toBeNull();
  });
});

describe("funnel", () => {
  it("measures bars against sign-ups and the % against the step before", () => {
    const rows = funnelRows({ signed_up: 100, onboarded: 80, first_saved: 40, first_applied: 10, first_mcp: 25 });
    expect(rows.map((r) => [r.key, r.bar, r.pct])).toEqual([
      ["signed_up", 1, null],
      ["onboarded", 0.8, 0.8],
      ["first_saved", 0.4, 0.5],
      ["first_applied", 0.1, 0.25],
      ["first_mcp", 0.25, 0.25],
    ]);
  });
  it("shows no bar and no % over a hidden cell, either side", () => {
    const rows = funnelRows({ signed_up: 100, onboarded: { lt: 5 }, first_saved: 4, first_applied: 1, first_mcp: 3 });
    const byKey = Object.fromEntries(rows.map((r) => [r.key, r]));
    expect(byKey["onboarded"]).toMatchObject({ bar: null, pct: null });
    expect(byKey["first_saved"]).toMatchObject({ pct: null });
    expect(byKey["first_mcp"]).toMatchObject({ bar: 0.03, pct: 0.03 });
  });
  it('draws no filled bar at 0 sign-ups, "Signed up" included', () => {
    const rows = funnelRows({ signed_up: 0, onboarded: 0, first_saved: 0, first_applied: 0, first_mcp: 0 });
    expect(rows.map((r) => r.bar)).toEqual([0, null, null, null, null]);
  });
  it("gives a hidden Signed up no bar", () => {
    const rows = funnelRows({ signed_up: { lt: 5 }, onboarded: 3, first_saved: 2, first_applied: 1, first_mcp: 1 });
    expect(rows.find((r) => r.key === "signed_up")?.bar).toBeNull();
  });
  it("stepShare needs two shown numbers and a non-zero whole", () => {
    expect(stepShare(1, 0)).toBeNull();
    expect(stepShare({ lt: 5 }, 10)).toBeNull();
    expect(stepShare(5, 10)).toBe(0.5);
  });
});

describe("retention", () => {
  it("is a share of the cohort size, null as a dash, hidden as the chip", () => {
    expect(retentionCell(100, 40)).toEqual({ kind: "share", share: 0.4 });
    expect(retentionCell(100, null)).toEqual({ kind: "none" });
    expect(retentionCell(100, { lt: 5 })).toEqual({ kind: "hidden", lt: 5 });
  });
  it("hides week 1 over a hidden cohort and dashes the later weeks", () => {
    expect(retentionCell({ lt: 5 }, 3, true)).toEqual({ kind: "hidden", lt: 5 });
    expect(retentionCell({ lt: 5 }, 3, false)).toEqual({ kind: "none" });
  });
  it("maps a share linearly to 20 to 50 % strength", () => {
    expect(retentionStrength(0)).toBeCloseTo(0.2);
    expect(retentionStrength(1)).toBeCloseTo(0.5);
    expect(retentionStrength(2)).toBeCloseTo(0.5);
  });
});

describe("source value", () => {
  const rows = [
    { source: "b", open: 100, saved: 10, applied: 5 },
    { source: "a", open: 50, saved: { lt: 5 }, applied: { lt: 5 } },
    { source: "c", open: 0, saved: 3, applied: 3 },
    { source: "d", open: 200, saved: 20, applied: 20 },
  ] as const;
  it("is applied per 100 open, null over a hidden applied or no open jobs", () => {
    expect(per100(rows[0])).toBe(5);
    expect(per100(rows[1])).toBeNull();
    expect(per100(rows[2])).toBeNull();
    expect(per100(rows[3])).toBe(10);
  });
  it("sorts high to low and low to high with hidden last either way, ties by name", () => {
    expect(sortSourceValue(rows, "per100", "desc").map((r) => r.source)).toEqual(["d", "b", "a", "c"]);
    expect(sortSourceValue(rows, "per100", "asc").map((r) => r.source)).toEqual(["b", "d", "a", "c"]);
    expect(sortSourceValue(rows, "saved", "desc").map((r) => r.source)).toEqual(["d", "b", "c", "a"]);
  });
});

describe("findHiddenK", () => {
  it("reads k from the first hidden figure anywhere in a response", () => {
    expect(findHiddenK({ a: [{ b: 3 }, { c: { lt: 5 } }] })).toBe(5);
    expect(findHiddenK({ points: [{ date: "d", value: null, lt: 7 }] })).toBe(7);
  });
  it("is undefined when nothing is hidden", () => {
    expect(findHiddenK({ a: [1, 2, { b: null }] })).toBeUndefined();
  });
});

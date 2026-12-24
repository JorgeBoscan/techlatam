import { describe, expect, it } from "vitest";

import { salaryScale } from "./salary-scale";

const band = (p25: number, p75: number) => ({ jobs: 10, p25, p50: (p25 + p75) / 2, p75 });
const ORDER = ["junior", "mid", "senior", "lead"];

describe("salaryScale", () => {
  it("draws the bands present, in seniority order, on one scale from the smallest p25 to the largest p75", () => {
    const { min, max, bars } = salaryScale({ senior: band(3000, 5000), junior: band(1000, 2000) }, ORDER);
    expect([min, max]).toEqual([1000, 5000]);
    expect(bars.map((b) => [b.key, b.start, b.end])).toEqual([
      ["junior", 0, 25],
      ["senior", 50, 100],
    ]);
  });

  it("never draws a band the file does not carry", () => {
    expect(salaryScale({ mid: band(1, 2) }, ORDER).bars.map((b) => b.key)).toEqual(["mid"]);
    expect(salaryScale({ nope: band(1, 2) }, ORDER).bars).toEqual([]);
  });

  it("fills the scale when every value is equal", () => {
    expect(salaryScale({ mid: band(2000, 2000) }, ORDER).bars[0]).toMatchObject({ start: 0, end: 100 });
  });
});

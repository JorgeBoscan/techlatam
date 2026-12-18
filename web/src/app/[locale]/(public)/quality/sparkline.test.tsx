import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { Sparkline } from "./sparkline";

const drawn = (values: (number | null)[]): string[] => {
  const { container } = render(<Sparkline values={values} label="x" />);
  return (container.querySelector("polyline")?.getAttribute("points") ?? "").split(" ").filter((p) => p !== "");
};

describe("Sparkline", () => {
  it("keeps only the ends of a flat run, so a long steady history stays small", () => {
    expect(drawn(Array.from({ length: 38 }, () => 1))).toHaveLength(2);
  });

  it("keeps the points around a change, so the line is the same as with every point", () => {
    // 5 steady, one step, 5 steady: the two ends, and the two points either side of the step.
    expect(drawn([1, 1, 1, 1, 1, 0.5, 0.5, 0.5, 0.5, 0.5])).toHaveLength(4);
  });

  it("skips a missing value and draws the rest", () => {
    expect(drawn([null, 0.5, 1])).toHaveLength(2);
  });
});

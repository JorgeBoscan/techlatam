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

  it("pins the points of a normal history (96 x 28, 3 px padding, the highest value at the top)", () => {
    expect(drawn([0, 0.5, 1])).toEqual(["3.0,25.0", "48.0,14.0", "93.0,3.0"]);
  });

  it("puts a single value in the middle", () => {
    expect(drawn([0.5])).toEqual(["48.0,14.0"]);
  });

  it("draws nothing when no release has a value: the same svg, no line, no dot, no non-finite number", () => {
    const { container } = render(<Sparkline values={[null, null, null]} label="no values" />);
    const svg = container.querySelector("svg");
    expect(svg?.getAttribute("role")).toBe("img");
    expect(svg?.getAttribute("aria-label")).toBe("no values");
    expect(svg?.getAttribute("width")).toBe("96");
    expect(svg?.getAttribute("height")).toBe("28");
    expect(container.querySelector("polyline")).toBeNull();
    expect(container.querySelector("circle")).toBeNull();
    expect(container.innerHTML).not.toMatch(/Infinity|NaN/);
  });
});

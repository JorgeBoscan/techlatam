import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { JobAnalysisBreakdown } from "./job-analysis-breakdown";

const ANALYSIS = {
  score: 82,
  confidence: "high",
  why: "Matches the role.",
  breakdown: { skills_match: 0.8, location_fit: 0.5 },
};

describe("JobAnalysisBreakdown (JobDetail.dc.html, the analysis bars)", () => {
  it("draws one row per component, in sentence case, with its value", () => {
    render(<JobAnalysisBreakdown analysis={ANALYSIS} locale="en" />);
    expect(screen.getByText("skills match")).toBeTruthy();
    expect(screen.getByText("80%")).toBeTruthy();
    expect(screen.getByText("location fit")).toBeTruthy();
    expect(screen.getByText("50%")).toBeTruthy();
  });

  it("sizes each bar from its value, 8 px high, on a panel track", () => {
    const { container } = render(<JobAnalysisBreakdown analysis={ANALYSIS} locale="en" />);
    const fills = container.querySelectorAll<HTMLElement>(".bg-accent");
    expect(Array.from(fills, (fill) => fill.style.width)).toEqual(["80%", "50%"]);
    for (const fill of fills) {
      expect(fill.className).toContain("h-2");
      expect(fill.parentElement?.className).toContain("bg-panel");
    }
  });

  it("keeps a bar inside its track when a value is out of range", () => {
    const { container } = render(
      <JobAnalysisBreakdown analysis={{ ...ANALYSIS, breakdown: { over: 1.7, under: -0.4 } }} locale="en" />,
    );
    const widths = Array.from(container.querySelectorAll<HTMLElement>(".bg-accent"), (fill) => fill.style.width);
    expect(widths).toEqual(["100%", "0%"]);
  });

  it("hides the decorative bars from assistive technology; the value text carries the number", () => {
    const { container } = render(<JobAnalysisBreakdown analysis={ANALYSIS} locale="en" />);
    expect(container.querySelectorAll('[aria-hidden="true"]')).toHaveLength(2);
  });

  it("reads 'n / max' from breakdown_max, sizes the bar from it, and keeps the single number for a key without one", () => {
    const analysis = {
      ...ANALYSIS,
      breakdown: { skills_match: 22, location_fit: 0.5 },
      breakdown_max: { skills_match: 25 },
    };
    const { container } = render(<JobAnalysisBreakdown analysis={analysis} locale="en" />);
    expect(screen.getByText("22 / 25")).toBeTruthy();
    expect(screen.getByText("50%")).toBeTruthy();
    const fills = container.querySelectorAll<HTMLElement>(".bg-accent");
    expect(Array.from(fills, (fill) => fill.style.width)).toEqual(["88%", "50%"]);
  });
});

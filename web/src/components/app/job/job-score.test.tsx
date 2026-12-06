import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { components } from "@/types/api";

import { JobScore } from "./job-score";

type Analysis = components["schemas"]["Analysis"];

const ANALYSIS: Analysis = { score: 82, breakdown: {}, confidence: "high", why: "Matches." };

function arc(): Element {
  const circles = screen.getByRole("img").querySelectorAll("circle");
  const last = circles[circles.length - 1];
  if (!last) throw new Error("no arc circle");
  return last;
}

describe("JobScore (Today.dc.html's ring)", () => {
  it("draws the score as the number and its arc: dash offset = 150.8 * (1 - score / 100)", () => {
    render(<JobScore analysis={ANALYSIS} locale="en" />);
    expect(screen.getByRole("img", { name: "Score 82 of 100" }).textContent).toBe("82");
    expect(Number(arc().getAttribute("stroke-dashoffset"))).toBeCloseTo(27.144, 2);
    expect(arc().getAttribute("stroke-dasharray")).toBe("150.8");
  });

  it.each([
    [76, 36.192],
    [58, 63.336],
    [100, 0],
    [0, 150.8],
  ])("score %i gives offset %f", (score, offset) => {
    render(<JobScore analysis={{ ...ANALYSIS, score }} locale="en" />);
    expect(Number(arc().getAttribute("stroke-dashoffset"))).toBeCloseTo(offset, 2);
  });

  it("is 64 px with 'Confidence: high' under it on desktop, 52 px with no confidence line on phone", () => {
    const { unmount } = render(<JobScore analysis={ANALYSIS} locale="en" />);
    expect(screen.getByRole("img").getAttribute("width")).toBe("64");
    expect(screen.getByText("Confidence: high")).toBeTruthy();
    unmount();

    render(<JobScore analysis={ANALYSIS} locale="en" compact />);
    expect(screen.getByRole("img").getAttribute("width")).toBe("52");
    expect(screen.queryByText(/Confidence/)).toBeNull();
  });

  it.each([
    ["en", "high", "Confidence: high"],
    ["en", "low", "Confidence: low"],
    ["es", "high", "Confianza: alta"],
    ["es", "medium", "Confianza: media"],
    ["es", "low", "Confianza: baja"],
    ["pt", "medium", "Confiança: média"],
    ["pt", "low", "Confiança: baixa"],
  ] as const)("translates the %s confidence level %s", (locale, confidence, text) => {
    render(<JobScore analysis={{ ...ANALYSIS, confidence }} locale={locale} />);
    expect(screen.getByText(text)).toBeTruthy();
  });

  it("shows a confidence level the locale files do not know as sent", () => {
    render(<JobScore analysis={{ ...ANALYSIS, confidence: "very high" }} locale="es" />);
    expect(screen.getByText("Confianza: very high")).toBeTruthy();
  });

  it("keeps the arc in the accent colour and the track in chip (panel on phone), through colour classes only", () => {
    const { container, unmount } = render(<JobScore analysis={ANALYSIS} locale="en" />);
    expect(container.querySelector("circle")?.getAttribute("class")).toBe("stroke-chip");
    expect(arc().getAttribute("class")).toBe("stroke-accent");
    unmount();

    const phone = render(<JobScore analysis={ANALYSIS} locale="en" compact />);
    expect(phone.container.querySelector("circle")?.getAttribute("class")).toBe("stroke-panel");
  });

  it("clamps a score outside 0 to 100 so the arc never wraps", () => {
    render(<JobScore analysis={{ ...ANALYSIS, score: 140 }} locale="en" />);
    expect(Number(arc().getAttribute("stroke-dashoffset"))).toBe(0);
  });
});

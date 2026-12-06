import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { Locale } from "@/i18n/locales";
import type { components } from "@/types/api";

import { JobAnalysisBreakdown } from "./job-analysis-breakdown";

type Analysis = components["schemas"]["Analysis"];

type State = NonNullable<Analysis["components"]>[number]["state"];

// key, points, max, state: the scorer's six components in its fixed order.
const SIX: readonly (readonly [string, number, number, State])[] = [
  ["role_title", 22, 25, "yes"],
  ["skills", 24, 30, "near"],
  ["seniority", 15, 15, "yes"],
  ["salary", 0, 10, "yes"],
  ["languages", 10, 10, "yes"],
  ["work_mode_type", 5, 10, "partial"],
];

/** The six components with `salary` (the fourth) set to `salaryState`. */
function withComponents(salaryState: State = "yes"): Analysis {
  const components = SIX.map(([key, points, max, state]) => ({
    key,
    points,
    max,
    state: key === "salary" ? salaryState : state,
  }));
  return {
    score: 82,
    confidence: "high",
    why: "Matches the role.",
    breakdown: Object.fromEntries(components.map((c) => [c.key, c.points])),
    breakdown_max: Object.fromEntries(components.map((c) => [c.key, c.max])),
    components,
  };
}

const LABELS: readonly (readonly [Locale, readonly string[], string])[] = [
  [
    "en",
    ["Role and title", "Skills coverage", "Seniority", "Salary", "Languages", "Work mode and employment type"],
    "Not stated",
  ],
  [
    "es",
    ["Rol y cargo", "Cobertura de habilidades", "Seniority", "Salario", "Idiomas", "Modalidad y tipo de empleo"],
    "No indicado",
  ],
  [
    "pt",
    [
      "Função e cargo",
      "Cobertura de habilidades",
      "Senioridade",
      "Salário",
      "Idiomas",
      "Modalidade e tipo de contratação",
    ],
    "Não informado",
  ],
];
const EN_LABELS = LABELS[0]?.[1] ?? [];

function labelsOf(container: HTMLElement): (string | null | undefined)[] {
  return Array.from(
    container.querySelectorAll("[data-row]"),
    (row) => row.firstElementChild?.firstElementChild?.textContent,
  );
}

describe("JobAnalysisBreakdown (JobDetail.dc.html, the six analysis rows)", () => {
  it.each(LABELS)("labels the six rows in API order from the %s locale file", (locale, labels) => {
    const { container } = render(<JobAnalysisBreakdown analysis={withComponents()} locale={locale} />);
    expect(labelsOf(container)).toEqual([...labels]);
  });

  it("keeps the API order, not a fixed one", () => {
    const analysis = withComponents();
    analysis.components = [...(analysis.components ?? [])].reverse();
    const { container } = render(<JobAnalysisBreakdown analysis={analysis} locale="en" />);
    expect(labelsOf(container)).toEqual([...EN_LABELS].reverse());
  });

  it("reads 'points / max' and sizes each 8 px bar from points over max, on a panel track", () => {
    const { container } = render(<JobAnalysisBreakdown analysis={withComponents()} locale="en" />);
    for (const text of ["22 / 25", "24 / 30", "15 / 15", "0 / 10", "10 / 10", "5 / 10"]) {
      expect(screen.getByText(text)).toBeTruthy();
    }
    const fills = container.querySelectorAll<HTMLElement>(".bg-accent");
    expect(Array.from(fills, (fill) => fill.style.width)).toEqual(["88%", "80%", "100%", "0%", "100%", "50%"]);
    for (const fill of fills) {
      expect(fill.className).toContain("h-2");
      expect(fill.parentElement?.className).toContain("bg-panel");
      expect(fill.parentElement?.getAttribute("aria-hidden")).toBe("true");
    }
  });

  it.each(LABELS)(
    "adds '· Not stated' (%s) to the unknown row only, in muted, and keeps its bar",
    (locale, _l, notStated) => {
      const { container } = render(<JobAnalysisBreakdown analysis={withComponents("unknown")} locale={locale} />);
      const marked = screen.getByText(`0 / 10 · ${notStated}`);
      expect(marked.className).toContain("text-muted");
      expect(container.textContent.split(notStated)).toHaveLength(2);
      expect(container.querySelectorAll(".bg-accent")).toHaveLength(6);
    },
  );

  it("shows no 'Not stated' when every state is known", () => {
    render(<JobAnalysisBreakdown analysis={withComponents()} locale="en" />);
    expect(screen.queryByText(/Not stated/u)).toBeNull();
  });

  it("falls back to breakdown and breakdown_max in the fixed key order when components is absent", () => {
    const analysis: Analysis = {
      score: 70,
      confidence: "high",
      why: "Matches.",
      breakdown: { work_mode_type: 5, role_title: 22, skills: 24 },
      breakdown_max: { work_mode_type: 10, role_title: 25, skills: 30 },
    };
    const { container } = render(<JobAnalysisBreakdown analysis={analysis} locale="es" />);
    expect(labelsOf(container)).toEqual(["Rol y cargo", "Cobertura de habilidades", "Modalidad y tipo de empleo"]);
    expect(screen.getByText("22 / 25")).toBeTruthy();
    expect(screen.queryByText(/No indicado/u)).toBeNull();
  });

  it("clamps a bar into its track and survives a zero maximum", () => {
    const analysis = withComponents();
    analysis.components = [
      { key: "skills", points: 50, max: 30, state: "yes" },
      { key: "salary", points: 3, max: 0, state: "no" },
    ];
    const { container } = render(<JobAnalysisBreakdown analysis={analysis} locale="en" />);
    const widths = Array.from(container.querySelectorAll<HTMLElement>(".bg-accent"), (fill) => fill.style.width);
    expect(widths).toEqual(["100%", "0%"]);
  });
});

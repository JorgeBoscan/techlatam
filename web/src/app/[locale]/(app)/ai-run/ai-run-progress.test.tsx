import { render, screen, within } from "@testing-library/react";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { AiRunProgress } from "./ai-run-progress";
import type { StepState } from "./ai-run-state";

function draw(reading: StepState | undefined, ranking: StepState, finished = false, locale: "en" | "es" | "pt" = "en") {
  render(<AiRunProgress locale={locale} steps={{ reading, ranking }} finished={finished} />);
  const state = (label: string) => screen.getByText(label).closest("li")?.getAttribute("data-state");
  return { state, live: () => within(screen.getByTestId("ai-run-progress")).getByRole("status").textContent };
}

describe("AiRunProgress", () => {
  it("the live region is empty when it mounts and holds the step text right after, so a screen reader announces it", () => {
    const first = renderToString(
      <AiRunProgress locale="en" steps={{ reading: "active", ranking: "pending" }} finished={false} />,
    );
    expect(first).toMatch(/<span role="status" class="sr-only"><\/span>/); // what the first render puts in the page
    expect(first).not.toContain("Reading your CV…");
    const view = draw("active", "pending");
    expect(view.live()).toBe("Reading your CV…"); // set by the effect after mount
  });

  it("Reading CV active: the bar moves under it and the live region says so", () => {
    const view = draw("active", "pending");
    expect([view.state("Reading CV"), view.state("Ranking matches")]).toEqual(["active", "pending"]);
    expect(screen.getByText("Reading CV").closest("li")?.querySelector(".ai-run-progress-bar")).not.toBeNull();
    expect(screen.getByText("Ranking matches").closest("li")?.querySelector(".ai-run-progress-bar")).toBeNull();
    expect(view.live()).toBe("Reading your CV…");
  });

  it("Ranking matches active: Reading CV is done, with its check", () => {
    const view = draw("done", "active");
    expect([view.state("Reading CV"), view.state("Ranking matches")]).toEqual(["done", "active"]);
    expect(screen.getByText("Reading CV").closest("li")?.querySelector("svg")).not.toBeNull();
    expect(view.live()).toBe("Ranking your matches…");
  });

  it("Finished: both steps done, the label shows and the live region announces it", () => {
    const view = draw("done", "done", true);
    expect(screen.getAllByText("Finished")).toHaveLength(2); // the label, and the live region
    expect(view.live()).toBe("Finished");
    expect(screen.getByTestId("ai-run-progress").querySelector(".ai-run-progress-bar")).toBeNull();
  });

  it("each step names its state in words for a screen reader, not by colour alone", () => {
    draw("done", "active");
    const items = screen.getAllByRole("listitem").map((item) => item.textContent);
    expect(items).toEqual(["Reading CVdone", "Ranking matchesin progress"]);
  });

  it.each([
    ["es", "Leyendo el CV", "Ordenando coincidencias"],
    ["pt", "Lendo o currículo", "Ordenando correspondências"],
  ] as const)("%s has its own words", (locale, reading, ranking) => {
    draw("done", "active", false, locale);
    expect(screen.getByText(reading)).toBeTruthy();
    expect(screen.getByText(ranking)).toBeTruthy();
  });
});

// v1-28 FR-003: no "Reading CV" step, and nothing in the live region about a CV, when no file was read on this page.
describe("AiRunProgress without a CV", () => {
  it.each([
    ["en", "Ranking matches", "Ranking your matches…"],
    ["es", "Ordenando coincidencias", "Ordenando tus coincidencias…"],
    ["pt", "Ordenando correspondências", "Ordenando suas correspondências…"],
  ] as const)("%s: the ranking step alone, and a live region that names no CV", (locale, ranking, said) => {
    const view = draw(undefined, "active", false, locale);
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    expect(screen.getByText(ranking).closest("li")?.getAttribute("data-step")).toBe("ranking");
    expect(view.live()).toBe(said);
    expect(screen.getByTestId("ai-run-progress").textContent).not.toMatch(/CV|currículo/);
  });
});

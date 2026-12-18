import { describe, expect, it } from "vitest";

import type { CVContent } from "@/lib/cv-file/layout";

import { changedPaths, fileName, formatDuration, isHighlighted } from "./tailor-format";

describe("fileName", () => {
  it("is cv-company-title, ASCII, lowercase and hyphenated", () => {
    expect(fileName("docx", "Zorblax Payments", "Senior Backend Engineer")).toBe(
      "cv-zorblax-payments-senior-backend-engineer.docx",
    );
    expect(fileName("pdf", "Café São Paulo S.A.", "Ingeniero/a de Datos")).toBe(
      "cv-cafe-sao-paulo-s-a-ingeniero-a-de-datos.pdf",
    );
  });

  it("stays short and never ends in a hyphen before the extension", () => {
    const name = fileName("pdf", "x".repeat(200), "y");
    expect(name.length).toBeLessThanOrEqual(84);
    expect(name).not.toMatch(/-\.pdf$/);
  });
});

describe("formatDuration", () => {
  it("names years, or months under a year, in the page's language", () => {
    expect(formatDuration("en", 48)).toBe("4 years");
    expect(formatDuration("en", 7)).toBe("7 months");
    expect(formatDuration("es", 24)).toBe("2 años");
  });
});

describe("highlights", () => {
  const role = (bullets: string[], company = "Acme") => ({ title: "Dev", company, start_year: 2020, bullets });
  const cv = (...roles: ReturnType<typeof role>[]): CVContent => ({ schema: "cv_content.v1", roles });
  const original = cv(role(["A", "B", "C"]), role(["X"], "Beta"));

  it("marks a bullet whose text is not among the original role's bullets", () => {
    const tailored = cv(role(["A", "B2"]), role(["X"], "Beta"));
    expect([...changedPaths(original, tailored)]).toEqual(["roles[0].bullets[1]"]);
  });

  it("is right after a reorder or a removal: same text, new position, is not a change", () => {
    const tailored = cv(role(["C", "A"]), role(["X"], "Beta"));
    expect(changedPaths(original, tailored).size).toBe(0);
  });

  it("follows a role that moved up: it is compared with its own original, not the one at its index", () => {
    const tailored = cv(role(["X"], "Beta"), role(["A"]));
    expect(changedPaths(original, tailored).size).toBe(0);
  });

  it("marks every bullet of a role the original does not have", () => {
    const tailored = cv(role(["X"], "Gamma"));
    expect([...changedPaths(original, tailored)]).toEqual(["roles[0].bullets[0]"]);
  });

  it("always marks a bullet carrying [confirm], and never the summary", () => {
    expect(isHighlighted(new Set(), 0, 5, "Led a migration. [confirm]")).toBe(true);
    expect(isHighlighted(new Set(), 0, 0, "Led a migration.")).toBe(false);
    expect(isHighlighted(new Set(["roles[0].bullets[0]"]), 0, 0, "x")).toBe(true);
  });
});

import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { components } from "@/types/api";

import { JobSourceTag } from "./job-detail-parts";

type Source = components["schemas"]["Source"];

function source(name: string, attribution: string, type: Source["type"] = "job_board"): Source {
  return { name, type, url: "https://example.org/jobs/1", attribution, retrieved_at: "2026-11-02T10:00:00.000Z" };
}

describe("JobSourceTag (v0-40 bug 3: the board's name once)", () => {
  // Every job_board adapter credits the board by its own name (data-sample/settings/sites/*.yaml).
  it.each(["Jobicy", "Himalayas", "Remote OK", "Get on Board"])("names %s once", (board) => {
    render(<JobSourceTag source={source(board, board)} locale="en" />);
    expect(screen.getByTestId("source-tag").textContent).toBe(`Source: ${board} · retrieved Nov 2, 2026`);
  });

  it("drops it once on the phone's tag and in es and pt", () => {
    const { rerender } = render(<JobSourceTag source={source("Jobicy", "Jobicy")} locale="en" fill />);
    expect(screen.getByTestId("source-tag").textContent).toBe("Jobicy · retrieved Nov 2, 2026");
    rerender(<JobSourceTag source={source("Jobicy", "Jobicy")} locale="es" />);
    expect(screen.getByTestId("source-tag").textContent).toBe("Fuente: Jobicy · obtenida 2 nov 2026");
    rerender(<JobSourceTag source={source("Jobicy", "Jobicy")} locale="pt" />);
    expect(screen.getByTestId("source-tag").textContent).toBe("Fonte: Jobicy · obtida 2 de nov. de 2026");
  });

  // v0-40: the server's credit for an ATS posting is "via <Publisher>" (internal/ingest/attribution.go), which repeated
  // the publisher: "Source: Greenhouse · via Greenhouse". The line shows JobDetail.dc.html's form instead.
  it.each(["Greenhouse", "Lever", "Ashby", "Teamtailor", "Workday", "Gem"])(
    "shows an ATS posting (%s) as the company's job board, the publisher once",
    (ats) => {
      render(<JobSourceTag source={source(ats, `via ${ats}`, "ats")} locale="en" company="Company A" />);
      expect(screen.getByTestId("source-tag").textContent).toBe(
        `Source: ${ats} · Company A's job board · retrieved Nov 2, 2026`,
      );
    },
  );

  it("shows the ATS form in es and pt and on the phone, and the publisher once when the company is unknown", () => {
    const via = source("Greenhouse", "via Greenhouse", "ats");
    const { rerender } = render(<JobSourceTag source={via} locale="es" company="Acme" />);
    expect(screen.getByTestId("source-tag").textContent).toBe(
      "Fuente: Greenhouse · Portal de empleo de Acme · obtenida 2 nov 2026",
    );
    rerender(<JobSourceTag source={via} locale="pt" company="Acme" />);
    expect(screen.getByTestId("source-tag").textContent).toBe(
      "Fonte: Greenhouse · Portal de vagas de Acme · obtida 2 de nov. de 2026",
    );
    rerender(<JobSourceTag source={via} locale="en" company="Acme" fill />);
    expect(screen.getByTestId("source-tag").textContent).toBe("Greenhouse · Acme's job board · retrieved Nov 2, 2026");
    rerender(<JobSourceTag source={via} locale="en" />);
    expect(screen.getByTestId("source-tag").textContent).toBe("Source: Greenhouse · retrieved Nov 2, 2026");
  });

  it("keeps a company job board's form (JobDetail.dc.html)", () => {
    render(<JobSourceTag source={source("Greenhouse", "Company A's job board", "ats")} locale="en" />);
    expect(screen.getByTestId("source-tag").textContent).toBe(
      "Source: Greenhouse · Company A's job board · retrieved Nov 2, 2026",
    );
  });
});

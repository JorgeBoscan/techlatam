import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { PostingSummary } from "./job-detail-sections";

describe("PostingSummary (JobDetail.dc.html description block)", () => {
  it("shows the summary as text, never as HTML", () => {
    const { container } = render(<PostingSummary summary="Intro <b>x</b> end" />);
    expect(screen.getByText("Intro <b>x</b> end")).toBeTruthy();
    expect(container.querySelector("b")).toBeNull();
  });

  it("keeps the line breaks of the summary and the design's own classes", () => {
    render(<PostingSummary summary={"Who we are\n\n• Build things"} />);
    const p = screen.getByText(/Who we are/);
    expect(p.className).toContain("whitespace-pre-line");
    for (const c of ["m-0", "text-sm", "leading-[1.6]", "text-muted"]) expect(p.className).toContain(c);
  });
});

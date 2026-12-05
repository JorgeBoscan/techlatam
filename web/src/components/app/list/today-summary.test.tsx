import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { TodaySummary } from "./today-summary";

const counts = (n: number) => ({ counts: { new: n, saved: 0, all: n } });

describe("TodaySummary (Today.dc.html)", () => {
  it("uses the singular for one new job, in every locale", () => {
    const { unmount } = render(<TodaySummary locale="en" meta={counts(1)} />);
    expect(screen.getByText("1 new job for you")).toBeTruthy();
    unmount();
    render(<TodaySummary locale="es" meta={counts(1)} />);
    expect(screen.getByText("1 oferta nueva para ti")).toBeTruthy();
  });

  it("draws nothing without data", () => {
    const { container } = render(<TodaySummary locale="en" meta={{}} />);
    expect(container.innerHTML).toBe("");
  });
});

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

  it("on the phone is the short line, '[N] new · updated [time]', without the eligibility part", () => {
    const meta = { ...counts(3), updated_at: "2026-12-09T10:00:00Z", country: "CL" };
    const { container, unmount } = render(<TodaySummary locale="en" meta={meta} phone />);
    const line = container.querySelector("p");
    expect(line?.textContent).toMatch(/^3 new · updated .+$/u);
    expect(line?.textContent).not.toContain("eligibility");
    expect(line?.className.split(" ")).toContain("text-[13px]");
    unmount();
    render(<TodaySummary locale="pt" meta={counts(1)} phone />);
    expect(screen.getByText("1 nova")).toBeTruthy();
  });

  it("draws nothing without data", () => {
    const { container } = render(<TodaySummary locale="en" meta={{}} />);
    expect(container.innerHTML).toBe("");
  });
});

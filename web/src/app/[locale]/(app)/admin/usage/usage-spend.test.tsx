import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { SpendCard } from "./usage-spend";

// Q9 (maintainer, 2026-12-21): the AWS meter, its note, a 0 ceiling and a bar over 100 %.
const spend = { aws_month_usd: 4.2, aws_ceiling_usd: 10, ai_month_usd: 1, ai_budget_usd: 3 };

describe("Spend this month (Q9)", () => {
  it("a ceiling of 0 has no meter, shows the amount alone and says there is no automatic pause", () => {
    render(<SpendCard locale="en" spend={{ ...spend, aws_ceiling_usd: 0 }} />);
    expect(screen.queryByRole("meter", { name: "AWS" })).toBeNull();
    expect(screen.getByText("US$4.20")).toBeTruthy();
    expect(screen.getByText("No automatic pause")).toBeTruthy();
    expect(screen.getByRole("meter", { name: "AI" })).toBeTruthy();
  });

  it("clamps the bar at 100 % over the limit, in danger ink, and names AWS and AI as what pauses", () => {
    render(<SpendCard locale="en" spend={{ ...spend, aws_month_usd: 12.5, ai_month_usd: 2.9 }} />);
    expect(screen.getByRole("meter", { name: "AWS" }).getAttribute("aria-valuenow")).toBe("100");
    expect(
      screen.getByText("Above 80 % of the limit · the service pauses when AWS and AI together reach US$10"),
    ).toBeTruthy();
    expect(screen.getByText("US$12.50 of US$10").className).toContain("text-danger");
  });

  it("the AI note over 80 % names the AI limit, not the pause", () => {
    render(<SpendCard locale="en" spend={{ ...spend, ai_month_usd: 2.7 }} />);
    expect(screen.getByRole("meter", { name: "AI" }).getAttribute("aria-valuenow")).toBe("90");
    expect(screen.getByText("Above 80 % of the limit · AI runs stop at US$3")).toBeTruthy();
    expect(screen.queryByText(/service pauses/)).toBeNull();
  });
});

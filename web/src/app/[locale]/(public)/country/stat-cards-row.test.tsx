import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { findBySlug } from "@/lib/country-stats";

import { StatCardsRow } from "./stat-cards-row";

const mx = findBySlug("en", "mexico");
const cu = findBySlug("en", "cuba");
if (mx === undefined || cu === undefined) {
  throw new Error("fixture is missing mexico or cuba — test setup is broken, not the subject under test");
}

describe("StatCardsRow", () => {
  it("renders Mexico's employment split from the fixture", () => {
    render(<StatCardsRow locale="en" country={mx} />);
    expect(screen.getByText("38% / 62%")).toBeTruthy();
  });

  it("renders a 'not enough data' fallback for Cuba (0 employee + 0 contractor), not '0% / 100%'", () => {
    // Review cycle 1, carried item 12: 1 - employeeShare(0) used to render
    // a wrong-but-complete-looking "100% contractor" for a zero-job country.
    render(<StatCardsRow locale="en" country={cu} />);
    expect(screen.queryByText(/100%/)).toBeNull();
    expect(screen.queryByText(/0% \/ 100%/)).toBeNull();
    expect(screen.getByText(/Not enough jobs yet to show this split/)).toBeTruthy();
  });
});

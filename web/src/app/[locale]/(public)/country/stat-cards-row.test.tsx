import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { findBySlug } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import { countryView } from "@/lib/country-stats/page-data";

import { StatCardsRow } from "./stat-cards-row";

const mx = findBySlug("en", "mexico");
const cu = findBySlug("en", "cuba");
if (mx === undefined || cu === undefined) {
  throw new Error("fixture is missing mexico or cuba — test setup is broken, not the subject under test");
}

function renderRow(country: NonNullable<typeof mx>): void {
  const view = countryView(countriesFile(), { iso2: country.iso2, locale: "en", intro: { text: [], built: false } });
  if (view === undefined) throw new Error("fixture country missing");
  render(<StatCardsRow locale="en" view={view} />);
}

describe("StatCardsRow", () => {
  it("renders Mexico's employment split from the fixture", () => {
    renderRow(mx);
    expect(screen.getByText("38% / 62%")).toBeTruthy();
  });

  it("renders a 'not enough data' fallback for Cuba (0 employee + 0 contractor), not '0% / 100%'", () => {
    // Review cycle 1, carried item 12: 1 - employeeShare(0) used to render
    // a wrong-but-complete-looking "100% contractor" for a zero-job country.
    renderRow(cu);
    expect(screen.queryByText(/100%/)).toBeNull();
    expect(screen.queryByText(/0% \/ 100%/)).toBeNull();
    expect(screen.getByText(/Not enough jobs yet to show this split/)).toBeTruthy();
  });
});

import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { findBySlug } from "@/lib/country-stats";

import { CountryPageContent } from "./content";

// SC-005 (review cycle 1, finding 2): asserts rendered values against
// web/fixtures/countries.json directly, in all three locales. This is
// the test that would have caught the UTC-vs-system-timezone date bug
// (finding 1) — a hand-checked build did not.
//
// No @testing-library/jest-dom here: WP01 did not install it (see
// dialog.test.tsx), so these use plain getByText/queryByText.

const mx = findBySlug("en", "mexico");
const ar = findBySlug("en", "argentina");
if (mx === undefined || ar === undefined) {
  throw new Error("fixture is missing mexico or argentina — test setup is broken, not the subject under test");
}

describe("CountryPageContent", () => {
  it("renders Mexico's figures in en, matching the fixture exactly", () => {
    render(<CountryPageContent locale="en" country={mx} />);
    expect(screen.getByText("142")).toBeTruthy(); // eligible_jobs
    expect(screen.getByText("43%")).toBeTruthy(); // 61/142
    expect(screen.getByText(/USD 2,400–5,200 \/ month/)).toBeTruthy();
    expect(screen.getByText("58%")).toBeTruthy(); // english_required_share
    expect(screen.getByText("38% / 62%")).toBeTruthy(); // 54/(54+88), 1-that
    expect(screen.getByText(/last update 11\/30\/2026/)).toBeTruthy();
  });

  it("renders Mexico's figures in es, with the Spanish 4-digit non-grouping and the UTC date", () => {
    render(<CountryPageContent locale="es" country={mx} />);
    // Spanish CLDR does not group four-digit numbers: "2400" has no separator.
    expect(screen.getByText(/Rango típico: USD 2400–5200 \/ mes/)).toBeTruthy();
    expect(screen.getByText(/última actualización 30\/11\/2026/)).toBeTruthy();
  });

  it("renders Mexico's figures in pt, with grouped thousands and the UTC date", () => {
    render(<CountryPageContent locale="pt" country={mx} />);
    expect(screen.getByText(/Faixa típica: USD 2\.400–5\.200 \/ mês/)).toBeTruthy();
    expect(screen.getByText(/última atualização 30\/11\/2026/)).toBeTruthy();
  });

  it("renders the UTC date, not the day before, regardless of the host's local timezone", () => {
    // The fixture says 2026-11-30. Pinning formatDate to timeZone: "UTC"
    // (content.tsx) is what keeps this from depending on the machine running
    // the build (review cycle 1, finding 1: UTC-3 shifted every render back a day).
    render(<CountryPageContent locale="en" country={mx} />);
    expect(screen.queryByText(/11\/29\/2026/)).toBeNull();
    expect(screen.getByText(/11\/30\/2026/)).toBeTruthy();
  });

  it("renders Argentina with no salary range (below the salaried-jobs threshold) and no empty-looking card", () => {
    render(<CountryPageContent locale="en" country={ar} />);
    expect(screen.getByText("21")).toBeTruthy();
    expect(screen.getByText(/Not enough salaried postings yet/)).toBeTruthy();
    expect(screen.queryByText(/Typical range/)).toBeNull();
  });
});

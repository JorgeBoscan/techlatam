import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import CountriesIndexPage from "./page";

// SC-005 (review cycle 1, finding 2): the index renders from the same
// fixture as the country pages and must agree with it, in every locale
// — including the date, which is the figure finding 1 shipped wrong.
//
// No @testing-library/jest-dom here: WP01 did not install it (see
// dialog.test.tsx), so these use plain getByText/queryByText.

describe("CountriesIndexPage", () => {
  it("renders the UTC-pinned date and Mexico's publish-salary percentage in en", async () => {
    const page = await CountriesIndexPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.getByText(/Updated 11\/30\/2026/)).toBeTruthy();
    expect(screen.queryByText(/11\/29\/2026/)).toBeNull();
    expect(screen.getByText("142 eligible jobs · 43% publish salary")).toBeTruthy();
  });

  it("renders the UTC-pinned date in es and pt", async () => {
    const esPage = await CountriesIndexPage({ params: Promise.resolve({ locale: "es" }) });
    render(esPage);
    expect(screen.getByText(/Actualizado el 30\/11\/2026/)).toBeTruthy();

    const ptPage = await CountriesIndexPage({ params: Promise.resolve({ locale: "pt" }) });
    render(ptPage);
    expect(screen.getByText(/Atualizado em 30\/11\/2026/)).toBeTruthy();
  });

  it("lists only published countries (Cuba, 0 eligible jobs, is below threshold and must not appear)", async () => {
    const page = await CountriesIndexPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.queryByText("Cuba")).toBeNull();
    expect(screen.getByText("Mexico")).toBeTruthy();
  });
});

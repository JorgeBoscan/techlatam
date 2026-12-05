import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import CountriesIndexPage from "./page";

// SC-005 (review cycle 1, finding 2): the index renders from the same
// fixture as the country pages and must agree with it. (The date line it once checked is gone: the design has none.)
//
// No @testing-library/jest-dom here: WP01 did not install it (see
// dialog.test.tsx), so these use plain getByText/queryByText.

describe("CountriesIndexPage", () => {
  it("renders Mexico's eligible jobs and publish-salary percentage in en", async () => {
    const page = await CountriesIndexPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.getByText("142 eligible jobs · 43% publish salary")).toBeTruthy();
  });

  it("has no date line: Countries.dc.html shows only the title, the lead and the tiles", async () => {
    const page = await CountriesIndexPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.queryByText(/Updated/)).toBeNull();
  });

  it("lists only published countries (Cuba, 0 eligible jobs, is below threshold and must not appear)", async () => {
    const page = await CountriesIndexPage({ params: Promise.resolve({ locale: "en" }) });
    render(page);
    expect(screen.queryByText("Cuba")).toBeNull();
    expect(screen.getByText("Mexico")).toBeTruthy();
  });
});

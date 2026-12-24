import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { findBySlug } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import { roleView } from "@/lib/country-stats/page-data";
import { roleBySlug } from "@/lib/country-stats/roles";
import type { BandRange, CountryStats, RoleStats } from "@/lib/country-stats/types";

import { CountryRolePageBody } from "./body";
import { CountryRolePageContent } from "./content";

// Numbers asserted against web/fixtures/countries.json directly (MX x design: four salary bands; BR x design: 6 US$
// salaries, so none; CL x design: 6 jobs, below min_jobs).
function design(c: CountryStats): RoleStats {
  const role = c.roles["design"];
  if (role === undefined) throw new Error("fixture has no design figures");
  return role;
}

function senior(c: CountryStats): BandRange {
  const band = design(c).usd_salary_bands?.["senior"];
  if (band === undefined) throw new Error("fixture has no senior band");
  return band;
}

function page(locale: "en" | "es" | "pt", slug: string, role: string, edit?: (c: CountryStats) => CountryStats) {
  const found = findBySlug("en", slug);
  const family = roleBySlug("en", role);
  if (found === undefined || family === undefined) throw new Error("fixture missing");
  if (edit === undefined) {
    return render(<CountryRolePageContent locale={locale} country={found} family={family} />);
  }
  // An edited country is a different file: the body draws whatever file it is given (the live answer's, in the browser).
  const file = countriesFile();
  const edited = { ...file, countries: file.countries.map((c) => (c.iso2 === found.iso2 ? edit(c) : c)) };
  const view = roleView(edited, role, { iso2: found.iso2, locale, intro: { text: [], built: false } });
  if (view === undefined) throw new Error("fixture missing");
  return render(<CountryRolePageBody locale={locale} view={view} />);
}

describe("CountryRolePageContent: Mexico x design", () => {
  it("renders the figures in en", () => {
    page("en", "mexico", "design");
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Remote design jobs you can take from Mexico");
    expect(screen.getByText("52")).toBeTruthy(); // eligible_jobs
    expect(screen.getByText("83%")).toBeTruthy(); // 43/52
    expect(screen.getByText("Typical range: US$1,300–3,900 / month")).toBeTruthy();
    expect(screen.getByText("60%")).toBeTruthy();
    expect(screen.getByText("45% / 55%")).toBeTruthy(); // 21/(21+26)
    expect(screen.getByText("Product, UX, UI and brand design · remote and local")).toBeTruthy();
    expect(screen.getByText("Open design jobs eligible from Mexico")).toBeTruthy();
    expect(screen.getByText(/Last update 11\/30\/2026 · figures only, no job listings/)).toBeTruthy();
    expect(screen.queryByText(/daily/i)).toBeNull();
    expect(screen.getByText(/^Design roles open to people in Mexico cover/)).toBeTruthy(); // {in_country} filled
  });

  it("draws one salary row per band in the file, in seniority order, with the shared scale", () => {
    page("en", "mexico", "design");
    for (const range of ["US$800–1,500", "US$1,500–2,800", "US$2,500–4,800", "US$3,800–7,000"]) {
      expect(screen.getByText(range)).toBeTruthy();
    }
    expect(screen.getByText("US$800")).toBeTruthy(); // scale: smallest p25
    expect(screen.getByText("US$7,000")).toBeTruthy(); // scale: largest p75
    expect(screen.getByText(/from the 43 design jobs that publish a salary in US\$/)).toBeTruthy();
    expect(screen.queryByText("Not enough salaries yet")).toBeNull();
    expect(screen.getAllByText(/^(Junior|Mid|Senior|Lead \/ Staff)$/)).toHaveLength(4);
  });

  it("shows no band the file does not carry", () => {
    page("en", "mexico", "design", (c) => ({
      ...c,
      roles: {
        ...c.roles,
        design: {
          ...design(c),
          usd_salary_bands: { senior: senior(c) },
        },
      },
    }));
    expect(screen.getByText("US$2,500–4,800")).toBeTruthy();
    expect(screen.queryByText("Junior")).toBeNull();
    expect(screen.queryByText("US$800–1,500")).toBeNull();
  });

  it("links the breadcrumb, the other job types and the back link, in the page's own locale", () => {
    page("es", "mexico", "design");
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Trabajos de diseño remotos desde México");
    const hrefs = screen.getAllByRole("link").map((a) => a.getAttribute("href"));
    expect(hrefs).toContain("/es/empleos-tecnologia/mexico"); // breadcrumb and back link
    expect(hrefs).toContain("/es/empleos-tecnologia/mexico/ingenieria");
    expect(hrefs).toContain("/es/empleos-tecnologia/brasil/diseno"); // same type, other country
    expect(hrefs).not.toContain("/es/empleos-tecnologia/mexico/diseno"); // not itself
  });

  it("shows only aggregates: every link stays on public paths, none to a job, today or an app page (C-001)", () => {
    page("en", "mexico", "design");
    for (const a of screen.getAllByRole("link")) {
      const href = a.getAttribute("href") ?? "";
      expect(href).toMatch(/^\/en(\/(tech-jobs|countries|sign-in|connect)(\/|$)|$)/);
      expect(href).not.toMatch(/\/(jobs|today|applications|profile)(\/|$)/);
    }
  });
});

describe("CountryRolePageContent: Brazil x design (salary hidden)", () => {
  it("shows the dashed note with the count of US$ salaries, and no band or range", () => {
    page("en", "brazil", "design");
    expect(screen.getByRole("note").textContent).toContain("Not enough salaries yet");
    expect(screen.getByRole("note").textContent).toContain(
      "Only 6 design jobs open to Brazil publish a salary in US$. We show ranges once at least 10 do",
    );
    expect(screen.getByText("Too few to show a range yet")).toBeTruthy();
    expect(screen.queryByText(/US\$\d/)).toBeNull();
    expect(screen.queryByText("Junior")).toBeNull();
    expect(screen.getAllByText("60%")).toHaveLength(2); // 18/30 publish a salary, and the English share
  });

  it("shows the note, not an empty chart, when the file carries an empty band list", () => {
    page("en", "mexico", "design", (c) => ({
      ...c,
      roles: { ...c.roles, design: { ...design(c), usd_salary_bands: {} } },
    }));
    expect(screen.getByRole("note").textContent).toContain("Not enough salaries yet");
    expect(screen.queryByText(/US\$\d/)).toBeNull();
  });

  it("says it in pt with the article", () => {
    page("pt", "brazil", "design");
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Vagas de design remotas no Brasil");
    expect(screen.getByRole("note").textContent).toContain("Apenas 6 vagas de design abertas no Brasil");
  });
});

describe("CountryRolePageContent: Chile x design (below the threshold)", () => {
  it("renders its numbers without an introduction, and nothing about companies it does not have", () => {
    page("en", "chile", "design");
    expect(screen.getByText("6")).toBeTruthy();
    expect(screen.queryByText(/^Design roles open to people/)).toBeNull();
  });
});

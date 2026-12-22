import { render, screen, within } from "@testing-library/react";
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
    expect(screen.getByText(/last update 11\/30\/2026/i)).toBeTruthy();
  });

  it("renders Mexico's figures in es, with the Spanish 4-digit non-grouping and the UTC date", () => {
    render(<CountryPageContent locale="es" country={mx} />);
    // Spanish CLDR does not group four-digit numbers: "2400" has no separator.
    expect(screen.getByText(/Rango típico: USD 2400–5200 \/ mes/)).toBeTruthy();
    expect(screen.getByText(/última actualización 30\/11\/2026/i)).toBeTruthy();
  });

  it("renders Mexico's figures in pt, with grouped thousands and the UTC date", () => {
    render(<CountryPageContent locale="pt" country={mx} />);
    expect(screen.getByText(/Faixa típica: USD 2\.400–5\.200 \/ mês/)).toBeTruthy();
    expect(screen.getByText(/última atualização 30\/11\/2026/i)).toBeTruthy();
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

  it("sizes each breakdown bar by the row's share of its card (Country.dc.html: accent on panel)", () => {
    render(<CountryPageContent locale="en" country={mx} />);
    const total = Object.values(mx.by_work_mode).reduce((sum, n) => sum + n, 0);
    const remote = (mx.by_work_mode.remote ?? 0) / total;
    const fills = [...document.querySelectorAll<HTMLElement>("div.bg-accent")];
    expect(fills.length).toBeGreaterThan(0);
    expect(fills.some((fill) => Math.abs(parseFloat(fill.style.width) - remote * 100) < 0.1)).toBe(true);
  });

  it("links to the other published countries as chips, never to the page's own country", () => {
    render(<CountryPageContent locale="es" country={mx} />);
    const chips = within(screen.getByRole("navigation", { name: "Otros países" })).getAllByRole("link");
    expect(chips.length).toBeGreaterThan(0);
    expect(chips.length).toBeLessThanOrEqual(7);
    expect(chips.every((chip) => (chip.getAttribute("href") ?? "").startsWith("/es/empleos-tecnologia/"))).toBe(true);
    expect(chips.some((chip) => chip.textContent === "México")).toBe(false);
  });

  it("lists the four biggest job types as link rows and the other eleven in a native <details> (FR-008)", () => {
    render(<CountryPageContent locale="en" country={mx} />);
    const rows = screen
      .getAllByRole("link")
      .filter((a) => /^\/en\/tech-jobs\/mexico\/[a-z-]+$/.test(a.getAttribute("href") ?? ""));
    expect(rows.slice(0, 4).map((a) => a.textContent)).toEqual([
      expect.stringContaining("Design"),
      expect.stringContaining("Engineering"),
      expect.stringContaining("Data"),
      expect.stringContaining("Product"),
    ]);
    expect(rows.slice(0, 4).map((a) => a.getAttribute("href"))).toEqual([
      "/en/tech-jobs/mexico/design",
      "/en/tech-jobs/mexico/engineering",
      "/en/tech-jobs/mexico/data",
      "/en/tech-jobs/mexico/product",
    ]);
    expect(rows[0]?.textContent).toContain("52");
    const details = document.querySelector("details");
    if (details === null) throw new Error("no <details>");
    expect(details.hasAttribute("open")).toBe(false);
    expect(within(details).getByText("11 more job types")).toBeTruthy();
    expect(within(details).getAllByRole("link")).toHaveLength(11);
    expect(screen.queryByText("Sales and other")).toBeNull();
  });

  it("labels the job types in es from the figures file and links their es slugs", () => {
    render(<CountryPageContent locale="es" country={mx} />);
    expect(screen.getByRole("link", { name: /Diseño/ }).getAttribute("href")).toBe(
      "/es/empleos-tecnologia/mexico/diseno",
    );
    expect(screen.getByText("11 tipos de trabajo más")).toBeTruthy();
  });

  it("shows no job type rows for a country with no jobs", () => {
    const cuba = findBySlug("en", "cuba");
    if (cuba === undefined) throw new Error("fixture is missing cuba");
    render(<CountryPageContent locale="en" country={cuba} />);
    expect(document.querySelector("details")).toBeNull();
  });

  it("points the CTA at the Connect your AI page that exists, /connect", () => {
    render(<CountryPageContent locale="en" country={mx} />);
    expect(screen.getByRole("link", { name: "Connect your AI" }).getAttribute("href")).toBe("/en/connect");
  });

  it("shows aggregates only (C-003): the page has no job link and no heading but the page's own", () => {
    render(<CountryPageContent locale="en" country={mx} />);
    const hrefs = [...document.querySelectorAll("a")].map((a) => a.getAttribute("href") ?? "");
    expect(hrefs.every((href) => href.startsWith("/en"))).toBe(true);
    expect(hrefs.some((href) => /\/(jobs|today)\b/.test(href))).toBe(false);
    expect(screen.getAllByRole("heading", { level: 1 })).toHaveLength(1);
  });

  it.each([
    ["brasil", "Vagas de tecnologia remotas no Brasil", "Vagas elegíveis no Brasil"],
    ["colombia", "Vagas de tecnologia remotas na Colômbia", "Vagas elegíveis na Colômbia"],
    ["cuba", "Vagas de tecnologia remotas em Cuba", "Vagas elegíveis em Cuba"],
  ])("writes the pt heading and the eligible-jobs label for %s with the right article", (slug, heading, label) => {
    const country = findBySlug("pt", slug);
    if (country === undefined) throw new Error(`fixture is missing ${slug}`);
    render(<CountryPageContent locale="pt" country={country} />);
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(heading);
    expect(screen.getByText(label)).toBeTruthy();
  });
});

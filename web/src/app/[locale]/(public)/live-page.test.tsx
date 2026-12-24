import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { findBySlug } from "@/lib/country-stats";
import { countriesFile } from "@/lib/country-stats/countries-source";
import { resetLiveCountries } from "@/lib/country-stats/live";
import { roleBySlug } from "@/lib/country-stats/roles";
import type { CountriesFile } from "@/lib/country-stats/types";
import { validateCountriesFile } from "@/lib/country-stats/validate";

import { CountryPageContent } from "./country/content";
import { CountryRolePageContent } from "./country-role/content";

// The live answer drives the whole page (maintainer, 2026-12-24): numbers, which rows and companies, their order,
// which sections show, and the date, drawn by the page's own components. These render the real page, answer
// `/v1/public/countries` with an edited copy of the fixture, and look at what the page then shows.

type Mutable<T> = { -readonly [K in keyof T]: Mutable<T[K]> };
type Draft = Mutable<CountriesFile>;

const build = countriesFile();
const mx = findBySlug("en", "mexico");
const ar = findBySlug("en", "argentina");
const cl = findBySlug("en", "chile");
const br = findBySlug("en", "brazil");
const design = roleBySlug("en", "design");
if (!mx || !ar || !cl || !br || !design) {
  throw new Error("fixture is missing a country or the design job type: test setup is broken");
}

/** The fixture a day later, with `change` applied; the page asks for it and gets it. */
function answer(change: (draft: Draft) => void, generated = "2026-12-01"): void {
  const draft = structuredClone(build) as Draft;
  draft.generated = generated;
  for (const c of draft.countries) {
    c.updated = generated;
  }
  change(draft);
  // The edited answer must itself be a valid countries.v1 document, or the page rightly ignores it.
  expect(validateCountriesFile(draft)).toEqual([]);
  vi.stubGlobal(
    "fetch",
    vi.fn(() => Promise.resolve(new Response(JSON.stringify(draft), { status: 200 }))),
  );
}

const country = (draft: Draft, iso2: string): Draft["countries"][number] => {
  const found = draft.countries.find((c) => c.iso2 === iso2);
  if (found === undefined) throw new Error(`no ${iso2}`);
  return found;
};

/** Adds `n` eligible remote jobs of the job type `key` to a country, keeping the document consistent. */
function addJobs(d: Draft, iso2: string, key: string, n: number): void {
  const c = country(d, iso2);
  // eslint-disable-next-line security/detect-object-injection -- key is a literal job type of the fixture
  const role = c.roles[key];
  if (role === undefined) throw new Error(`no ${iso2} ${key}`);
  role.eligible_jobs += n;
  role.by_work_mode.remote = (role.by_work_mode.remote ?? 0) + n;
  // eslint-disable-next-line security/detect-object-injection -- same
  c.by_role_family[key] = (c.by_role_family[key] ?? 0) + n;
  c.eligible_jobs += n;
  c.by_work_mode.remote = (c.by_work_mode.remote ?? 0) + n;
}

/** The answer no longer has the job type `key`. */
function dropRole(d: Draft, key: string): void {
  d.role_families = d.role_families.filter((f) => f.key !== key);
  for (const c of d.countries) {
    c.roles = Object.fromEntries(Object.entries(c.roles).filter(([k]) => k !== key));
    c.by_role_family = Object.fromEntries(Object.entries(c.by_role_family).filter(([k]) => k !== key));
  }
}

beforeEach(resetLiveCountries);
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const names = (container: HTMLElement): string[] =>
  [...container.querySelectorAll("ul li span:first-child")].map((s) => s.textContent);

describe("country page, live answer", () => {
  const page = (c = mx) => render(<CountryPageContent locale="en" country={c} />);

  it("shows a company the build did not have, first, and the answer's date", async () => {
    answer((d) => {
      country(d, "MX").top_companies.unshift({ name: "Zephyr Test Co", count: 30 });
    });
    const { container } = page();
    await screen.findByText("Zephyr Test Co");
    expect(names(container)[0]).toBe("Zephyr Test Co");
    expect(screen.getByText(/last update 12\/1\/2026/i)).toBeTruthy();
  });

  it("puts the job types in the order of the answer", async () => {
    answer((d) => {
      addJobs(d, "MX", "security", 87);
    });
    page();
    await waitFor(() => {
      expect(screen.getAllByRole("link").map((a) => a.getAttribute("href"))).toContain("/en/tech-jobs/mexico/security");
    });
    const rows = screen
      .getAllByRole("link")
      .filter((a) => /^\/en\/tech-jobs\/mexico\/[a-z-]+$/.test(a.getAttribute("href") ?? ""));
    expect(rows.slice(0, 2).map((a) => a.getAttribute("href"))).toEqual([
      "/en/tech-jobs/mexico/security",
      "/en/tech-jobs/mexico/design",
    ]);
  });

  it("drops a job type the answer no longer has", async () => {
    answer((d) => {
      dropRole(d, "design");
    });
    page();
    await waitFor(() => {
      expect(screen.queryByRole("link", { name: /Design/ })).toBeNull();
    });
    expect(screen.getByText("10 more job types")).toBeTruthy(); // was 11 beyond the first four
  });

  it("shows the salary card when the answer crosses the threshold, and hides it again under it", async () => {
    expect(screen.queryByText(/Typical range/)).toBeNull();
    answer((d) => {
      const a = country(d, "AR");
      a.salaried_jobs = 12;
      a.salary_ranges = { currency: "USD", p25: 1100, p50: 1800, p75: 2900 };
    });
    page(ar);
    expect(screen.getByText(/Not enough salaried postings yet/)).toBeTruthy();
    await screen.findByText(/Typical range: USD 1,100–2,900/);
    expect(screen.queryByText(/Not enough salaried postings yet/)).toBeNull();
    cleanup();
    resetLiveCountries();
    answer((d) => {
      country(d, "MX").salaried_jobs = 3;
    });
    page();
    await waitFor(() => {
      expect(screen.getByText(/Not enough salaried postings yet/)).toBeTruthy();
    });
  });

  // The introduction follows the build's visibility while LIVE_INTRO_FOLLOWS_ANSWER is false (page-data.test.ts has both).
  it("keeps the introduction as built: not shown for Chile when the answer takes it to min_jobs, kept for Mexico", async () => {
    answer((d) => {
      addJobs(d, "CL", "engineering", 6);
      country(d, "MX").top_companies.unshift({ name: "Zephyr Test Co", count: 30 });
    });
    const chile = page(cl);
    await waitFor(() => {
      expect(vi.mocked(fetch)).toHaveBeenCalled();
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(chile.container.querySelectorAll("header p")).toHaveLength(1); // the date line only
    cleanup();
    resetLiveCountries();
    const mexico = page();
    await screen.findByText("Zephyr Test Co");
    expect(mexico.container.querySelectorAll("header p").length).toBeGreaterThan(1); // intro still there
  });

  it("draws a country or a job type the build has no page for as text, never a link", async () => {
    answer((d) => {
      const zed = structuredClone(country(d, "BR"));
      Object.assign(zed, {
        iso2: "ZZ",
        names: { en: "Zedland", es: "Zedlandia", pt: "Zedlândia" },
        slugs: { en: "zedland", es: "zedlandia", pt: "zedlandia" },
        eligible_jobs: 500,
      });
      d.countries.push(zed);
      d.role_families.push({
        key: "quux",
        labels: { en: "Quux", es: "Quux", pt: "Quux" },
        slugs: { en: "quux", es: "quux", pt: "quux" },
      });
      for (const c of d.countries) {
        c.roles["quux"] = {
          eligible_jobs: 0,
          by_work_mode: {},
          top_companies: [],
          salaried_jobs: 0,
          english_required_share: 0,
          employment_split: { employee: 0, contractor: 0 },
          usd_salaried_jobs: 0,
        };
        c.by_role_family["quux"] = 0;
      }
      addJobs(d, "MX", "quux", 200);
    });
    const { container } = page();
    const chip = await screen.findByText("Zedland");
    expect(chip.closest("a")).toBeNull();
    const quux = screen.getByText("Quux");
    expect(quux.closest("a")).toBeNull();
    expect(container.querySelectorAll('a[href*="zedland"], a[href*="quux"]')).toHaveLength(0);
    // The built pages keep their links.
    expect(
      within(screen.getByRole("navigation", { name: "Other countries" })).getAllByRole("link").length,
    ).toBeGreaterThan(0);
  });

  it.each([
    ["an equal date", (d: Draft) => (d.generated = build.generated)],
    ["an older date", (d: Draft) => (d.generated = "2026-10-01")],
    ["no such country", (d: Draft) => (d.countries = d.countries.filter((c) => c.iso2 !== "MX"))],
  ])("keeps the page as built for %s", async (_name, change) => {
    answer((d) => {
      addJobs(d, "MX", "design", 7);
      country(d, "MX").top_companies.unshift({ name: "Zephyr Test Co", count: 30 });
      change(d);
    });
    const { container } = page();
    const before = container.innerHTML;
    await waitFor(() => {
      expect(vi.mocked(fetch)).toHaveBeenCalled();
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(container.innerHTML).toBe(before);
    expect(screen.queryByText("Zephyr Test Co")).toBeNull();
  });
});

describe("country by job type page, live answer", () => {
  const page = (c = mx) => render(<CountryRolePageContent locale="en" country={c} family={design} />);

  it("shows the salary card when the answer has bands, and the other countries in the answer's order", async () => {
    answer((d) => {
      const b = country(d, "BR").roles["design"];
      if (b === undefined) throw new Error("no BR design");
      b.usd_salaried_jobs = 12;
      b.usd_salary_range = { p25: 800, p50: 1000, p75: 1200 };
      b.usd_salary_bands = {
        junior: { jobs: 6, p25: 800, p50: 900, p75: 1000 },
        senior: { jobs: 6, p25: 1000, p50: 1100, p75: 1200 },
      };
      b.top_companies.unshift({ name: "Zephyr Test Co", count: 20 });
      addJobs(d, "AR", "design", 99);
    });
    expect(page(br).container.textContent).toContain("Not enough salaries yet");
    expect(await screen.findByText("US$800–1,000")).toBeTruthy();
    expect(screen.getByText("Zephyr Test Co")).toBeTruthy();
    expect(screen.queryByText("Not enough salaries yet")).toBeNull();
    const chips = within(screen.getByRole("navigation", { name: /in other countries/ })).getAllByRole("link");
    expect(chips[0]?.textContent).toBe("Argentina");
  });

  it("keeps the introduction as built: not shown for Chile x design when the answer takes it to min_jobs", async () => {
    answer((d) => {
      addJobs(d, "CL", "design", 19);
      country(d, "BR").roles["design"]?.top_companies.unshift({ name: "Zephyr Test Co", count: 20 });
    });
    page(cl);
    await waitFor(() => {
      expect(vi.mocked(fetch)).toHaveBeenCalled();
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(screen.queryByText(/^Design roles open to people/)).toBeNull();
  });

  it.each([
    ["an equal date", (d: Draft) => (d.generated = build.generated)],
    ["no such country", (d: Draft) => (d.countries = d.countries.filter((c) => c.iso2 !== "MX"))],
    [
      "no such job type",
      (d: Draft) => {
        dropRole(d, "design");
      },
    ],
  ])("keeps the page as built for %s", async (_name, change) => {
    answer((d) => {
      addJobs(d, "MX", "design", 7);
      change(d);
    });
    const { container } = page();
    const before = container.innerHTML;
    await waitFor(() => {
      expect(vi.mocked(fetch)).toHaveBeenCalled();
    });
    await new Promise((resolve) => setTimeout(resolve, 20));
    expect(container.innerHTML).toBe(before);
  });
});

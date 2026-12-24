import { beforeEach, describe, expect, it, vi } from "vitest";

import { countriesFile } from "./countries-source";
import type * as Routes from "./country-routes";
import * as routes from "./country-routes";
import { coverage } from "./coverage-source";
import { coverageCountriesView, coverageView, indexView, LANDING_COUNTRY_COUNT, landingStripView } from "./live-views";
import type { CountryStats, ValidCountriesFile } from "./types";

vi.mock("./country-routes", async (importOriginal) => {
  const real = await importOriginal<typeof Routes>();
  return { ...real, builtCountryLacksIntro: vi.fn(real.builtCountryLacksIntro) };
});

type Mutable<T> = { -readonly [K in keyof T]: Mutable<T[K]> };

const build = countriesFile();
const real = (await vi.importActual<typeof Routes>("./country-routes")).builtCountryLacksIntro;

beforeEach(() => {
  vi.mocked(routes.builtCountryLacksIntro).mockImplementation(real);
});

const draft = (change: (d: Mutable<ValidCountriesFile>) => void): ValidCountriesFile => {
  const copy = structuredClone(build) as Mutable<ValidCountriesFile>;
  change(copy);
  return copy;
};

/** A country this build has never heard of (no page, no slug), cloned from Mexico. */
const stranger = (iso2: string, jobs: number): Mutable<CountryStats> => {
  const mx = structuredClone(build.countries.find((c) => c.iso2 === "MX")) as Mutable<CountryStats>;
  return {
    ...mx,
    iso2,
    eligible_jobs: jobs,
    salaried_jobs: 0,
    names: { en: "Atlantis", es: "Atlantida", pt: "Atlantida" },
  };
};

describe("indexView", () => {
  it("lists the countries with at least min_jobs, most jobs first, each linked to its built page", () => {
    const view = indexView(build, "en");
    expect(view.hasNumbers).toBe(true);
    expect(view.cards.map((c) => [c.iso2, c.jobs, c.path])).toEqual([
      ["BR", 203, "/en/tech-jobs/brazil"],
      ["MX", 142, "/en/tech-jobs/mexico"],
      ["AR", 21, "/en/tech-jobs/argentina"],
      ["CO", 20, "/en/tech-jobs/colombia"],
    ]);
    expect(view.cards[0]?.salaryShare).toBeCloseTo(120 / 203);
  });

  it("shows a country with no built page as plain text (no path), in its place by jobs", () => {
    const view = indexView(
      draft((d) => d.countries.push(stranger("ZZ", 150))),
      "en",
    );
    expect(view.cards.map((c) => c.iso2)).toEqual(["BR", "ZZ", "MX", "AR", "CO"]);
    expect(view.cards.find((c) => c.iso2 === "ZZ")?.path).toBeNull();
  });

  it("hides a country this build knows has no introduction", () => {
    vi.mocked(routes.builtCountryLacksIntro).mockImplementation((iso2) => iso2 === "MX" || real(iso2));
    expect(indexView(build, "en").cards.map((c) => c.iso2)).not.toContain("MX");
  });

  it("removes a country the answer drops, or that falls under min_jobs", () => {
    const view = indexView(
      draft((d) => {
        d.countries = d.countries.filter((c) => c.iso2 !== "BR");
        const co = d.countries.find((c) => c.iso2 === "CO");
        if (co) co.eligible_jobs = 19;
      }),
      "en",
    );
    expect(view.cards.map((c) => c.iso2)).toEqual(["MX", "AR"]);
  });

  it("says there are no numbers when no country has a job", () => {
    const view = indexView(
      draft((d) => {
        for (const c of d.countries) c.eligible_jobs = 0;
      }),
      "en",
    );
    expect(view.hasNumbers).toBe(false);
    expect(view.cards).toEqual([]);
  });

  it("orders ties by the name in the page's language", () => {
    const view = indexView(
      draft((d) => {
        for (const c of d.countries) c.eligible_jobs = c.iso2 === "CL" ? 5 : 50;
      }),
      "es",
    );
    expect(view.cards.map((c) => c.name)).toEqual(["Argentina", "Brasil", "Colombia", "Cuba", "México"]);
  });
});

describe("landingStripView", () => {
  it("takes the first 8 of the index list and counts what it leaves out against every country in the answer", () => {
    const strip = landingStripView(build, "en");
    expect(strip.cards.map((c) => c.iso2)).toEqual(["BR", "MX", "AR", "CO"]);
    expect(strip.more).toBe(build.countries.length - 4);
  });

  it("caps at the landing count and never goes below zero", () => {
    const many = draft((d) => {
      d.countries = Array.from({ length: 12 }, (_, i) => stranger(`Z${String(i)}`, 100 + i));
    });
    const strip = landingStripView(many, "en");
    expect(strip.cards).toHaveLength(LANDING_COUNTRY_COUNT);
    expect(strip.more).toBe(4);
    expect(
      landingStripView(
        draft((d) => (d.countries = [])),
        "en",
      ),
    ).toEqual({ cards: [], more: 0 });
  });

  it("links only the countries this build has a page for", () => {
    const strip = landingStripView(
      draft((d) => d.countries.push(stranger("ZZ", 999))),
      "en",
    );
    expect(strip.cards[0]).toMatchObject({ iso2: "ZZ", path: null });
    expect(strip.cards.filter((c) => c.path === null)).toHaveLength(1);
  });
});

describe("coverageCountriesView", () => {
  it("lists every country with a job, most first, linking only a listed country this build has a page for", () => {
    const rows = coverageCountriesView(build, "en");
    expect(rows?.map((r) => [r.iso2, r.jobs, r.path])).toEqual([
      ["BR", 203, "/en/tech-jobs/brazil"],
      ["MX", 142, "/en/tech-jobs/mexico"],
      ["AR", 21, "/en/tech-jobs/argentina"],
      ["CO", 20, "/en/tech-jobs/colombia"],
      ["CL", 19, null], // under min_jobs: not published
    ]);
  });

  it("does not link a country without a built page, nor an unpublished one this build has a page for", () => {
    vi.mocked(routes.builtCountryLacksIntro).mockImplementation((iso2) => iso2 === "MX" || real(iso2));
    const rows = coverageCountriesView(
      draft((d) => d.countries.push(stranger("ZZ", 300))),
      "en",
    );
    expect(rows?.find((r) => r.iso2 === "ZZ")?.path).toBeNull();
    expect(rows?.find((r) => r.iso2 === "MX")?.path).toBeNull(); // built, but no introduction
    expect(rows?.find((r) => r.iso2 === "BR")?.path).toBe("/en/tech-jobs/brazil");
  });

  it("is undefined without numbers", () => {
    const none = draft((d) => {
      for (const c of d.countries) c.eligible_jobs = 0;
    });
    expect(coverageCountriesView(none, "en")).toBeUndefined();
  });
});

describe("coverageView", () => {
  it("carries the date, total, board names and companies", () => {
    const file = coverage();
    const view = coverageView(file);
    expect(view).toMatchObject({ generated: file.generated, total: file.total_open_jobs, empty: false });
    expect(view.boards).toHaveLength(file.boards.length);
    expect(view.boards[0]).toEqual({
      key: file.boards[0]?.key,
      name: file.boardName(file.boards[0]?.key ?? ""),
      jobs: file.boards[0]?.open_jobs,
    });
    expect(view.companies).toEqual(file.companies);
  });

  it("is empty with no boards and no companies", () => {
    expect(coverageView({ ...coverage(), total_open_jobs: 0, boards: [], companies: [] }).empty).toBe(true);
  });
});

import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { LiveLandingCountries } from "@/components/public/landing-countries";
import { countriesFile } from "@/lib/country-stats/countries-source";
import type { CoverageFile } from "@/lib/country-stats/coverage";
import { coverage } from "@/lib/country-stats/coverage-source";
import { resetLiveCountries } from "@/lib/country-stats/live";
import { coverageCountriesView, coverageView, indexView, landingStripView } from "@/lib/country-stats/live-views";
import type { ValidCountriesFile } from "@/lib/country-stats/types";
import { validateCountriesFile } from "@/lib/country-stats/validate";

import { LiveCountriesIndex } from "./countries/live-index";
import { LiveCoverage } from "./coverage/live-coverage";

// The index, the landing strip and the Coverage page draw from a live answer when it is valid and strictly newer than the
// document the build used (v1-67). These render the real islands and answer the two same-origin paths.

type Mutable<T> = { -readonly [K in keyof T]: Mutable<T[K]> };
type Draft = Mutable<ValidCountriesFile>;

const build = countriesFile();
// JSON drops `boardName`, a function: what is left is the coverage.v1 document itself.
const coverageBuild = JSON.parse(JSON.stringify(coverage())) as CoverageFile;

function countriesAnswer(change: (d: Draft) => void, generated = "2026-12-01"): Draft {
  const draft = structuredClone(build) as Draft;
  draft.generated = generated;
  change(draft);
  expect(validateCountriesFile(draft)).toEqual([]);
  return draft;
}

/** Answers each path with its document; a path with none is a 404. Returns the paths asked, in order. */
function serve(documents: Readonly<Record<string, unknown>>): string[] {
  const asked: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn((path: string) => {
      asked.push(path);
      // eslint-disable-next-line security/detect-object-injection -- path is one of this test's two literal paths
      const body = documents[path];
      return Promise.resolve(
        body === undefined
          ? new Response("nope", { status: 404 })
          : new Response(JSON.stringify(body), { status: 200 }),
      );
    }),
  );
  return asked;
}

beforeEach(resetLiveCountries);
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const country = (d: Draft, iso2: string): Draft["countries"][number] => {
  const found = d.countries.find((c) => c.iso2 === iso2);
  if (found === undefined) throw new Error(`no ${iso2}`);
  return found;
};

/** Adds `n` eligible remote jobs of a job type to a country, keeping the document consistent. */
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

const dropCountry = (d: Draft, iso2: string): void => {
  d.countries = d.countries.filter((c) => c.iso2 !== iso2);
};

const settle = (): Promise<void> => new Promise((resolve) => setTimeout(resolve, 20));

describe("countries index", () => {
  const view = () => <LiveCountriesIndex locale="en" build={indexView(build, "en")} generated={build.generated} />;
  const links = (c: HTMLElement): string[] => [...c.querySelectorAll("a")].map((a) => a.textContent);

  it("keeps the built cards for an answer that is not newer, and asks once", async () => {
    const asked = serve({ "/v1/public/countries": { ...build } });
    const { container } = render(view());
    const before = container.innerHTML;
    await settle();
    expect(container.innerHTML).toBe(before);
    expect(asked).toEqual(["/v1/public/countries"]);
  });

  it("follows a newer answer's figures, order and membership, as text for a country this build has no page for", async () => {
    const answer = countriesAnswer((d) => {
      addJobs(d, "CL", "engineering", 6); // 25: newly qualifies
      dropCountry(d, "BR"); // gone from the answer
      const stranger = structuredClone(country(d, "MX"));
      Object.assign(stranger, {
        iso2: "ZZ",
        eligible_jobs: 300,
        slugs: { en: "atlantis", es: "atlantis", pt: "atlantis" },
      });
      Object.assign(stranger.names, { en: "Atlantis", es: "Atlantis", pt: "Atlantis" });
      d.countries.push(stranger);
    });
    serve({ "/v1/public/countries": answer });
    const { container } = render(view());
    await waitFor(() => {
      expect(container.textContent).toContain("Atlantis");
    });
    expect([...container.querySelectorAll("strong")].map((s) => s.textContent)).toEqual([
      "Atlantis",
      "Mexico",
      "Chile",
      "Argentina",
      "Colombia",
    ]);
    const atlantis = screen.getByText("Atlantis").parentElement;
    expect(atlantis?.tagName).toBe("DIV"); // no page in this build: the same card, as text
    expect(atlantis?.className).toBe(screen.getByText("Mexico").parentElement?.className);
    expect(links(container)).not.toContain("Atlantis");
  });

  it("swaps the cards for the 'no numbers' card and back (a build with no numbers and an answer with numbers)", async () => {
    const none = countriesAnswer((d) => {
      d.countries = [];
    });
    serve({ "/v1/public/countries": none });
    const first = render(view());
    await waitFor(() => {
      expect(first.container.textContent).toContain("No numbers yet");
    });
    expect(first.container.querySelectorAll("a")).toHaveLength(0);
    first.unmount();

    resetLiveCountries();
    serve({ "/v1/public/countries": countriesAnswer(() => undefined) });
    const noNumbersBuild = indexView(none, "en");
    const second = render(<LiveCountriesIndex locale="en" build={noNumbersBuild} generated={build.generated} />);
    expect(second.container.textContent).toContain("No numbers yet");
    await waitFor(() => {
      expect(second.container.querySelectorAll("a")).toHaveLength(4);
    });
    expect(second.container.textContent).not.toContain("No numbers yet");
  });
});

describe("landing strip", () => {
  const strip = () => (
    <LiveLandingCountries locale="en" build={landingStripView(build, "en")} generated={build.generated} />
  );

  it("follows a newer answer's top countries and '+N more'", async () => {
    serve({
      "/v1/public/countries": countriesAnswer((d) => {
        dropCountry(d, "BR");
        addJobs(d, "CL", "engineering", 481);
      }),
    });
    const { container } = render(strip());
    await waitFor(() => {
      expect(container.textContent).toContain("Chile");
    });
    expect([...container.querySelectorAll("a")].map((a) => a.getAttribute("href"))).toEqual([
      "/en/tech-jobs/chile",
      "/en/tech-jobs/mexico",
      "/en/tech-jobs/argentina",
      "/en/tech-jobs/colombia",
      "/en/countries",
    ]);
    expect(container.textContent).toContain("+ 1 more country");
  });

  it("shows no band when the answer lists no country, and the band when the build had none", async () => {
    serve({
      "/v1/public/countries": countriesAnswer((d) => {
        d.countries = [];
      }),
    });
    const gone = render(strip());
    await waitFor(() => {
      expect(gone.container.querySelector("#countries")).toBeNull();
    });
    gone.unmount();
    resetLiveCountries();
    serve({ "/v1/public/countries": countriesAnswer(() => undefined) });
    const appears = render(
      <LiveLandingCountries locale="en" build={{ cards: [], more: 0 }} generated={build.generated} />,
    );
    expect(appears.container.querySelector("#countries")).toBeNull();
    await waitFor(() => {
      expect(appears.container.querySelector("#countries")).not.toBeNull();
    });
    expect(appears.container.querySelectorAll("[data-reveal]")).toHaveLength(0); // the reveal observer is already set up
  });
});

describe("coverage page", () => {
  const page = (coverageGenerated = coverageBuild.generated, countriesGenerated = build.generated) => (
    <LiveCoverage
      locale="en"
      build={coverageView({ ...coverageBuild, generated: coverageGenerated })}
      buildCountries={coverageCountriesView(build, "en")}
      countriesGenerated={countriesGenerated}
    />
  );
  const newerCoverage = { ...coverageBuild, generated: "2026-12-01", total_open_jobs: 999 };

  it("updates the date, total, boards and companies from the coverage answer, and asks for each answer once", async () => {
    const asked = serve({
      "/v1/public/coverage": {
        ...newerCoverage,
        companies: [{ name: "Zephyr Test Co", open_jobs: 99 }, ...coverageBuild.companies],
      },
    });
    const { container } = render(page());
    await waitFor(() => {
      expect(container.textContent).toContain("Zephyr Test Co");
    });
    expect(container.textContent).toContain("12/1/2026");
    expect(container.textContent).toContain("999");
    const paths = [...asked];
    paths.sort((a, b) => a.localeCompare(b));
    expect(paths).toEqual(["/v1/public/countries", "/v1/public/coverage"]);
  });

  it("gates the countries card on the countries build's own date, not the coverage date", async () => {
    // Coverage was built on Dec 5, the countries file on Nov 30. A countries answer of Dec 1 is newer than the countries
    // data it replaces, though older than the coverage date: it must apply. A gate on the coverage date would refuse it.
    serve({
      "/v1/public/countries": countriesAnswer((d) => {
        addJobs(d, "AR", "engineering", 4979);
      }),
    });
    const { container } = render(page("2026-12-05"));
    await waitFor(() => {
      expect(container.textContent).toContain("5,000 jobs");
    });
    expect(container.textContent).toContain("12/5/2026"); // the date line is the coverage answer's, unchanged
  });

  it("leaves the countries card as built when the countries answer is not newer, though the coverage answer applies", async () => {
    serve({
      "/v1/public/coverage": newerCoverage,
      "/v1/public/countries": countriesAnswer((d) => {
        addJobs(d, "AR", "engineering", 4979);
      }, build.generated),
    });
    const { container } = render(page());
    await waitFor(() => {
      expect(container.textContent).toContain("999");
    });
    await settle();
    expect(container.textContent).not.toContain("5,000");
  });

  it("drops the countries card and stat when the newer countries answer has no numbers", async () => {
    serve({
      "/v1/public/countries": countriesAnswer((d) => {
        d.countries = [];
      }),
    });
    const { container } = render(page());
    expect(within(container).getByText("By country")).toBeTruthy();
    await waitFor(() => {
      expect(container.textContent).not.toContain("Mexico");
    });
    expect(container.querySelectorAll("h2")).toHaveLength(2); // boards and companies
  });

  it("links a country only when it is published and this build has its page", () => {
    const { container } = render(page());
    const rows = [...container.querySelectorAll("li")].filter((li) => li.textContent.includes("Chile"));
    expect(rows).toHaveLength(1);
    expect(rows[0]?.querySelector("a")).toBeNull(); // 19 jobs: under min_jobs, built but not published
    expect(container.querySelector('a[href="/en/tech-jobs/brazil"]')).not.toBeNull();
  });

  it("shows the empty state for an empty answer, and the full page when an empty build meets one with jobs", async () => {
    serve({
      "/v1/public/coverage": {
        ...coverageBuild,
        generated: "2026-12-01",
        total_open_jobs: 0,
        boards: [],
        companies: [],
      },
    });
    const first = render(page());
    await waitFor(() => {
      expect(first.container.textContent).toContain("We're still gathering coverage");
    });
    expect(first.container.textContent).not.toContain("By source");
    first.unmount();

    resetLiveCountries();
    serve({ "/v1/public/coverage": newerCoverage });
    const emptyBuild = coverageView({ ...coverageBuild, total_open_jobs: 0, boards: [], companies: [] });
    const second = render(
      <LiveCoverage locale="en" build={emptyBuild} buildCountries={undefined} countriesGenerated={build.generated} />,
    );
    expect(second.container.textContent).toContain("We're still gathering coverage");
    await waitFor(() => {
      expect(second.container.textContent).toContain("999");
    });
    expect(second.container.textContent).not.toContain("We're still gathering coverage");
  });
});

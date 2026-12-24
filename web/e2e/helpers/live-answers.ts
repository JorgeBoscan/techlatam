// The mocked live answers of `/v1/public/countries` and `/v1/public/coverage` (v1-67): the repo's fixtures a day later,
// edited so the page has something to change. Shared by the live-answer specs and the design rows.
import { readFileSync } from "node:fs";

import type { Page, Route } from "@playwright/test";

export const COUNTRIES_PATH = "/v1/public/countries";
export const COVERAGE_PATH = "/v1/public/coverage";

type Json = Record<string, unknown>;
export interface Country {
  iso2: string;
  eligible_jobs: number;
  by_work_mode: { remote?: number };
  by_role_family: Record<string, number>;
  roles: Record<string, { eligible_jobs: number; by_work_mode: { remote?: number } }>;
  slugs: Record<string, string>;
  names: Record<string, string>;
}
export interface Countries {
  generated: string;
  countries: Country[];
}
export interface Coverage {
  generated: string;
  total_open_jobs: number;
  boards: { key: string; open_jobs: number }[];
  companies: { name: string; open_jobs: number }[];
}

const read = (name: string): Json => {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- a fixed path inside this repo
  const text = readFileSync(new URL(`../../fixtures/${name}`, import.meta.url), "utf8");
  return JSON.parse(text) as Json;
};
export const COUNTRIES = read("countries.json") as unknown as Countries;
export const COVERAGE = read("coverage.json") as unknown as Coverage;

export const country = (file: Countries, iso2: string): Country => {
  const found = file.countries.find((c) => c.iso2 === iso2);
  if (found === undefined) throw new Error(`fixture is missing ${iso2}`);
  return found;
};

/** Adds `n` eligible remote jobs of the job type `key` to a country, keeping the document consistent. */
export function addJobs(file: Countries, iso2: string, key: string, n: number): void {
  const c = country(file, iso2);
  // eslint-disable-next-line security/detect-object-injection -- key is a literal job type of the fixture
  const role = c.roles[key];
  if (role === undefined) throw new Error(`fixture is missing ${iso2} ${key}`);
  role.eligible_jobs += n;
  role.by_work_mode.remote = (role.by_work_mode.remote ?? 0) + n;
  // eslint-disable-next-line security/detect-object-injection -- same
  c.by_role_family[key] = (c.by_role_family[key] ?? 0) + n;
  c.eligible_jobs += n;
  c.by_work_mode.remote = (c.by_work_mode.remote ?? 0) + n;
}

/** The countries fixture a day later, edited by `change`. */
export function newerCountries(change: (file: Countries) => void, generated = "2026-12-01"): string {
  const file = structuredClone(COUNTRIES);
  file.generated = generated;
  change(file);
  return JSON.stringify(file);
}

/** The coverage fixture a day later, edited by `change`. */
export function newerCoverage(change: (file: Coverage) => void, generated = "2026-12-01"): string {
  const file = structuredClone(COVERAGE);
  file.generated = generated;
  change(file);
  return JSON.stringify(file);
}

/** Only numbers: the same countries in the same order, each with one more job. */
export const numbersOnly = (file: Countries): void => {
  addJobs(file, "BR", "engineering", 1);
  addJobs(file, "MX", "engineering", 1);
};

/** Chile qualifies, Brazil and Colombia drop out, and Atlantis, a country this build has no page for, leads. */
export const reshaped = (file: Countries): void => {
  addJobs(file, "CL", "engineering", 6);
  // Brazil and Colombia are gone: Atlantis, Mexico, Chile and Argentina stay four cards, so no row is added or removed.
  file.countries = file.countries.filter((c) => c.iso2 !== "BR" && c.iso2 !== "CO");
  const atlantis = structuredClone(country(file, "MX"));
  Object.assign(atlantis, {
    iso2: "ZZ",
    eligible_jobs: 300,
    slugs: { en: "atlantis", es: "atlantis", pt: "atlantis" },
  });
  Object.assign(atlantis.names, { en: "Atlantis", es: "Atlantis", pt: "Atlantis" });
  file.countries.push(atlantis);
};

/** `reshaped` and two more countries with no page here: the landing strip (four cards and its link) gains a row. */
export const moreCountries = (file: Countries): void => {
  reshaped(file);
  for (const [iso2, name, jobs] of [
    ["ZY", "Lemuria", 290],
    ["ZX", "Mu", 280],
  ] as const) {
    const copy = structuredClone(country(file, "ZZ"));
    Object.assign(copy, {
      iso2,
      eligible_jobs: jobs,
      slugs: { en: name.toLowerCase(), es: name.toLowerCase(), pt: name.toLowerCase() },
    });
    Object.assign(copy.names, { en: name, es: name, pt: name });
    file.countries.push(copy);
  }
};

export const noNumbers = (file: Countries): void => {
  file.countries = [];
};

/** Answers `path` with `body` (a JSON document) on every later load of `page`. */
export async function serve(page: Page, path: string, body: string): Promise<void> {
  await page.route(`**${path}`, (route: Route) =>
    route.fulfill({ status: 200, contentType: "application/json", body }),
  );
}

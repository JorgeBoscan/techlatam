import { describe, expect, it } from "vitest";

import { countriesFile } from "./countries-source";
import { usableLive, usableLiveList } from "./live-merge";
import type { ValidCountriesFile } from "./types";

type Mutable<T> = { -readonly [K in keyof T]: Mutable<T[K]> };

const build = countriesFile();

/** The fixture on `generated`, with `change` applied. */
function answer(
  generated: string,
  change: (draft: Mutable<ValidCountriesFile>) => void = () => undefined,
): ValidCountriesFile {
  const draft = structuredClone(build) as Mutable<ValidCountriesFile>;
  draft.generated = generated;
  change(draft);
  return draft;
}

describe("usableLive", () => {
  it("takes a strictly newer answer that has the country, and the job type", () => {
    const live = answer("2026-12-01");
    expect(usableLive(live, build.generated, "MX")).toBe(live);
    expect(usableLive(live, build.generated, "MX", "design")).toBe(live);
  });

  it.each([
    ["an equal date", build.generated],
    ["an older date", "2026-10-01"],
  ])("keeps the build for %s", (_name, generated) => {
    expect(usableLive(answer(generated), build.generated, "MX")).toBeNull();
  });

  it("keeps the build when the answer has no such country", () => {
    const live = answer("2026-12-01", (d) => {
      d.countries = d.countries.filter((c) => c.iso2 !== "MX");
    });
    expect(usableLive(live, build.generated, "MX")).toBeNull();
    expect(usableLive(live, build.generated, "MX", "design")).toBeNull();
  });

  it("keeps the build of a job type page when the country has no such job type, but takes it for the country page", () => {
    const live = answer("2026-12-01", (d) => {
      const mx = d.countries.find((c) => c.iso2 === "MX");
      if (mx !== undefined) mx.roles = Object.fromEntries(Object.entries(mx.roles).filter(([k]) => k !== "design"));
    });
    expect(usableLive(live, build.generated, "MX", "design")).toBeNull();
    expect(usableLive(live, build.generated, "MX")).toBe(live);
  });
});

describe("usableLiveList", () => {
  it("takes a strictly newer answer, with no country check", () => {
    const live = answer("2026-12-01", (d) => {
      d.countries = [];
    });
    expect(usableLiveList(live, build.generated)).toBe(live);
  });

  it.each([
    ["an equal date", build.generated],
    ["an older date", "2026-10-01"],
    ["no date", ""],
  ])("keeps the build for %s", (_name, generated) => {
    expect(usableLiveList(answer(generated), build.generated)).toBeNull();
  });

  it("gates a coverage answer by its own date", () => {
    expect(usableLiveList({ generated: "2026-12-02" }, "2026-12-01")).not.toBeNull();
    expect(usableLiveList({ generated: "2026-12-01" }, "2026-12-01")).toBeNull();
  });
});

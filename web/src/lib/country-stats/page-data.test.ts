import { describe, expect, it } from "vitest";

import { countriesFile } from "./countries-source";
import { countryView, introShown, LIVE_INTRO_FOLLOWS_ANSWER, roleView } from "./page-data";

// The one switch in page-data.ts, pending the maintainer's answer: does the live answer decide whether the
// introduction shows? Both settings are tested; the shipped default is "keep the build's visibility".

type Mutable<T> = { -readonly [K in keyof T]: Mutable<T[K]> };
const file = countriesFile();
const TEXT = ["An introduction."];

/** The fixture with Chile (19 jobs, under min_jobs 20) and its design job type (6) taken to 25 and 25 jobs. */
function chileOver(): typeof file {
  const draft = structuredClone(file) as Mutable<typeof file>;
  const cl = draft.countries.find((c) => c.iso2 === "CL");
  if (cl === undefined) throw new Error("no CL");
  cl.eligible_jobs = 25;
  const design = cl.roles["design"];
  if (design === undefined) throw new Error("no CL design");
  design.eligible_jobs = 25;
  return draft;
}

describe("the live introduction switch", () => {
  it("ships set to keep the build's visibility", () => {
    expect(LIVE_INTRO_FOLLOWS_ANSWER).toBe(false);
  });

  it.each([
    ["keeps it hidden where the build hid it", false, 25, false, false],
    ["keeps it shown where the build showed it, even under min_jobs", true, 5, false, true],
    ["shows it when the answer has min_jobs, though the build hid it", false, 25, true, true],
    ["hides it when the answer is under min_jobs, though the build showed it", true, 5, true, false],
  ])("%s", (...[, built, jobs, follows, expected]) => {
    expect(introShown(built, jobs, 20, follows)).toBe(expected);
  });

  it("builds the country view's introduction from the setting", () => {
    const live = chileOver();
    const hidden = { text: TEXT, built: false };
    expect(countryView(live, { iso2: "CL", locale: "en", intro: hidden, follows: false })?.intro).toEqual([]);
    expect(countryView(live, { iso2: "CL", locale: "en", intro: hidden, follows: true })?.intro).toEqual(TEXT);
    const shown = { text: TEXT, built: true };
    expect(countryView(file, { iso2: "CL", locale: "en", intro: shown, follows: false })?.intro).toEqual(TEXT);
    expect(countryView(file, { iso2: "CL", locale: "en", intro: shown, follows: true })?.intro).toEqual([]); // 19 jobs, under min_jobs
  });

  it("builds the job type view's introduction from the setting", () => {
    const live = chileOver();
    const hidden = { text: TEXT, built: false };
    expect(roleView(live, "design", { iso2: "CL", locale: "en", intro: hidden, follows: false })?.intro).toEqual([]);
    expect(roleView(live, "design", { iso2: "CL", locale: "en", intro: hidden, follows: true })?.intro).toEqual(TEXT);
    const shown = { text: TEXT, built: true };
    expect(roleView(file, "design", { iso2: "CL", locale: "en", intro: shown, follows: true })?.intro).toEqual([]); // 6 jobs
    expect(roleView(file, "design", { iso2: "CL", locale: "en", intro: shown, follows: false })?.intro).toEqual(TEXT);
  });
});

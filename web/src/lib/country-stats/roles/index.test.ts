import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { allCountries, isRolePublished } from "../index";
import type { RoleStats } from "../types";
import { hasRoleIntro, roleIntroFiles, validateRoleIntroSets } from "../validate-intro";
import { roleBySlug, roleFamilies, roleOf, rolesByCount } from "./index";

const country = (iso2: string) => {
  const found = allCountries().find((c) => c.iso2 === iso2);
  if (found === undefined) throw new Error(`fixture has no ${iso2}`);
  return found;
};

function designOf(iso2: string): RoleStats {
  const role = roleOf(country(iso2), "design");
  if (role === undefined) throw new Error(`fixture has no design figures for ${iso2}`);
  return role;
}

describe("job type helpers over the figures file", () => {
  it("lists the 15 job types in taxonomy order", () => {
    expect(roleFamilies().map((r) => r.key)).toHaveLength(15);
    expect(roleFamilies()[0]?.key).toBe("engineering");
  });

  it("reads one country's figures for a job type", () => {
    expect(roleOf(country("MX"), "design")?.eligible_jobs).toBe(52);
  });

  it("orders a country's job types by count, ties in taxonomy order", () => {
    const keys = rolesByCount(country("MX")).map((r) => r.family.key);
    expect(keys.slice(0, 4)).toEqual(["design", "engineering", "data", "product"]);
    // qa, sales and marketing all have 3 and security has 3: taxonomy order breaks the tie.
    expect(keys.slice(5, 9)).toEqual(["security", "qa", "sales", "marketing"]);
  });

  it("finds a job type by its slug in each locale", () => {
    expect(roleBySlug("es", "diseno")?.key).toBe("design");
    expect(roleBySlug("pt", "pessoas-e-rh")?.key).toBe("people_hr");
    expect(roleBySlug("en", "diseno")).toBeUndefined();
  });
});

describe("isRolePublished (FR-006)", () => {
  const mxDesign = designOf("MX");
  it("publishes Mexico x design: 52 jobs and an introduction", () => {
    expect(isRolePublished(country("MX"), "design")).toBe(true);
  });

  it("does not publish Chile x design: 6 jobs is below min_jobs", () => {
    expect(isRolePublished(country("CL"), "design")).toBe(false);
  });

  it("publishes exactly at min_jobs and not one below", () => {
    const at = (jobs: number) => ({
      iso2: "MX",
      roles: { design: { ...mxDesign, eligible_jobs: jobs } },
    });
    expect(isRolePublished(at(20), "design")).toBe(true);
    expect(isRolePublished(at(19), "design")).toBe(false);
  });

  it("does not publish a job type with no introduction, however many jobs", () => {
    const mx = country("MX");
    expect(
      isRolePublished({ iso2: mx.iso2, roles: { ...mx.roles, nothing_written: designOf("MX") } }, "nothing_written"),
    ).toBe(false);
  });
});

describe("job type introductions on disk", () => {
  let root = "";
  const write = (rel: string, text: string): void => {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- a temp directory this test created.
    mkdirSync(join(root, rel, ".."), { recursive: true });
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- same temp directory.
    writeFileSync(join(root, rel), text);
  };
  const full = (dir: string, name: string, text = "Hello {in_country}."): void => {
    for (const lang of ["en", "es", "pt"]) write(`${dir}/${name}.${lang}.md`, text);
  };
  afterEach(() => {
    rmSync(root, { recursive: true, force: true });
  });
  const fresh = (): void => {
    root = mkdtempSync(join(tmpdir(), "roles-"));
  };

  it("uses the country's override when its set is complete, the type's own otherwise", () => {
    fresh();
    full("roles", "design");
    full("country-roles", "MX.design", "Only for {country}.");
    expect(roleIntroFiles("MX", "design", root)?.en).toContain("country-roles/MX.design.en.md");
    expect(roleIntroFiles("BR", "design", root)?.en).toContain("roles/design.en.md");
  });

  it("has no introduction when a language is missing or empty", () => {
    fresh();
    write("roles/design.en.md", "x");
    write("roles/design.es.md", "x");
    write("roles/design.pt.md", "   \n");
    expect(hasRoleIntro("MX", "design", root)).toBe(false);
  });

  it("fails the build for a half-written type set or override set", () => {
    fresh();
    write("roles/design.en.md", "x");
    full("country-roles", "MX.data");
    write("country-roles/BR.data.en.md", "x");
    const bad = validateRoleIntroSets([{ iso2: "MX" }, { iso2: "BR" }], ["design", "data"], root);
    expect(bad.map((v) => v.country).sort((a, b) => a.localeCompare(b))).toEqual([
      "BR/data",
      "BR/data",
      "design",
      "design",
    ]);
  });

  it("is fine with no introduction at all", () => {
    fresh();
    expect(validateRoleIntroSets([{ iso2: "MX" }], ["design"], root)).toEqual([]);
  });

  it("fails the build for an unknown placeholder", () => {
    fresh();
    full("roles", "design", "Jobs for people {in_country} and {nation}.");
    const bad = validateRoleIntroSets([], ["design"], root);
    expect(bad).toHaveLength(3);
    expect(bad[0]?.message).toContain("{nation}");
  });
});

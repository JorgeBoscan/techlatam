import { readFileSync } from "node:fs";
import { resolve } from "node:path";

import { describe, expect, it } from "vitest";

import emptyData from "../../../fixtures/coverage.empty.json";
import coverageData from "../../../fixtures/coverage.json";
import {
  BOARD_REQUIRED,
  COMPANY_REQUIRED,
  COVERAGE_REQUIRED,
  isCoverageEmpty,
  loadCoverage,
  validateCoverageFile,
} from "./coverage";

const valid = {
  version: 1,
  generated: "2026-12-05",
  total_open_jobs: 3,
  boards: [{ key: "himalayas", open_jobs: 2 }],
  companies: [{ name: "Acme Robotics", open_jobs: 1 }],
};

function fields(data: unknown): string[] {
  return validateCoverageFile(data).map((v) => v.field);
}

describe("validateCoverageFile", () => {
  it("accepts the data fixture and the empty fixture", () => {
    expect(validateCoverageFile(coverageData)).toEqual([]);
    expect(validateCoverageFile(emptyData)).toEqual([]);
  });

  it("rejects an extra field at any level (no field for a title, link or id can be added)", () => {
    expect(fields({ ...valid, extra: 1 })).toContain("(file).extra");
    expect(fields({ ...valid, boards: [{ key: "himalayas", open_jobs: 2, url: "x" }] })).toContain("boards[0].url");
    expect(fields({ ...valid, companies: [{ name: "Acme", open_jobs: 1, title: "x" }] })).toContain(
      "companies[0].title",
    );
  });

  it("rejects open_jobs: 0 (a company or board with nothing open is not listed)", () => {
    expect(fields({ ...valid, companies: [{ name: "Acme", open_jobs: 0 }] })).toContain("companies[0].open_jobs");
    expect(fields({ ...valid, boards: [{ key: "himalayas", open_jobs: 0 }] })).toContain("boards[0].open_jobs");
  });

  it("rejects a source key it cannot name, and a company or source with the wrong shape", () => {
    expect(fields({ ...valid, boards: [{ key: "not-a-source", open_jobs: 1 }] })).toContain("boards[0].key");
    expect(fields({ ...valid, companies: [{ name: "", open_jobs: 1 }] })).toContain("companies[0].name");
    expect(fields({ ...valid, generated: "5 December" })).toContain("generated");
    expect(fields({ ...valid, version: 2 })).toContain("version");
  });

  it("accepts the settings key for Get on Board, which the Go aggregate writes", () => {
    const file = { ...valid, boards: [{ key: "getonbrd", open_jobs: 2 }] };
    expect(validateCoverageFile(file)).toEqual([]);
    expect(loadCoverage(file).boardName("getonbrd")).toBe("Get on Board");
  });

  it("accepts and names every ATS source the Go aggregate writes", () => {
    const names = {
      greenhouse: "Greenhouse",
      lever: "Lever",
      ashby: "Ashby",
      gem: "Gem",
      teamtailor: "Teamtailor",
      workday: "Workday",
    };
    const file = { ...valid, boards: Object.keys(names).map((key) => ({ key, open_jobs: 1 })) };
    expect(validateCoverageFile(file)).toEqual([]);
    for (const [key, name] of Object.entries(names)) expect(loadCoverage(file).boardName(key)).toBe(name);
  });
});

describe("loadCoverage", () => {
  it("fails with every problem named when the file is invalid", () => {
    expect(() => loadCoverage({ ...valid, total_open_jobs: -1 })).toThrow(/total_open_jobs/);
  });

  it("names a board from the Sources page's list", () => {
    expect(loadCoverage(coverageData).boardName("himalayas")).toBe("Himalayas");
  });
});

describe("isCoverageEmpty", () => {
  it("is empty only when there are no boards and no companies", () => {
    expect(isCoverageEmpty(emptyData)).toBe(true);
    expect(isCoverageEmpty(valid)).toBe(false);
    expect(isCoverageEmpty({ boards: [], companies: valid.companies })).toBe(false);
  });
});

describe("coverage.ts stays pinned to schemas/coverage.v1.json", () => {
  // The Go writer validates against this file; the website hand-reimplements it.
  const schema = JSON.parse(readFileSync(resolve(__dirname, "../../../../schemas/coverage.v1.json"), "utf8")) as {
    required: string[];
    properties: {
      boards: { items: { required: string[]; additionalProperties: boolean } };
      companies: { items: { required: string[]; additionalProperties: boolean } };
    };
  };

  it("the required keys match at every level", () => {
    expect(new Set(schema.required)).toEqual(new Set(COVERAGE_REQUIRED));
    expect(new Set(schema.properties.boards.items.required)).toEqual(new Set(BOARD_REQUIRED));
    expect(new Set(schema.properties.companies.items.required)).toEqual(new Set(COMPANY_REQUIRED));
  });

  it("the schema forbids extra keys, as this validator does", () => {
    expect(schema.properties.boards.items.additionalProperties).toBe(false);
    expect(schema.properties.companies.items.additionalProperties).toBe(false);
  });
});

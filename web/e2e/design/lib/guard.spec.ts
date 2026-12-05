import { expect, test } from "@playwright/test";

import { loadRows, type ScreenRow, validateRows } from "./rows";
import { skipWhen } from "./skip";

// Catches broken rows before anyone reviews bad evidence. Runs once, in the
// desktop project. It checks that design files exist; it never opens one.
test.beforeEach(() => {
  skipWhen(test.info().project.name !== "desktop", "the guard runs once");
});

test("every row names an existing design file, checklist and reference and has valid states", async () => {
  expect(validateRows(await loadRows())).toEqual([]);
});

const good: ScreenRow = {
  screen: "not-found",
  design: "NotFound.dc.html",
  checklist: "NotFound.md",
  reference: "NotFound.png",
  route: "/en/x",
  states: [{ name: "default" }, { name: "open", prepare: () => Promise.resolve() }],
};

test.describe("validateRows rejects", () => {
  test("a sound row is accepted", () => {
    expect(validateRows([good])).toEqual([]);
  });
  test("a missing design file", () => {
    expect(validateRows([{ ...good, design: "Nope.dc.html" }])).toEqual([
      "not-found: design file Nope.dc.html does not exist",
    ]);
  });
  test("a missing checklist", () => {
    expect(validateRows([{ ...good, checklist: "Nope.md" }])).toEqual(["not-found: checklist Nope.md does not exist"]);
  });
  test("a missing reference image, in every folder", () => {
    expect(validateRows([{ ...good, reference: "Nope.png" }])).toEqual(
      ["desktop-light", "desktop-dark", "phone-light", "phone-dark"].map(
        (f) => `not-found: reference image ${f}/Nope.png does not exist`,
      ),
    );
  });
  test("a duplicate screen name", () => {
    expect(validateRows([good, good])).toEqual(["not-found: screen name is not unique"]);
  });
  test("a row with no states", () => {
    expect(validateRows([{ ...good, states: [] }])).toEqual(["not-found: no states"]);
  });
  test("an empty widths list", () => {
    expect(validateRows([{ ...good, widths: [] }])).toEqual(["not-found: widths is empty"]);
  });
  test("a non-default state without prepare", () => {
    expect(validateRows([{ ...good, states: [{ name: "open" }] }])).toEqual(["not-found: state open has no prepare"]);
  });
});

import { afterEach, describe, expect, it } from "vitest";

import {
  applicationsStateToSearch,
  parseApplicationsUrlState,
  readStoredView,
  storeView,
} from "./applications-url-state";
import { DEFAULT_APPLICATIONS_STATE } from "./types";

afterEach(() => {
  window.localStorage.clear();
});

describe("parseApplicationsUrlState", () => {
  it("falls back to the given default view, q and showClosed when the URL has none", () => {
    expect(parseApplicationsUrlState(new URLSearchParams(), "board")).toEqual({
      view: "board",
      q: "",
      showClosed: false,
    });
    expect(parseApplicationsUrlState(new URLSearchParams(), "list")).toEqual({
      view: "list",
      q: "",
      showClosed: false,
    });
  });

  it("reads view/q/show_closed from the URL", () => {
    expect(parseApplicationsUrlState(new URLSearchParams("view=list&q=José&show_closed=1"), "board")).toEqual({
      view: "list",
      q: "José",
      showClosed: true,
    });
  });

  it("drops an unrecognised view rather than crashing, falling back to the given default", () => {
    expect(parseApplicationsUrlState(new URLSearchParams("view=kanban"), "board").view).toBe("board");
  });
});

describe("applicationsStateToSearch", () => {
  it("is empty for the default state", () => {
    expect(applicationsStateToSearch(DEFAULT_APPLICATIONS_STATE)).toBe("");
  });

  it("round-trips through parseApplicationsUrlState", () => {
    const state = { view: "list" as const, q: "backend", showClosed: true };
    const search = applicationsStateToSearch(state);
    expect(parseApplicationsUrlState(new URLSearchParams(search), "board")).toEqual(state);
  });
});

describe("readStoredView/storeView (T085)", () => {
  it("returns undefined when nothing is stored", () => {
    expect(readStoredView()).toBeUndefined();
  });

  it("round-trips a stored view", () => {
    storeView("list");
    expect(readStoredView()).toBe("list");
  });

  it("ignores a garbled stored value", () => {
    window.localStorage.setItem("tl.applicationsView", "kanban");
    expect(readStoredView()).toBeUndefined();
  });
});

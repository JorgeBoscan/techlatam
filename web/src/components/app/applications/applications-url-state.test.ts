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
  it("falls back to the given default view and q, and to Show closed ticked (Applications.dc.html's checkbox is `checked`), when the URL has none", () => {
    expect(parseApplicationsUrlState(new URLSearchParams(), "board")).toEqual({
      view: "board",
      q: "",
      showClosed: true,
    });
    expect(parseApplicationsUrlState(new URLSearchParams(), "list")).toEqual({
      view: "list",
      q: "",
      showClosed: true,
    });
  });

  it("reads view/q/show_closed from the URL", () => {
    expect(parseApplicationsUrlState(new URLSearchParams("view=list&q=José&show_closed=0"), "board")).toEqual({
      view: "list",
      q: "José",
      showClosed: false,
    });
  });

  it("treats any show_closed other than 0 as ticked", () => {
    expect(parseApplicationsUrlState(new URLSearchParams("show_closed=1"), "board").showClosed).toBe(true);
    expect(parseApplicationsUrlState(new URLSearchParams("show_closed=x"), "board").showClosed).toBe(true);
  });

  it("drops an unrecognised view rather than crashing, falling back to the given default", () => {
    expect(parseApplicationsUrlState(new URLSearchParams("view=kanban"), "board").view).toBe("board");
  });
});

describe("applicationsStateToSearch", () => {
  it("is empty for the default state", () => {
    expect(applicationsStateToSearch(DEFAULT_APPLICATIONS_STATE)).toBe("");
  });

  it("writes only the unticked Show closed, as show_closed=0", () => {
    expect(applicationsStateToSearch({ ...DEFAULT_APPLICATIONS_STATE, showClosed: false })).toBe("?show_closed=0");
  });

  it("round-trips through parseApplicationsUrlState", () => {
    const state = { view: "list" as const, q: "backend", showClosed: false };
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

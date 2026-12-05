import { describe, expect, it } from "vitest";

import { deriveListState } from "./derive-list-state";
import { EMPTY_FACET_FILTERS } from "./types";

const JOB = { id: "1" } as never;

describe("deriveListState (T075 — Review Guidance #2/#3)", () => {
  it("an error always wins, even if jobs would otherwise be empty or present", () => {
    expect(
      deriveListState({
        tab: "new",
        filters: EMPTY_FACET_FILTERS,
        onboardingDone: true,
        isLoading: false,
        errorKind: "paused",
        jobs: [],
        baseline: undefined,
      }),
    ).toEqual({ kind: "error", errorKind: "paused" });

    // The same, with jobs present — an error is never masked by stale data either.
    expect(
      deriveListState({
        tab: "new",
        filters: EMPTY_FACET_FILTERS,
        onboardingDone: true,
        isLoading: false,
        errorKind: "generic",
        jobs: [JOB],
        baseline: undefined,
      }),
    ).toEqual({ kind: "error", errorKind: "generic" });
  });

  it("loading while the first page is in flight", () => {
    expect(
      deriveListState({
        tab: "new",
        filters: EMPTY_FACET_FILTERS,
        onboardingDone: true,
        isLoading: true,
        errorKind: undefined,
        jobs: [],
        baseline: undefined,
      }),
    ).toEqual({ kind: "loading" });
  });

  it("populated whenever the primary query has at least one job", () => {
    expect(
      deriveListState({
        tab: "new",
        filters: EMPTY_FACET_FILTERS,
        onboardingDone: false,
        isLoading: false,
        errorKind: undefined,
        jobs: [JOB],
        baseline: undefined,
      }),
    ).toEqual({ kind: "populated" });
  });

  it("the Saved tab, empty, is always no-saved — even with active filters (edge case: unsaving the last job)", () => {
    expect(
      deriveListState({
        tab: "saved",
        filters: { ...EMPTY_FACET_FILTERS, workMode: ["remote"] },
        onboardingDone: true,
        isLoading: false,
        errorKind: undefined,
        jobs: [],
        baseline: { isLoading: false, jobs: [JOB] },
      }),
    ).toEqual({ kind: "no-saved" });
  });

  it("New/All tab, empty, no profile: profile-incomplete outranks no-jobs-at-all", () => {
    expect(
      deriveListState({
        tab: "all",
        filters: EMPTY_FACET_FILTERS,
        onboardingDone: false,
        isLoading: false,
        errorKind: undefined,
        jobs: [],
        baseline: undefined,
      }),
    ).toEqual({ kind: "profile-incomplete" });
  });

  it("New/All tab, empty, has profile, no active filters: no-jobs-at-all", () => {
    expect(
      deriveListState({
        tab: "new",
        filters: EMPTY_FACET_FILTERS,
        onboardingDone: true,
        isLoading: false,
        errorKind: undefined,
        jobs: [],
        baseline: undefined,
      }),
    ).toEqual({ kind: "no-jobs-at-all" });
  });

  it("filters active, primary empty, baseline also empty: no-jobs-at-all — the honest message is about the empty source set, not the filters (T075 edge case)", () => {
    expect(
      deriveListState({
        tab: "all",
        filters: { ...EMPTY_FACET_FILTERS, workMode: ["remote"] },
        onboardingDone: true,
        isLoading: false,
        errorKind: undefined,
        jobs: [],
        baseline: { isLoading: false, jobs: [] },
      }),
    ).toEqual({ kind: "no-jobs-at-all" });
  });

  it("filters active, primary empty, baseline has jobs: no-matches — the filters are what's excluding them", () => {
    expect(
      deriveListState({
        tab: "all",
        filters: { ...EMPTY_FACET_FILTERS, workMode: ["remote"] },
        onboardingDone: true,
        isLoading: false,
        errorKind: undefined,
        jobs: [],
        baseline: { isLoading: false, jobs: [JOB] },
      }),
    ).toEqual({ kind: "no-matches" });
  });

  it("filters active, primary empty, baseline not resolved yet: loading, not a premature empty state", () => {
    expect(
      deriveListState({
        tab: "all",
        filters: { ...EMPTY_FACET_FILTERS, workMode: ["remote"] },
        onboardingDone: true,
        isLoading: false,
        errorKind: undefined,
        jobs: [],
        baseline: undefined,
      }),
    ).toEqual({ kind: "loading" });

    expect(
      deriveListState({
        tab: "all",
        filters: { ...EMPTY_FACET_FILTERS, workMode: ["remote"] },
        onboardingDone: true,
        isLoading: false,
        errorKind: undefined,
        jobs: [],
        baseline: { isLoading: true, jobs: [] },
      }),
    ).toEqual({ kind: "loading" });
  });
});

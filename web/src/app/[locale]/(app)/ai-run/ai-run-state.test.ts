import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api-client";
import type { AIRunResult, AIRunState } from "@/lib/queries/ai-run";

import { inCooldown, pageCards, progressSteps, refusalOf, type StateCard } from "./ai-run-state";

type AIRunResultStatus = AIRunResult["status"];

const NOW = new Date("2026-12-10T12:00:00Z");

function state(patch: Partial<AIRunState> = {}): AIRunState {
  return {
    state: "available",
    used: 0,
    limit: 1,
    resets_on: "2027-01-01",
    consent: { granted: true, text_version: "v2", current_text_version: "v2" },
    processor: { maker: "OpenRouter", hosts: [{ name: "OpenAI" }], retention_copy: "zero" },
    cv: {},
    eligibility: { eligible: true, missing: [] },
    new_account_cap: { full: false },
    ...patch,
  };
}

describe("pageCards: the server's state decides the card", () => {
  it.each<[AIRunState["state"], StateCard | undefined]>([
    ["available", undefined],
    ["used", "used"],
    ["paused", "paused"],
    ["running", "running"],
    ["failed", "failed"],
    ["unavailable", "unavailable"],
    ["no_matches", "noMatches"],
  ])("state %s shows %s", (serverState, card) => {
    const { cards } = pageCards({ state: state({ state: serverState }), now: NOW });
    expect(cards).toEqual(card ? [card] : []);
  });

  it("the cooldown card replaces the upload card while the CV part can't be replaced yet", () => {
    const s = state({ cv: { next_upload_on: "2026-12-22" } });
    expect(inCooldown(s, NOW)).toBe(true);
    expect(pageCards({ state: s, now: NOW })).toMatchObject({ cards: ["cooldown"], showUpload: false });
  });

  it("a cooldown date that has come is no cooldown", () => {
    const s = state({ cv: { next_upload_on: "2026-12-10" } });
    expect(pageCards({ state: s, now: NOW })).toMatchObject({ cards: [], showUpload: true });
  });

  it("the correction window card shows until correction_until, and only until then", () => {
    const open = state({ cv: { correction_until: "2026-12-10T14:00:00Z" } });
    const closed = state({ cv: { correction_until: "2026-12-10T11:59:00Z" } });
    expect(pageCards({ state: open, now: NOW }).cards).toEqual(["correction"]);
    expect(pageCards({ state: closed, now: NOW }).cards).toEqual([]);
  });

  it("the correction card sits above the card of the state", () => {
    const s = state({ state: "used", cv: { correction_until: "2026-12-10T14:00:00Z" } });
    expect(pageCards({ state: s, now: NOW }).cards).toEqual(["correction", "used"]);
  });

  it("a refusal from this visit's own request shows its card in place of the upload card", () => {
    expect(pageCards({ state: state(), now: NOW, refusal: "unreadable" })).toMatchObject({
      cards: ["unreadable"],
      showUpload: false,
      fileRequired: false,
    });
  });

  it("a ranking that failed shows the failed card even before the state is read again", () => {
    const s = state({ state: "running" });
    expect(pageCards({ state: s, now: NOW, rankingStatus: "failed" }).cards).toEqual(["failed"]);
  });

  it("the upload card shows only when the state is available and nothing else is in the way", () => {
    expect(pageCards({ state: state(), now: NOW }).showUpload).toBe(true);
    for (const other of ["used", "paused", "running", "failed", "unavailable"] as const) {
      expect(pageCards({ state: state({ state: other }), now: NOW }).showUpload).toBe(false);
    }
  });

  it("no_matches shows the consent card and an upload that needs a file; everything else needs none", () => {
    const empty = state({ state: "no_matches" });
    expect(pageCards({ state: empty, now: NOW })).toEqual({
      cards: ["noMatches"],
      showConsent: true,
      showUpload: true,
      fileRequired: true,
    });
    const noConsent = state({ state: "no_matches", consent: { granted: false, current_text_version: "v2" } });
    expect(pageCards({ state: noConsent, now: NOW })).toMatchObject({ showConsent: true, showUpload: true });
    expect(pageCards({ state: state(), now: NOW }).fileRequired).toBe(false);
  });

  it.each<[string, Partial<AIRunState>, StateCard, boolean]>([
    ["not eligible: the not-yet card, no upload", { eligibility: { eligible: false, missing: [] } }, "notYet", false],
    [
      "eligible, the new-account cap full: try tomorrow, no upload",
      { new_account_cap: { full: true } },
      "tryTomorrow",
      false,
    ],
    ["eligible: the no-matches card with the upload (unchanged)", {}, "noMatches", true],
    [
      // PRD F12: the upload is offered only to an eligible account; the CV cooldown then closes it (no card change).
      "eligible, in a CV cooldown: the no-matches card, no upload",
      { cv: { next_upload_on: "2026-12-22" } },
      "noMatches",
      false,
    ],
    [
      // PRD F12: whatever the missing condition (here not the profile or onboarding), not-yet and no upload.
      "not eligible for the account age only: the not-yet card, no upload",
      { eligibility: { eligible: false, missing: [{ condition: "account_age", have: 3, need: 7 }] } },
      "notYet",
      false,
    ],
    [
      "not eligible, in a CV cooldown: the not-yet card, no upload",
      {
        eligibility: { eligible: false, missing: [{ condition: "active_days", have: 1, need: 2 }] },
        cv: { next_upload_on: "2026-12-22" },
      },
      "notYet",
      false,
    ],
  ])("no_matches, %s", (_name, patch, card, upload) => {
    const cards = pageCards({ state: state({ state: "no_matches", ...patch }), now: NOW });
    expect(cards).toMatchObject({ cards: [card], showUpload: upload, fileRequired: upload, showConsent: upload });
  });

  it("no_matches in a CV cooldown shows the no-matches card only: no consent, no upload", () => {
    const s = state({
      state: "no_matches",
      cv: { next_upload_on: "2026-12-22" },
      consent: { granted: false, current_text_version: "v2" },
    });
    expect(pageCards({ state: s, now: NOW })).toEqual({
      cards: ["noMatches"],
      showConsent: false,
      showUpload: false,
      fileRequired: false,
    });
  });

  it("no_matches in a CV cooldown has no upload, and a refusal of this visit hides it as before", () => {
    const cooling = state({ state: "no_matches", cv: { next_upload_on: "2026-12-22" } });
    expect(pageCards({ state: cooling, now: NOW })).toMatchObject({ showUpload: false, fileRequired: false });
    const refused = pageCards({ state: state({ state: "no_matches" }), now: NOW, refusal: "unreadable" });
    expect(refused).toMatchObject({ showUpload: false, fileRequired: false });
  });
});

const ALL_MISSING: AIRunState["eligibility"]["missing"] = [
  { condition: "account_age", have: 3, need: 7 },
  { condition: "onboarding", have: 0, need: 1 },
  { condition: "active_days", have: 1, need: 2 },
];

describe("pageCards: the abuse controls' cards (FR-009)", () => {
  const closed = { eligible: false, missing: ALL_MISSING };

  it("shows the not-yet card from the eligibility, hides the upload and run controls and asks no consent", () => {
    const s = state({ eligibility: closed, consent: { granted: false, current_text_version: "v2" } });
    expect(pageCards({ state: s, now: NOW })).toEqual({
      cards: ["notYet"],
      showConsent: false,
      showUpload: false,
      fileRequired: false,
    });
  });

  it("shows the try-tomorrow card when the cap is full and the account is eligible", () => {
    const s = state({ new_account_cap: { full: true, resets_at: "2026-12-11T00:00:00Z" } });
    expect(pageCards({ state: s, now: NOW })).toEqual({
      cards: ["tryTomorrow"],
      showConsent: false,
      showUpload: false,
      fileRequired: false,
    });
  });

  it("the conditions come before the cap, and a full cap alone is nothing for an account that is not new", () => {
    const both = state({ eligibility: closed, new_account_cap: { full: true, resets_at: "2026-12-11T00:00:00Z" } });
    expect(pageCards({ state: both, now: NOW }).cards).toEqual(["notYet"]);
    expect(pageCards({ state: state({ new_account_cap: { full: false } }), now: NOW }).cards).toEqual([]);
  });

  it("an eligible account with the cap open shows the upload as before", () => {
    expect(pageCards({ state: state(), now: NOW })).toMatchObject({ cards: [], showUpload: true });
  });

  it.each<AIRunState["state"]>(["used", "paused", "running", "unavailable"])(
    "the server's %s state keeps its card over the gate",
    (serverState) => {
      const s = state({ state: serverState, eligibility: closed });
      expect(pageCards({ state: s, now: NOW }).cards).not.toContain("notYet");
    },
  );

  it("a failed state with an account that is not eligible any more shows not-yet, not a retry", () => {
    expect(pageCards({ state: state({ state: "failed", eligibility: closed }), now: NOW }).cards).toEqual(["notYet"]);
  });

  it("a refusal of this visit shows its own card", () => {
    expect(pageCards({ state: state(), now: NOW, refusal: "tryTomorrow" })).toMatchObject({
      cards: ["tryTomorrow"],
      showUpload: false,
      fileRequired: false,
    });
  });
});

describe("pageCards: the consent card", () => {
  it("shows when consent was never given", () => {
    const s = state({ consent: { granted: false, current_text_version: "v2" } });
    expect(pageCards({ state: s, now: NOW }).showConsent).toBe(true);
  });

  it("stays once consent is current, as the given consent", () => {
    expect(pageCards({ state: state(), now: NOW }).showConsent).toBe(true);
  });

  it("shows again when the consent text version is not the current one", () => {
    const s = state({ consent: { granted: true, text_version: "v1", current_text_version: "v2" } });
    expect(pageCards({ state: s, now: NOW }).showConsent).toBe(true);
  });

  it("is not asked for when no run can start (used, paused, running, unavailable)", () => {
    for (const other of ["used", "paused", "running", "unavailable"] as const) {
      const s = state({ state: other, consent: { granted: false, current_text_version: "v2" } });
      expect(pageCards({ state: s, now: NOW }).showConsent).toBe(false);
      expect(pageCards({ state: state({ state: other }), now: NOW }).showConsent).toBe(false);
    }
  });
});

describe("refusalOf: the server's error.code decides", () => {
  function refusal(status: number, code: string): ReturnType<typeof refusalOf> {
    return refusalOf(new ApiError(status, code, "x"));
  }

  it.each<[number, string, StateCard]>([
    [403, "used", "used"],
    [403, "cv_cooldown", "cooldown"],
    [409, "running", "running"],
    [409, "no_matches", "noMatches"],
    [415, "unreadable_cv", "unreadable"],
    [503, "paused", "paused"],
    [503, "budget", "paused"],
    [503, "service_paused", "paused"],
    [503, "unavailable", "unavailable"],
    [403, "not_eligible", "notYet"],
    [403, "new_account_cap", "tryTomorrow"],
  ])("%i %s shows the %s card", (status, code, card) => {
    expect(refusal(status, code)).toEqual({ kind: "card", card });
  });

  it("413 is a file over 5 MB, and a 415 that is not unreadable_cv is the wrong file type", () => {
    expect(refusal(413, "too_large")).toEqual({ kind: "file", error: "tooBig" });
    expect(refusal(415, "unsupported_media_type")).toEqual({ kind: "file", error: "wrongType" });
  });

  it("anything else (no_consent, forbidden, a network error) is a plain failure, never a guessed card", () => {
    expect(refusal(403, "no_consent")).toEqual({ kind: "other" });
    expect(refusal(403, "forbidden")).toEqual({ kind: "other" });
    expect(refusal(500, "constructor")).toEqual({ kind: "other" });
    expect(refusalOf(new TypeError("network"))).toEqual({ kind: "other" });
  });
});

describe("pageCards: a ranking that ended never leaves the running card (FR-008)", () => {
  const RUNNING = state({ state: "running" });

  it.each<[AIRunResultStatus | undefined, StateCard | undefined]>([
    ["running", "running"],
    [undefined, "running"],
    ["done", undefined],
    ["failed", "failed"],
  ])("state running, followed ranking %s: %s", (rankingStatus, card) => {
    expect(pageCards({ state: RUNNING, now: NOW, rankingStatus }).cards).toEqual(card ? [card] : []);
  });

  it.each<AIRunResultStatus>(["done", "failed"])(
    "a 'running' refusal from this visit does not outlive the ranking (%s)",
    (rankingStatus) => {
      const { cards } = pageCards({ state: state(), now: NOW, rankingStatus, refusal: "running" });
      expect(cards).not.toContain("running");
    },
  );

  it("a 'running' refusal still shows while the ranking runs", () => {
    expect(pageCards({ state: state(), now: NOW, rankingStatus: "running", refusal: "running" }).cards).toEqual([
      "running",
    ]);
  });

  it("any other refusal still wins over a done ranking", () => {
    expect(pageCards({ state: RUNNING, now: NOW, rankingStatus: "done", refusal: "unreadable" }).cards).toEqual([
      "unreadable",
    ]);
  });
});

describe("pageCards: the run in flight and the Finished hold", () => {
  it("the running card shows from the CV read, before the state says running, with no upload or consent card", () => {
    for (const phase of ["reading", "starting"] as const) {
      expect(pageCards({ state: state(), now: NOW, phase })).toMatchObject({
        cards: ["running"],
        showUpload: false,
        showConsent: false,
      });
    }
  });

  it("finishing keeps the running card for a done ranking, and only a done one", () => {
    const running = state({ state: "running" });
    expect(pageCards({ state: running, now: NOW, rankingStatus: "done", finishing: true }).cards).toEqual(["running"]);
    expect(pageCards({ state: running, now: NOW, rankingStatus: "failed", finishing: true }).cards).toEqual(["failed"]);
    expect(pageCards({ state: state({ state: "used" }), now: NOW, rankingStatus: "done" }).cards).toEqual(["used"]);
  });

  it("a refusal shows at once, even while finishing or running", () => {
    expect(pageCards({ state: state(), now: NOW, phase: "starting", refusal: "unreadable" }).cards).toEqual([
      "unreadable",
    ]);
  });
});

describe("progressSteps: the tracker follows real signals only", () => {
  it.each<[string, Parameters<typeof progressSteps>[0], ReturnType<typeof progressSteps>]>([
    [
      "the CV read in flight",
      { phase: "reading", stateRunning: false, readCv: true },
      { reading: "active", ranking: "pending" },
    ],
    [
      "a file was read, the start pending",
      { phase: "starting", stateRunning: false, readCv: true },
      { reading: "done", ranking: "active" },
    ],
    [
      "a file was read, the ranking running",
      { rankingStatus: "running", stateRunning: true, readCv: true },
      { reading: "done", ranking: "active" },
    ],
    [
      "a file was read, the ranking done",
      { rankingStatus: "done", stateRunning: true, readCv: true },
      { reading: "done", ranking: "done" },
    ],
    [
      "a file was chosen, nothing yet",
      { stateRunning: false, readCv: true },
      { reading: "pending", ranking: "pending" },
    ],
    // v1-28: no file read on this page means no "Reading CV" step at all.
    ["a run without a file (start pending)", { phase: "starting", stateRunning: false }, { ranking: "active" }],
    ["the ranking running, no file", { rankingStatus: "running", stateRunning: true }, { ranking: "active" }],
    ["a reload mid-run (state running, nothing local)", { stateRunning: true }, { ranking: "active" }],
    ["the ranking done, no file", { rankingStatus: "done", stateRunning: true }, { ranking: "done" }],
    ["nothing happening", { stateRunning: false }, { ranking: "pending" }],
  ])("%s", (_name, input, expected) => {
    expect(progressSteps(input)).toEqual(expected);
  });
});

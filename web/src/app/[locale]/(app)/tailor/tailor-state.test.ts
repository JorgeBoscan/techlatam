import { describe, expect, it } from "vitest";

import { ApiError } from "@/lib/api-client";
import { pausedStateRead, type TailoringState } from "@/lib/queries/tailor";

import { screenForError, screenForState, tailoringsLeft, tailorScreen } from "./tailor-state";

const allowance = { used: 0, limit: 3, resets_at: "2027-01-01T00:00:00Z" };
const ready: TailoringState = {
  consent: { granted: true, text_version: "v1", current_text_version: "v1" },
  allowance,
  has_cv_content: true,
};
const idle = { hasResult: false, pending: false, error: undefined };
const refusal = (status: number, code: string) => new ApiError(status, code, "x", { error: { code, message: "x" } });

describe("screenForState", () => {
  it("follows the server's order: consent, allowance, stored CV", () => {
    expect(screenForState(ready)).toBe("ready");
    expect(screenForState({ ...ready, consent: { granted: false, current_text_version: "v1" } })).toBe("consent");
    expect(screenForState({ ...ready, consent: { ...ready.consent, text_version: "v0" } })).toBe("consent");
    expect(screenForState({ ...ready, allowance: { ...allowance, used: 3 } })).toBe("used");
    expect(screenForState({ ...ready, has_cv_content: false })).toBe("noCv");
    // Used and no CV: the allowance is checked first, like the server.
    expect(screenForState({ ...ready, allowance: { ...allowance, used: 3 }, has_cv_content: false })).toBe("used");
  });

  it("never runs out when there is no cap", () => {
    const admin = { used: 40, resets_at: allowance.resets_at };
    expect(tailoringsLeft(admin)).toBeUndefined();
    expect(screenForState({ ...ready, allowance: admin })).toBe("ready");
  });
});

describe("pausedStateRead", () => {
  it("is the kill switch's 503 on the state read, and nothing else", () => {
    expect(pausedStateRead(refusal(503, "service_paused"))).toBe(true);
    expect(pausedStateRead(refusal(503, "paused"))).toBe(true);
    expect(pausedStateRead(refusal(503, "unavailable"))).toBe(false);
    expect(pausedStateRead(refusal(500, "internal"))).toBe(false);
    expect(pausedStateRead(new TypeError("network"))).toBe(false);
  });
});

describe("screenForError", () => {
  it.each([
    ["no_consent", "consent"],
    ["used", "used"],
    ["no_cv_content", "noCv"],
    ["budget", "budget"],
    ["paused", "paused"],
    ["service_paused", "paused"],
    ["unavailable", "unavailable"],
    ["not_found", "notFound"],
    ["running", "running"],
    ["something_else", "error"],
  ])("%s is the %s screen", (code, screen) => {
    expect(screenForError(refusal(403, code))).toBe(screen);
  });

  it("is a plain error for anything that is not an answer from the server", () => {
    expect(screenForError(new TypeError("network"))).toBe("error");
  });
});

describe("tailorScreen", () => {
  it("shows the result over everything, then a run in flight, then its refusal, then the state", () => {
    expect(tailorScreen(ready, { ...idle, hasResult: true, error: refusal(403, "used") })).toBe("result");
    expect(tailorScreen(ready, { ...idle, pending: true, error: refusal(403, "used") })).toBe("loading");
    expect(tailorScreen(ready, { ...idle, error: refusal(503, "paused") })).toBe("paused");
    expect(tailorScreen({ ...ready, has_cv_content: false }, idle)).toBe("noCv");
    expect(tailorScreen(ready, idle)).toBe("loading");
  });
});

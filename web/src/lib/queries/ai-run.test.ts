import { describe, expect, it } from "vitest";

import { consentIsCurrent, nextPollDelay } from "./ai-run";

describe("nextPollDelay", () => {
  it("polls every 3 s at first, then backs off to 10 s at most", () => {
    const delays = [1, 2, 3, 4, 5, 20].map((polls) => nextPollDelay("running", polls));
    expect(delays).toEqual([3000, 4500, 6750, 10_000, 10_000, 10_000]);
  });

  it("asks again before the first answer is known (no status yet)", () => {
    expect(nextPollDelay(undefined, 0)).toBe(3000);
  });

  it("stops (0) once the ranking is done or failed", () => {
    expect(nextPollDelay("done", 1)).toBe(0);
    expect(nextPollDelay("failed", 3)).toBe(0);
  });
});

describe("consentIsCurrent", () => {
  const consent = (granted: boolean, version: string | undefined) => ({
    state: "available" as const,
    used: 0,
    resets_on: "2027-01-01",
    consent: { granted, ...(version ? { text_version: version } : {}), current_text_version: "v2" },
    processor: { maker: "x", hosts: [], retention_copy: "x" },
    cv: {},
    eligibility: { eligible: true, missing: [] },
    new_account_cap: { full: false },
  });

  it("needs consent to the text version in force", () => {
    expect(consentIsCurrent(consent(true, "v2"))).toBe(true);
    expect(consentIsCurrent(consent(true, "v1"))).toBe(false);
    expect(consentIsCurrent(consent(false, undefined))).toBe(false);
  });
});

import { describe, expect, it } from "vitest";

import { APPLICATION_STATUS_ORDER } from "./status";

describe("APPLICATION_STATUS_ORDER (T081)", () => {
  it("is the contract's six statuses, in the contract's own order", () => {
    expect(APPLICATION_STATUS_ORDER).toEqual(["saved", "applied", "interview", "offer", "rejected", "discarded"]);
  });

  it("has no duplicate status", () => {
    expect(new Set(APPLICATION_STATUS_ORDER).size).toBe(APPLICATION_STATUS_ORDER.length);
  });
});

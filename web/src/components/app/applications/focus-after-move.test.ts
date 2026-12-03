import { describe, expect, it } from "vitest";

import { consumePendingFocus, markPendingFocus } from "./focus-after-move";

describe("markPendingFocus / consumePendingFocus (T082)", () => {
  it("is true exactly once for the marked id", () => {
    markPendingFocus("job-1");
    expect(consumePendingFocus("job-1")).toBe(true);
    expect(consumePendingFocus("job-1")).toBe(false);
  });

  it("is false for an id that was never marked", () => {
    expect(consumePendingFocus("job-never-marked")).toBe(false);
  });

  it("a later mark replaces an earlier, unconsumed one", () => {
    markPendingFocus("job-a");
    markPendingFocus("job-b");
    expect(consumePendingFocus("job-a")).toBe(false);
    expect(consumePendingFocus("job-b")).toBe(true);
  });
});

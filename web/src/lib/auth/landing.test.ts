import { beforeEach, describe, expect, it } from "vitest";

import { markSignedIn, takeSignedInMark } from "./landing";

describe("the just-signed-in mark", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  it("is taken once: the first read after sign-in sees it, later reads do not", () => {
    markSignedIn();
    expect(takeSignedInMark()).toBe(true);
    expect(takeSignedInMark()).toBe(false);
  });

  it("is absent when no sign-in happened in this tab", () => {
    expect(takeSignedInMark()).toBe(false);
  });
});

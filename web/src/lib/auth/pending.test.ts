import { beforeEach, describe, expect, it } from "vitest";

import { clearPending, readPending, savePending } from "./pending";

beforeEach(() => {
  sessionStorage.clear();
});

describe("pending sign-in record", () => {
  const pending = { verifier: "v", state: "s", returnPath: "/en/today", locale: "en" } as const;

  it("round-trips and is removed by clearPending", () => {
    savePending(pending);
    expect(readPending()).toStrictEqual(pending);
    clearPending();
    expect(readPending()).toBeUndefined();
    expect(sessionStorage).toHaveLength(0);
  });

  it("keeps when the sign-in started", () => {
    savePending({ ...pending, startedAt: 1234 });
    expect(readPending()?.startedAt).toBe(1234);
  });

  it.each(["not json", '{"verifier":"v"}', '{"verifier":"v","state":"s","returnPath":"/x","locale":"xx"}'])(
    "treats %s as nothing stored",
    (raw) => {
      sessionStorage.setItem("techlatam.pending_sign_in", raw);
      expect(readPending()).toBeUndefined();
    },
  );
});

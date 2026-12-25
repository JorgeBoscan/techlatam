import { afterEach, describe, expect, it } from "vitest";

import { ACCEPTED_INITIALS, REFUSED_INITIALS } from "./initials-cases";
import { readSessionHint, SESSION_HINT_KEY, writeSessionHint } from "./session-hint";

function store(fields: Record<string, unknown>): void {
  window.localStorage.setItem(SESSION_HINT_KEY, JSON.stringify({ signedIn: true, role: "user", ...fields }));
}

afterEach(() => {
  window.localStorage.clear();
});

describe("session hint reader", () => {
  it.each(ACCEPTED_INITIALS.map((v) => [v]))("accepts %s as the initials", (initials) => {
    store({ initials });
    expect(readSessionHint()?.initials).toBe(initials);
  });

  it.each(REFUSED_INITIALS.map(([name, v]) => [name, v]))("rejects %s", (_name, initials) => {
    store({ initials });
    expect(readSessionHint()).toBeUndefined();
  });

  // A hint written before v1-70 holds `initial`: a returning person's first paint stays the same for one release.
  it("still reads an old hint's `initial` as the initials", () => {
    store({ initial: "J" });
    expect(readSessionHint()).toEqual({ signedIn: true, initials: "J", role: "user" });
  });

  it("applies the same rule to an old hint's `initial`", () => {
    store({ initial: 'J"' });
    expect(readSessionHint()).toBeUndefined();
  });

  it("`initials` wins over `initial`, and a bad `initials` is not rescued by a good `initial`", () => {
    store({ initials: "JB", initial: "J" });
    expect(readSessionHint()?.initials).toBe("JB");
    store({ initials: 'J"', initial: "J" });
    expect(readSessionHint()).toBeUndefined();
  });

  it("rejects a hint with an unknown role", () => {
    store({ initials: "J", role: "root" });
    expect(readSessionHint()).toBeUndefined();
  });
});

describe("session hint writer", () => {
  it("stores the first code point of an astral initial whole", () => {
    writeSessionHint({ email: "😀@example.test", role: "user" });
    expect(readSessionHint()?.initials).toBe("😀");
  });

  it("upper-cases a letter", () => {
    writeSessionHint({ email: " jorge@example.test", role: "admin" });
    expect(readSessionHint()).toEqual({ signedIn: true, initials: "J", role: "admin" });
  });

  it("stores the name's two initials, and never the name or the email", () => {
    writeSessionHint({ email: "jb@example.test", name: "Jorge Luis Boscan", role: "user" });
    expect(readSessionHint()?.initials).toBe("JB");
    const raw = window.localStorage.getItem(SESSION_HINT_KEY) ?? "";
    expect(raw).not.toContain("Jorge");
    expect(raw).not.toContain("example");
  });

  it.each([['"Ana" Pérez'], ["\\Ana Pérez"]])(
    "a name starting with a quote or backslash (%s): no hint is stored",
    (name) => {
      writeSessionHint({ email: "ana@example.test", name, role: "user" });
      expect(window.localStorage.getItem(SESSION_HINT_KEY)).toBeNull();
    },
  );

  it("stores nothing for initials a reader would refuse", () => {
    writeSessionHint({ email: '"quoted"@example.test', role: "user" });
    expect(window.localStorage.getItem(SESSION_HINT_KEY)).toBeNull();
    writeSessionHint({ email: "a@example.test", name: 'Ana "Q"', role: "user" });
    expect(window.localStorage.getItem(SESSION_HINT_KEY)).toBeNull();
  });
});

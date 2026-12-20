import { afterEach, describe, expect, it } from "vitest";

import { readSessionHint, SESSION_HINT_KEY, writeSessionHint } from "./session-hint";

function store(initial: unknown): void {
  window.localStorage.setItem(SESSION_HINT_KEY, JSON.stringify({ signedIn: true, initial, role: "user" }));
}

afterEach(() => {
  window.localStorage.clear();
});

describe("session hint reader", () => {
  it.each([["J"], ["ñ"], ["😀"], ["日"]])("accepts %s as an initial", (initial) => {
    store(initial);
    expect(readSessionHint()?.initial).toBe(initial);
  });

  it.each([
    ["empty", ""],
    ["a lone high surrogate", "\ud83d"],
    ["a lone low surrogate", "\ude00"],
    ["a double quote", '"'],
    ["a backslash", "\\"],
    ["a space", " "],
    ["a control character", "\n"],
    ["DEL", "\u007f"],
    ["a C1 control", "\u0085"],
    ["a non-breaking space", " "],
    ["two characters", "AB"],
    ["a pair and a letter", "😀A"],
  ])("rejects %s", (_name, initial) => {
    store(initial);
    expect(readSessionHint()).toBeUndefined();
  });

  it("rejects a hint with an unknown role", () => {
    window.localStorage.setItem(SESSION_HINT_KEY, JSON.stringify({ signedIn: true, initial: "J", role: "root" }));
    expect(readSessionHint()).toBeUndefined();
  });
});

describe("session hint writer", () => {
  it("stores the first code point of an astral initial whole", () => {
    writeSessionHint({ email: "😀@example.test", role: "user" });
    expect(readSessionHint()?.initial).toBe("😀");
  });

  it("upper-cases a letter", () => {
    writeSessionHint({ email: " jorge@example.test", role: "admin" });
    expect(readSessionHint()).toEqual({ signedIn: true, initial: "J", role: "admin" });
  });

  it("stores nothing for an initial a reader would refuse", () => {
    writeSessionHint({ email: '"quoted"@example.test', role: "user" });
    expect(window.localStorage.getItem(SESSION_HINT_KEY)).toBeNull();
  });
});

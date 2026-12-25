import { describe, expect, it } from "vitest";

import { initialsOf } from "./initials";

describe("initialsOf", () => {
  it.each([
    ["one word", "Ana", "a@x.test", "A"],
    ["two words", "Ana Pérez", "a@x.test", "AP"],
    ["three words: first and last", "Ana María Pérez", "a@x.test", "AP"],
    ["lower case is upper-cased", "ana pérez", "a@x.test", "AP"],
    ["extra spaces", "  Ana   \t Pérez  ", "a@x.test", "AP"],
    ["CJK without spaces: its first character", "山田太郎", "a@x.test", "山"],
    ["emoji first, whole", "😀 Ana", "a@x.test", "😀A"],
    ["ß stays ß", "ßeta ßigma", "a@x.test", "ßß"],
    ["Arabic", "محمد علي", "a@x.test", "مع"],
    ["no name: the email's letter", undefined, "jorge@x.test", "J"],
    ["a blank name: the email's letter", "   ", " jorge@x.test", "J"],
    ["email first character is a whole emoji", undefined, "😀@x.test", "😀"],
    ["neither", undefined, undefined, ""],
    ["neither, blanks", " ", "", ""],
  ])("%s", (_label, name, email, want) => {
    expect(initialsOf(name, email)).toBe(want);
  });
});

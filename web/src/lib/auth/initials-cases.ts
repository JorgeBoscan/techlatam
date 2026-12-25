// The one table both hint readers are tested against (session-hint.ts and public/theme-init.js must agree).
export const ACCEPTED_INITIALS: readonly string[] = ["J", "JB", "ñ", "Ñ", "日", "😀", "😀A", "A😀", "😀😀", "𝐀"];

export const REFUSED_INITIALS: readonly (readonly [string, unknown])[] = [
  ["empty", ""],
  ["three letters", "ABC"],
  ["a long string", "ABCDEFG"],
  ["a double quote", '"'],
  ["a quote after a letter", 'J"'],
  ["a quote before a letter", '"J'],
  ["a backslash", "\\"],
  ["a closing brace and a rule", '"}body{display:none'],
  ["a space", " "],
  ["a space between letters", "J B"],
  ["a control character", "\n"],
  ["a control after a letter", "J\n"],
  ["DEL", "\u007f"],
  ["a C1 control", "\u0085"],
  ["a non-breaking space", " "],
  ["a lone high surrogate", "\ud83d"],
  ["a lone low surrogate", "\ude00"],
  ["a letter and a lone surrogate", "J\ud83d"],
  ["a number", 7],
  ["null", null],
];

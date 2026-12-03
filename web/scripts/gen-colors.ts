#!/usr/bin/env node
// Regenerates src/styles/colors.generated.ts from src/styles/colors.css.
// Never edit colors.generated.ts by hand (web/AGENTS.md) — change
// colors.css and run `npm run gen:colors`. Deterministic: same input,
// byte-identical output, so the freshness check (`git diff --exit-code`
// after a regenerate) is never flaky.

import { readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const colorsCssPath = resolve(scriptDir, "../src/styles/colors.css");
const outPath = resolve(scriptDir, "../src/styles/colors.generated.ts");

type ColorVar = readonly [name: string, value: string];

/** Removes every `/* ... *\/` block comment with a plain index scan — no regex, so no backtracking risk. */
function stripComments(css: string): string {
  let result = "";
  let rest = css;
  for (let start = rest.indexOf("/*"); start !== -1; start = rest.indexOf("/*")) {
    const end = rest.indexOf("*/", start + 2);
    if (end === -1) {
      break;
    }
    result += rest.slice(0, start);
    rest = rest.slice(end + 2);
  }
  return result + rest;
}

/**
 * Extracts the text between the matching `{` and `}` of a rule whose
 * selector list (comma-separated, possibly wrapped across lines by
 * Prettier, e.g. `:root,\n.light {`) contains `selector` — so `:root`
 * matches both `:root {` and `:root,\n.light {`. Comments are stripped
 * first (via `stripComments`) so a mention of the selector inside one
 * — e.g. "defined once for light (:root) and once for dark (.dark)" —
 * can never be mistaken for the rule itself. No regex scans the whole
 * file: each `{` is paired with the text since the previous `}` (or
 * start of file) as its selector list, and the body is sliced out to
 * its matching `}`.
 */
function extractBlock(css: string, selector: string): string {
  const clean = stripComments(css);
  let prevClose = -1;
  for (let openBrace = clean.indexOf("{"); openBrace !== -1; openBrace = clean.indexOf("{", openBrace + 1)) {
    const selectorText = clean.slice(prevClose + 1, openBrace);
    const selectors = selectorText.split(",").map((part) => part.replace(/\s+/g, " ").trim());
    const closeBrace = clean.indexOf("}", openBrace);
    if (selectors.includes(selector)) {
      if (closeBrace === -1) {
        break;
      }
      return clean.slice(openBrace + 1, closeBrace);
    }
    prevClose = closeBrace === -1 ? openBrace : closeBrace;
  }
  throw new Error(`colors.css: could not find a "${selector}" rule`);
}

/** Parses `--name: value;` declarations out of a CSS block body, in source order. */
function parseVars(body: string): ColorVar[] {
  const vars: ColorVar[] = [];
  for (const rawLine of body.split("\n")) {
    const line = rawLine.trim();
    if (!line.startsWith("--")) {
      continue;
    }
    const colonIndex = line.indexOf(":");
    if (colonIndex === -1) {
      continue;
    }
    const name = line.slice(2, colonIndex).trim();
    const value = line
      .slice(colonIndex + 1)
      .trim()
      .replace(/;$/, "");
    if (name !== "" && value !== "") {
      vars.push([name, value]);
    }
  }
  return vars;
}

function toObjectLiteral(vars: ColorVar[]): string {
  return vars.map(([name, value]) => `  "${name}": "${value}",`).join("\n");
}

function main(): void {
  const css = readFileSync(colorsCssPath, "utf8");
  const light = parseVars(extractBlock(css, ":root"));
  const dark = parseVars(extractBlock(css, ".dark"));

  const header = [
    "// GENERATED FILE — DO NOT EDIT BY HAND.",
    "// Source: src/styles/colors.css. Regenerate with `npm run gen:colors`.",
    "",
  ].join("\n");

  const body = [
    "export const lightColors = {",
    toObjectLiteral(light),
    "} as const;",
    "",
    "export const darkColors = {",
    toObjectLiteral(dark),
    "} as const;",
    "",
    "export type ColorName = keyof typeof lightColors;",
    "",
  ].join("\n");

  writeFileSync(outPath, `${header}\n${body}`, "utf8");
}

main();

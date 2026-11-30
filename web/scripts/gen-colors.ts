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

/**
 * Extracts the text between the matching `{` and `}` of a `selector {`
 * rule. Only matches a line whose trimmed content actually starts with the
 * selector, so a mention of it in a comment — e.g. "defined once for light
 * (:root) and once for dark (.dark)" — can never be mistaken for the rule
 * itself (a plain `indexOf` would find that comment first).
 */
function extractBlock(css: string, selector: string): string {
  const lines = css.split("\n");
  let openBrace = -1;
  let searched = 0;
  for (const line of lines) {
    const trimmed = line.trim();
    if (trimmed === `${selector} {` || trimmed.startsWith(`${selector} {`)) {
      openBrace = searched + line.indexOf("{");
      break;
    }
    searched += line.length + 1;
  }
  const closeBrace = openBrace === -1 ? -1 : css.indexOf("}", openBrace);
  if (openBrace === -1 || closeBrace === -1) {
    throw new Error(`colors.css: could not find a "${selector}" rule`);
  }
  return css.slice(openBrace + 1, closeBrace);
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

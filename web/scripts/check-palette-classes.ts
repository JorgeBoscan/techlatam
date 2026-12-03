/*
 * Fails when source uses a Tailwind DEFAULT-PALETTE colour utility.
 *
 * Why this check exists, and why it is mechanical rather than a style rule:
 * `src/styles/globals.css` sets `--color-*: initial`, which deletes Tailwind's
 * default colour palette so only this project's own tokens survive. A class
 * like `text-white` therefore resolves to nothing and **compiles to zero rules
 * in the built CSS** — it does not error, it does not warn, it silently does
 * not exist. The element keeps the inherited colour instead.
 *
 * That has now shipped TWICE:
 *   - `text-white` on `bg-accent` gave 3.26:1 in four already-approved WP07
 *     files (recorded, then found again).
 *   - Six further call sites (`header-actions`, `landing-hero`,
 *     `landing-final-cta`, `landing-connect-ai`, `country/cta`, `form-kit`)
 *     still used it and shipped 3.3:1 against WCAG AA's required 4.5:1 on the
 *     primary "Sign in" CTA of every public page. One of them carried a comment
 *     asserting the pairing needed no contrast check.
 *
 * Neither lint, types, nor jsdom unit tests can see it: the class is a valid
 * string, the component renders, and only a browser measuring real pixels
 * notices. This check sees it because the premise is mechanical — the palette
 * is reset, so a default-palette class provably cannot compile.
 *
 * The fix at a call site is always this project's own token, e.g.
 * `text-on-accent` (#ffffff, 5.48:1 against --color-accent in both themes).
 * Add new semantic tokens to `src/styles/colors.css`, never a palette class.
 */
import { globSync, readFileSync, statSync } from "node:fs";
import { join, resolve } from "node:path";

const SCAN_GLOBS = ["**/*.ts", "**/*.tsx"];

// Tailwind's default palette families, which `--color-*: initial` removes.
const FAMILIES = [
  "white",
  "black",
  "slate",
  "gray",
  "zinc",
  "neutral",
  "stone",
  "red",
  "orange",
  "amber",
  "yellow",
  "lime",
  "green",
  "emerald",
  "teal",
  "cyan",
  "sky",
  "blue",
  "indigo",
  "violet",
  "purple",
  "fuchsia",
  "pink",
  "rose",
];

// Utilities that take a colour. `accent-` and `caret-` included because they
// are colour utilities despite the project also having an `accent` token.
const UTILITIES = [
  "text",
  "bg",
  "border",
  "ring",
  "fill",
  "stroke",
  "outline",
  "decoration",
  "divide",
  "shadow",
  "caret",
  "from",
  "via",
  "to",
  "placeholder",
];

// e.g. `text-white`, `hover:bg-gray-200`, `md:border-red-500/50`.
// eslint-disable-next-line security/detect-non-literal-regexp -- built only from this file's own FAMILIES/UTILITIES constants, never from external input.
const PATTERN = new RegExp(
  String.raw`\b(?:[a-z-]+:)*(?:${UTILITIES.join("|")})-(?:${FAMILIES.join("|")})(?:-\d{2,3})?(?:\/\d{1,3})?\b`,
  "g",
);

interface Finding {
  readonly file: string;
  readonly line: number;
  readonly match: string;
}

function scan(dir: string): { findings: Finding[]; filesScanned: number } {
  // Same shape as the other build-output scans: a directory whose name matches
  // a glob must never be handed to readFileSync (that crashed two guards with
  // EISDIR and made them report nothing because they never finished).
  const files = globSync(SCAN_GLOBS, { cwd: dir }).filter((file) =>
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- same provenance as the read below: globSync's own listing of dir.
    statSync(join(dir, file)).isFile(),
  );
  const findings: Finding[] = [];
  for (const file of files) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes only from globSync's own listing of dir, never external input.
    const text = readFileSync(join(dir, file), "utf8");
    text.split("\n").forEach((lineText, index) => {
      for (const match of lineText.matchAll(PATTERN)) {
        findings.push({ file, line: index + 1, match: match[0] });
      }
    });
  }
  return { findings, filesScanned: files.length };
}

function main(): void {
  const dirArg = process.argv[2] ?? "src";
  const { findings, filesScanned } = scan(resolve(dirArg));
  if (filesScanned === 0) {
    console.error(
      `check-palette-classes scanned 0 files under "${dirArg}" — nothing was checked, so this is a failure.`,
    );
    process.exit(1);
  }
  if (findings.length > 0) {
    console.error(
      `FAIL: ${String(findings.length)} Tailwind default-palette colour class(es) in ${dirArg}.\n` +
        `globals.css sets \`--color-*: initial\`, so these compile to ZERO rules and the element silently keeps its inherited colour.\n` +
        `Use one of this project's tokens from src/styles/colors.css instead (e.g. text-on-accent for text on bg-accent).`,
    );
    for (const f of findings) console.error(`  ${f.file}:${String(f.line)}: ${f.match}`);
    process.exit(1);
  }
  console.warn(`OK: ${dirArg} has no Tailwind default-palette colour classes (${String(filesScanned)} files scanned).`);
}

main();

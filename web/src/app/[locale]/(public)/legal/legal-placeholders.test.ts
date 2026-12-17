import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";

import { describe, expect, it } from "vitest";

// The legal pages may never ship with a bracketed fill-in such as [FULL NAME] or [DATA DE PUBLICAÇÃO] (FR-002).
// Two or more upper-case letters (accents and spaces included), so [x] and [text](url) are not matches.
const placeholder = /\[\p{Lu}[\p{Lu} ]+\]/gu;
const dir = path.resolve(process.cwd(), "content/legal");

describe("legal content", () => {
  const files = readdirSync(dir).filter((f) => f.endsWith(".md"));

  it("holds the six files (privacy and terms in en, es and pt), so the scan is not vacuous", () => {
    const sorted = [...files];
    sorted.sort((a, b) => a.localeCompare(b));
    expect(sorted).toEqual([
      "privacy.en.md",
      "privacy.es.md",
      "privacy.pt.md",
      "terms.en.md",
      "terms.es.md",
      "terms.pt.md",
    ]);
  });

  it("has no bracketed all-caps placeholder", () => {
    const found = files.flatMap((f) =>
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- the fixed content directory, not input
      [...readFileSync(path.join(dir, f), "utf8").matchAll(placeholder)].map((m) => `${f}: ${m[0]}`),
    );
    expect(found).toEqual([]);
  });

  it("does not match links or checkboxes", () => {
    expect("[Privacy policy](/en/privacy) [x] [ok]".match(placeholder)).toBeNull();
    expect("[DATA DE PUBLICAÇÃO]".match(placeholder)).not.toBeNull();
  });
});

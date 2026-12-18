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

  // v1-28 FR-004: the "Changes" section (privacy 12, terms 10) promises a notice on the website only: we send no email.
  it.each([
    ["privacy.en.md", /email/i],
    ["privacy.es.md", /correo/i],
    ["privacy.pt.md", /e-?mail/i],
    ["terms.en.md", /email/i],
    ["terms.es.md", /correo/i],
    ["terms.pt.md", /e-?mail/i],
  ])("%s: the Changes section does not promise an email", (file, email) => {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- the fixed content directory, not input
    const text = readFileSync(path.join(dir, file), "utf8");
    const section = /^## \d+\. (?:Changes|Cambios|Alterações)\n([\s\S]*?)(?=\n## |(?![\s\S]))/m.exec(text)?.[1] ?? "";
    expect(section.trim(), `${file} has a Changes section`).not.toBe("");
    expect(section).not.toMatch(email);
  });

  // v1-30 FR-006: the privacy policy says we do not collect the person's name (sign-in maps email, email_verified and
  // sub only), so section 3, "Data we process", never mentions one.
  it.each(["privacy.en.md", "privacy.es.md", "privacy.pt.md"])("%s: section 3 does not mention a name", (file) => {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- the fixed content directory, not input
    const text = readFileSync(path.join(dir, file), "utf8");
    const section = /^## 3\. .*\n([\s\S]*?)(?=\n## |(?![\s\S]))/m.exec(text)?.[1] ?? "";
    expect(section.trim(), `${file} has a section 3`).not.toBe("");
    expect(section).not.toMatch(/\b(name|nombre|nome)\b/i);
  });
});

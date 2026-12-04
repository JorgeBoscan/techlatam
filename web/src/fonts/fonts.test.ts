import { spawnSync } from "node:child_process";
import {
  type Dirent,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

// Self-hosted fonts (WP09 T042): no page, build or test may reach a font host, and a font file that goes missing must
// fail here rather than ship a page that silently falls back to system fonts.
const fontsDir = dirname(fileURLToPath(import.meta.url));
const srcDir = resolve(fontsDir, "..");
const scanCli = resolve(fontsDir, "../../e2e/checks/scan-build-output.ts");

// Every path these helpers receive is this folder's own, or a folder the test made with mkdtempSync.
// eslint-disable-next-line security/detect-non-literal-fs-filename -- repo-own path.
const read = (path: string): string => readFileSync(path, "utf8");
// eslint-disable-next-line security/detect-non-literal-fs-filename -- repo-own path.
const size = (path: string): number => statSync(path).size;
// eslint-disable-next-line security/detect-non-literal-fs-filename -- repo-own path.
const entries = (dir: string): Dirent[] => readdirSync(dir, { withFileTypes: true });
function write(path: string, text: string): void {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- inside the temp folder this test made.
  mkdirSync(dirname(path), { recursive: true });
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- inside the temp folder this test made.
  writeFileSync(path, text);
}

function sourceFiles(dir: string): string[] {
  return entries(dir).flatMap((entry) => {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) return sourceFiles(path);
    return /\.(?:ts|tsx|css)$/.test(entry.name) && !entry.name.endsWith(".test.ts") ? [path] : [];
  });
}

describe("self-hosted fonts", () => {
  it("never imports next/font/google or a font stylesheet from a host", () => {
    const offenders = sourceFiles(srcDir).filter((file) =>
      /next\/font\/google|fonts\.googleapis\.com|fonts\.gstatic\.com/.test(read(file)),
    );
    expect(offenders).toEqual([]);
  });

  it("has every file fonts.ts loads, non-empty, with its licence beside it", () => {
    const source = read(join(fontsDir, "fonts.ts"));
    const files = [...source.matchAll(/src:\s*"\.\/([^"]+\.woff2)"/g)].map((match) => match[1] ?? "");
    expect(files).toHaveLength(4);
    for (const file of files) {
      expect(size(join(fontsDir, file)), file).toBeGreaterThan(10_000);
      expect(size(join(fontsDir, dirname(file), "OFL.txt")), `${file} licence`).toBeGreaterThan(0);
      expect(read(join(fontsDir, "README.md")), `${file} source`).toContain(file);
    }
  });

  it("fails the external-origin scan on a third-party font URL in a built stylesheet", () => {
    const out = mkdtempSync(join(tmpdir(), "fonts-scan-"));
    try {
      write(
        join(out, "_next", "static", "css", "app.css"),
        '@font-face{font-family:X;src:url(https://fonts.gstatic.com/s/inter/v1/x.woff2)format("woff2")}',
      );
      const result = spawnSync(process.execPath, [scanCli, out], { encoding: "utf8" });
      expect(result.status).toBe(1);
      expect(result.stderr).toContain("https://fonts.gstatic.com/s/inter/v1/x.woff2");
    } finally {
      rmSync(out, { recursive: true, force: true });
    }
  });
});

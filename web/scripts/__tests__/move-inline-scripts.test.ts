// Runs the real move-inline-scripts CLI over small exports built in a temp
// folder, as a black box (spawnSync), for the same reason check-no-job-text.test.ts
// does: an explicit ".ts" import specifier satisfies Node but not tsc.
//
// What each test pins is a way the step could silently go wrong:
// an `async`/`defer` or a reordering (the scripts depend on running in order),
// JSON-LD moved out of the page, two identical scripts written twice, and an
// executable thing (module script, handler, javascript: link) left behind.
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { afterEach, describe, expect, it } from "vitest";

const scriptPath = resolve(dirname(fileURLToPath(import.meta.url)), "../move-inline-scripts.ts");
const roots: string[] = [];

afterEach(() => {
  for (const root of roots.splice(0)) rmSync(root, { recursive: true, force: true });
});

// Every file call in this test goes through these helpers, so the lint exception sits in one place:
// each path is inside a folder this test made with mkdtempSync.
function read(root: string, name: string): string {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
  return readFileSync(join(root, name), "utf8");
}

/** The files in the folder of moved scripts; empty if it was never made. */
function movedFiles(root: string): string[] {
  const folder = join(root, "_next/static/inline");
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
  const names = existsSync(folder) ? readdirSync(folder) : [];
  return names.sort((a, b) => a.localeCompare(b));
}

function sha(text: string): string {
  return createHash("sha256").update(text, "utf8").digest("hex");
}

/** Writes `pages` (relative path -> html) into a fresh export folder. */
function makeExport(pages: Record<string, string>): string {
  const root = mkdtempSync(join(tmpdir(), "move-inline-"));
  roots.push(root);
  for (const [name, html] of Object.entries(pages)) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
    mkdirSync(dirname(join(root, name)), { recursive: true });
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
    writeFileSync(join(root, name), html);
  }
  return root;
}

function run(root: string): { status: number | null; stdout: string; stderr: string } {
  const result = spawnSync(process.execPath, [scriptPath, root], { encoding: "utf8" });
  return { status: result.status, stdout: result.stdout, stderr: result.stderr };
}

function page(head: string, body = ""): string {
  return `<!DOCTYPE html><html><head>${head}</head><body>${body}</body></html>`;
}

const ORDERED = page(
  [
    '<script src="/_next/static/chunks/a.js" async=""></script>',
    '<script id="_R_">self.first=1</script>',
    '<script type="application/ld+json">{"@type":"Organization"}</script>',
    '<script src="/theme-init.js"></script>',
    "<script>self.second=2</script>",
  ].join(""),
);

describe("move-inline-scripts", () => {
  it("rewrites each inline script in place as a blocking file reference, with its attributes, never async or defer", () => {
    const root = makeExport({ "index.html": ORDERED });
    const { status, stderr } = run(root);
    expect(status, stderr).toBe(0);
    const first = sha("self.first=1");
    const second = sha("self.second=2");
    expect(read(root, "index.html")).toBe(
      page(
        [
          '<script src="/_next/static/chunks/a.js" async=""></script>',
          `<script id="_R_" src="/_next/static/inline/${first}.js"></script>`, // nosemgrep: javascript.lang.security.audit.unknown-value-with-script-tag.unknown-value-with-script-tag -- fixed test hash
          '<script type="application/ld+json">{"@type":"Organization"}</script>',
          '<script src="/theme-init.js"></script>',
          `<script src="/_next/static/inline/${second}.js"></script>`, // nosemgrep: javascript.lang.security.audit.unknown-value-with-script-tag.unknown-value-with-script-tag -- fixed test hash
        ].join(""),
      ),
    );
    expect(read(root, `_next/static/inline/${first}.js`)).toBe("self.first=1");
    expect(read(root, `_next/static/inline/${second}.js`)).toBe("self.second=2");
  });

  it("leaves JSON-LD and JSON inline, byte for byte, and lists them in its output", () => {
    const json = '<script type="application/json" id="d">{"a":1}</script>';
    const ld = '<script type="application/ld+json">{"@type":"WebSite"}</script>';
    const root = makeExport({ "en.html": page(`${ld}${json}`) });
    const { status, stdout, stderr } = run(root);
    expect(status, stderr).toBe(0);
    expect(read(root, "en.html")).toBe(page(`${ld}${json}`));
    expect(movedFiles(root)).toEqual([]);
    // The step lists what it left inline (the brief asks for this in its output).
    expect(stderr + stdout).toMatch(/en\.html: application\/ld\+json x1, application\/json x1/);
  });

  it("writes one file for identical scripts, on one page and across pages", () => {
    const same = "<script>self.same=1</script>";
    const root = makeExport({
      "a.html": page(`${same}${same}`),
      "sub/b.html": page(same),
      "c.html": page("<script>self.other=2</script>"),
    });
    const { status, stderr } = run(root);
    expect(status, stderr).toBe(0);
    expect(movedFiles(root)).toEqual(
      [`${sha("self.other=2")}.js`, `${sha("self.same=1")}.js`].sort((a, b) => a.localeCompare(b)),
    );
    const ref = `<script src="/_next/static/inline/${sha("self.same=1")}.js"></script>`;
    expect(read(root, "a.html")).toBe(page(`${ref}${ref}`));
    expect(read(root, "sub/b.html")).toBe(page(ref));
  });

  it("moves scripts with a JavaScript type and keeps that type on the tag", () => {
    const root = makeExport({ "i.html": page('<script type="text/javascript">self.t=1</script>') });
    expect(run(root).status).toBe(0);
    expect(read(root, "i.html")).toBe(
      page(`<script type="text/javascript" src="/_next/static/inline/${sha("self.t=1")}.js"></script>`),
    );
  });

  it.each([
    ["async", "<script async>self.x=1</script>"],
    ["defer", "<script defer>self.x=1</script>"],
    ["type=module", '<script type="module">self.x=1</script>'],
    ["importmap", '<script type="importmap">{"imports":{}}</script>'],
    ["speculationrules", '<script type="speculationrules">{}</script>'],
    ["an unknown type", '<script type="text/template">x</script>'],
  ])("fails on an inline script with %s, and writes nothing", (_name, script) => {
    const root = makeExport({ "bad.html": page(script), "ok.html": page("<script>self.y=1</script>") });
    const before = read(root, "ok.html");
    const { status, stderr } = run(root);
    expect(status).toBe(1);
    expect(stderr).toMatch(/bad\.html/);
    expect(read(root, "ok.html")).toBe(before);
    expect(movedFiles(root)).toEqual([]);
  });

  it("fails on an inline event handler or a javascript: link, wherever they are", () => {
    for (const body of [
      '<button onclick="x()">go</button>',
      '<a href="javascript:void(0)">x</a>',
      '<a href=" JavaScript:void(0)">x</a>',
      '<a href="java\tscript:void(0)">x</a>',
    ]) {
      const root = makeExport({ "p.html": page("", body) });
      const { status, stderr } = run(root);
      expect(status, body).toBe(1);
      expect(stderr, body).toMatch(/p\.html/);
    }
  });

  it("does not mistake text or JSON-LD that mentions onclick= or javascript: for a leftover", () => {
    const html = page(
      '<script type="application/ld+json">{"x":"javascript:alert(1) onclick=x"}</script>',
      "<p>write onclick=x or javascript:y in prose</p>",
    );
    const root = makeExport({ "p.html": html });
    const { status, stderr } = run(root);
    expect(status, stderr).toBe(0);
    expect(read(root, "p.html")).toBe(html);
  });

  it("is a no-op when run a second time", () => {
    const root = makeExport({ "index.html": ORDERED });
    expect(run(root).status).toBe(0);
    const once = read(root, "index.html");
    expect(run(root).status).toBe(0);
    expect(read(root, "index.html")).toBe(once);
  });

  it("prints usage and fails without an export folder", () => {
    const result = spawnSync(process.execPath, [scriptPath], { encoding: "utf8" });
    expect(result.status).toBe(1);
    expect(result.stderr).toMatch(/usage/);
  });
});

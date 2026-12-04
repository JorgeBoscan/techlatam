// Runs the real check-addresses CLI as a black box (spawnSync), like the other
// check-* tests do (an explicit ".ts" import satisfies Node but not tsc).
//
// Two jobs are tested: the deploy gate before the build (`env`), and the check
// of the finished export (`out`) that each page and script uses the addresses
// this environment was built with and not the production defaults.
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { afterEach, describe, expect, it } from "vitest";

const webDir = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const scriptPath = resolve(webDir, "scripts/check-addresses.ts");
const folders: string[] = [];

afterEach(() => {
  for (const folder of folders.splice(0)) rmSync(folder, { recursive: true, force: true });
});

const GOOD_ENV = {
  NEXT_PUBLIC_API_BASE_URL: "https://api.dev.example.test",
  NEXT_PUBLIC_SITE_URL: "https://dev.example.test",
  NEXT_PUBLIC_MCP_URL: "https://mcp.dev.example.test/mcp",
  NEXT_PUBLIC_COGNITO_DOMAIN: "auth.dev.example.test",
  NEXT_PUBLIC_COGNITO_CLIENT_ID: "exampleclientid0123",
};
const NO_ADDRESSES = {
  NEXT_PUBLIC_COGNITO_DOMAIN: "",
  NEXT_PUBLIC_COGNITO_CLIENT_ID: "",
  NEXT_PUBLIC_API_BASE_URL: "",
  NEXT_PUBLIC_SITE_URL: "",
  NEXT_PUBLIC_MCP_URL: "",
  DEPLOY_BUILD: "",
};

function run(args: string[], env: Record<string, string>): { status: number | null; stderr: string } {
  const result = spawnSync(process.execPath, [scriptPath, ...args], {
    encoding: "utf8",
    env: { ...process.env, ...NO_ADDRESSES, ...env },
  });
  return { status: result.status, stderr: result.stderr };
}

/** An export folder with the given files (relative path -> text). */
function makeExport(files: Record<string, string>): string {
  const root = mkdtempSync(join(tmpdir(), "check-addresses-"));
  folders.push(root);
  for (const [name, text] of Object.entries(files)) {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- inside a folder this test made with mkdtempSync.
    mkdirSync(dirname(join(root, name)), { recursive: true });
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- same.
    writeFileSync(join(root, name), text);
  }
  return root;
}

/** A page and a script that between them use the three addresses of GOOD_ENV, plus a contact address. */
const GOOD_OUTPUT = {
  "en.html":
    '<link rel="canonical" href="https://dev.example.test/en"/><p>claude mcp add --transport http techlatam https://mcp.dev.example.test/mcp</p>' +
    "<p>Write to hello@techlatam.dev</p>",
  "_next/static/chunks/app.js": 'fetch("https://api.dev.example.test/v1/me")',
};

describe("check-addresses env (the deploy gate)", () => {
  it("passes a deploy build with all three https addresses", () => {
    expect(run(["env"], { DEPLOY_BUILD: "1", ...GOOD_ENV }).status).toBe(0);
  });

  it.each(Object.keys(GOOD_ENV))("stops a deploy build with %s missing", (name) => {
    const { status, stderr } = run(["env"], { DEPLOY_BUILD: "1", ...GOOD_ENV, [name]: "" });
    expect(status).toBe(1);
    expect(stderr).toContain(name);
    expect(stderr).toMatch(/missing/);
  });

  it.each(Object.keys(GOOD_ENV))("treats an empty %s as missing, and an unset one the same", (name) => {
    const env = { DEPLOY_BUILD: "1", ...Object.fromEntries(Object.entries(GOOD_ENV).filter(([key]) => key !== name)) };
    expect(run(["env"], env).status).toBe(1);
  });

  it.each([
    ["API", "NEXT_PUBLIC_API_BASE_URL", "http://api.dev.example.test"],
    ["site", "NEXT_PUBLIC_SITE_URL", "http://dev.example.test"],
    ["MCP", "NEXT_PUBLIC_MCP_URL", "http://mcp.dev.example.test/mcp"],
  ])("stops a deploy build with an http %s address", (_label, name, value) => {
    const { status, stderr } = run(["env"], { DEPLOY_BUILD: "1", ...GOOD_ENV, [name]: value });
    expect(status).toBe(1);
    expect(stderr).toContain(name);
    expect(stderr).toContain("must be an https address");
  });

  // Each form is refused as a whole text, not just by its path: "?" and "#" (even empty), any whitespace or
  // newline anywhere, a user name or password, upper-case HTTPS, a backslash.
  it.each([
    ["no path", "https://mcp.dev.example.test"],
    ["a bare slash", "https://mcp.dev.example.test/"],
    ["a query", "https://mcp.dev.example.test/mcp?a=1"],
    ["an empty query", "https://mcp.dev.example.test/mcp?"],
    ["a fragment", "https://mcp.dev.example.test/mcp#x"],
    ["an empty fragment", "https://mcp.dev.example.test/mcp#"],
    ["a leading space", " https://mcp.dev.example.test/mcp"],
    ["a trailing space", "https://mcp.dev.example.test/mcp "],
    ["a trailing newline", "https://mcp.dev.example.test/mcp\n"],
    ["a tab inside", "https://mcp.dev.example.test/m\tcp"],
    ["/mcp only in the query", "https://mcp.dev.example.test/?a=/mcp"],
    ["/mcp only in the fragment", "https://mcp.dev.example.test/#/mcp"],
    ["/v1/mcp", "https://mcp.dev.example.test/v1/mcp"],
    ["a trailing slash", "https://mcp.dev.example.test/mcp/"],
    ["a user name and password", "https://user:pass@mcp.dev.example.test/mcp"],
    ["upper-case HTTPS", "HTTPS://mcp.dev.example.test/mcp"],
    ["a backslash", "https://mcp.dev.example.test\\mcp"],
  ])("stops a deploy build whose MCP address has %s", (_label, value) => {
    const { status, stderr } = run(["env"], { DEPLOY_BUILD: "1", ...GOOD_ENV, NEXT_PUBLIC_MCP_URL: value });
    expect(status).toBe(1);
    expect(stderr).toContain("NEXT_PUBLIC_MCP_URL");
    expect(stderr).toContain("path must be exactly /mcp");
  });

  it.each([
    ["a scheme", "https://auth.dev.example.test"],
    ["a wildcard", "*.amazoncognito.com"],
    ["a wildcard label", "*.auth.dev.example.test"],
    ["a port", "auth.dev.example.test:443"],
    ["a path", "auth.dev.example.test/login"],
    ["a trailing newline", "auth.dev.example.test\n"],
    ["upper-case letters", "Auth.dev.example.test"],
    ["no dot", "localhost"],
    ["a space", "auth.dev.example.test evil.test"],
  ])("stops a deploy build whose Cognito domain has %s", (_label, value) => {
    const { status, stderr } = run(["env"], { DEPLOY_BUILD: "1", ...GOOD_ENV, NEXT_PUBLIC_COGNITO_DOMAIN: value });
    expect(status).toBe(1);
    expect(stderr).toContain("NEXT_PUBLIC_COGNITO_DOMAIN must be a bare hostname");
  });

  it.each([
    ["upper-case letters", "ExampleClient"],
    ["an underscore", "example_client"],
    ["a hyphen", "example-client"],
    ["a space", "example client"],
    ["a trailing newline", "exampleclient\n"],
    ["129 characters", "a".repeat(129)],
  ])("stops a deploy build whose Cognito client id has %s", (_label, value) => {
    const { status, stderr } = run(["env"], { DEPLOY_BUILD: "1", ...GOOD_ENV, NEXT_PUBLIC_COGNITO_CLIENT_ID: value });
    expect(status).toBe(1);
    expect(stderr).toContain("NEXT_PUBLIC_COGNITO_CLIENT_ID must be 1 to 128");
  });

  it("accepts a 128-character Cognito client id and a Cognito prefix domain", () => {
    const env = {
      DEPLOY_BUILD: "1",
      ...GOOD_ENV,
      NEXT_PUBLIC_COGNITO_DOMAIN: "tl-dev-auth.auth.us-east-2.amazoncognito.com",
      NEXT_PUBLIC_COGNITO_CLIENT_ID: "a".repeat(128),
    };
    expect(run(["env"], env).status).toBe(0);
  });

  it("ignores the Cognito settings without DEPLOY_BUILD", () => {
    expect(
      run(["env"], { NEXT_PUBLIC_COGNITO_DOMAIN: "https://bad/", NEXT_PUBLIC_COGNITO_CLIENT_ID: "BAD!" }).status,
    ).toBe(0);
  });

  it("stops a deploy build whose MCP address is http, with the https message", () => {
    const { status, stderr } = run(["env"], {
      DEPLOY_BUILD: "1",
      ...GOOD_ENV,
      NEXT_PUBLIC_MCP_URL: "http://mcp.dev.example.test/mcp",
    });
    expect(status).toBe(1);
    expect(stderr).toContain("must be an https address");
  });

  it("accepts an MCP address with a port, since only the path is fixed", () => {
    const env = { DEPLOY_BUILD: "1", ...GOOD_ENV, NEXT_PUBLIC_MCP_URL: "https://mcp.dev.example.test:8443/mcp" };
    expect(run(["env"], env).status).toBe(0);
  });

  it("does not gate a build that is not a deploy build", () => {
    expect(run(["env"], {}).status).toBe(0);
    expect(run(["env"], { DEPLOY_BUILD: "0" }).status).toBe(0);
  });
});

describe("check-addresses out (the finished export)", () => {
  it("passes an export that uses all three addresses it was built with, and keeps contact addresses", () => {
    const { status, stderr } = run(["out", makeExport(GOOD_OUTPUT)], GOOD_ENV);
    expect(status, stderr).toBe(0);
  });

  it.each([
    ["API", "api.dev.example.test", "_next/static/chunks/app.js", "NEXT_PUBLIC_API_BASE_URL"],
    ["site", "dev.example.test/en", "en.html", "NEXT_PUBLIC_SITE_URL"],
    ["MCP", "mcp.dev.example.test", "en.html", "NEXT_PUBLIC_MCP_URL"],
  ])("fails an export that never uses the %s hostname it was given", (label, host, file, name) => {
    // "https://dev.example.test/en" is not a prefix of the MCP address, so only the one address is removed.
    const text = new Map(Object.entries(GOOD_OUTPUT)).get(file) ?? "";
    const without = text.replaceAll(`https://${host}`, "https://other.example.test");
    const { status, stderr } = run(["out", makeExport({ ...GOOD_OUTPUT, [file]: without })], GOOD_ENV);
    expect(status, label).toBe(1);
    expect(stderr).toContain(name);
  });

  it.each([
    ["site", "https://techlatam.dev/en"],
    ["MCP", "https://mcp.techlatam.dev"],
    ["API", "https://api.techlatam.dev"],
  ])("fails an export that still has the default %s address when another was given", (label, leak) => {
    const output = { ...GOOD_OUTPUT, "es.html": `<a href="${leak}/x">leak</a>` };
    const { status, stderr } = run(["out", makeExport(output)], GOOD_ENV);
    expect(status, label).toBe(1);
    expect(stderr).toContain(new URL(leak).hostname);
    expect(stderr).toMatch(/es\.html/);
  });

  it("does not mistake a contact address on the default domain for a leaked site address", () => {
    const output = { ...GOOD_OUTPUT, "es.html": "<p>hola@techlatam.dev y https://dev.example.test/es</p>" };
    expect(run(["out", makeExport(output)], GOOD_ENV).status).toBe(0);
  });

  it("accepts the production defaults when they are what was given, and still needs them in the output", () => {
    const env = {
      NEXT_PUBLIC_API_BASE_URL: "https://api.techlatam.dev",
      NEXT_PUBLIC_SITE_URL: "https://techlatam.dev",
      NEXT_PUBLIC_MCP_URL: "https://mcp.techlatam.dev/mcp",
    };
    const output = {
      "en.html": "https://techlatam.dev/en https://mcp.techlatam.dev/mcp",
      "app.js": 'fetch("https://api.techlatam.dev/v1")',
    };
    expect(run(["out", makeExport(output)], env).status).toBe(0);
    expect(run(["out", makeExport({ ...output, "app.js": "nothing" })], env).status).toBe(1);
  });

  it("skips an address that is not https: a local http site address passes, even if the output lacks it", () => {
    const env = { ...GOOD_ENV, NEXT_PUBLIC_SITE_URL: "http://localhost:3000" };
    const output = { ...GOOD_OUTPUT, "en.html": "<p>mcp https://mcp.dev.example.test/mcp</p>" };
    const { status, stderr } = run(["out", makeExport(output)], env);
    expect(status, stderr).toBe(0);
  });

  it("skips an address that is not set, and checks nothing when none is", () => {
    expect(run(["out", makeExport({ "en.html": "https://techlatam.dev" })], {}).status).toBe(0);
  });

  it("with only site and mcp named (the e2e build), does not check the API address", () => {
    const output = { ...GOOD_OUTPUT, "_next/static/chunks/app.js": "no api here" };
    expect(run(["out", makeExport(output)], GOOD_ENV).status).toBe(1);
    expect(run(["out", makeExport(output), "site", "mcp"], GOOD_ENV).status).toBe(0);
  });

  it("fails on a name it does not know, and without a folder", () => {
    expect(run(["out", makeExport(GOOD_OUTPUT), "smtp"], GOOD_ENV).status).toBe(1);
    expect(run(["out"], GOOD_ENV).status).toBe(1);
    expect(run([], GOOD_ENV).status).toBe(1);
  });
});

describe("the defaults the check knows", () => {
  const read = (path: string): string =>
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- one of three literal paths below, inside web/.
    readFileSync(resolve(webDir, path), "utf8");

  it("are the ones the site itself falls back to, so they cannot drift apart", () => {
    expect(read("src/lib/seo/site.ts")).toContain('const DEFAULT_SITE_ORIGIN = "https://techlatam.dev";');
    expect(read("src/components/app/tokens/mcp-config.ts")).toContain('"https://mcp.techlatam.dev/mcp"');
    const script = read("scripts/check-addresses.ts");
    for (const address of ["https://techlatam.dev", "https://mcp.techlatam.dev/mcp", "https://api.techlatam.dev"]) {
      expect(script).toContain(`"${address}"`);
    }
  });
});

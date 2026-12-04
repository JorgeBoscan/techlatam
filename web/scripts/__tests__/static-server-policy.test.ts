// The e2e and Lighthouse server must send the site's real Content Security
// Policy, read from Terraform, and must refuse to start if that policy is no
// longer the strict one. These tests start e2e/checks/static-server.ts as a
// child process (a black box, like the other scripts' tests) against the real
// Terraform files and against edited copies of them in a temp folder.
//
// "Edited copy" is how each way of weakening the policy is proven: add a
// script source, add script-src-elem, override it in an environment, stop
// headers.tf using the local, or take the file away (no fallback copy).
import { type ChildProcess, spawn } from "node:child_process";
import { cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { basename, dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { afterEach, describe, expect, it } from "vitest";

const testDir = dirname(fileURLToPath(import.meta.url));
const webDir = resolve(testDir, "../..");
const serverPath = resolve(webDir, "e2e/checks/static-server.ts");
const realInfra = resolve(webDir, "../infra");
const V = "modules/site/variables.tf";
const H = "modules/site/headers.tf";

// The policy Terraform ships today, with the e2e test hostnames. Pinned on
// purpose: the maintainer asked that the policy stay exactly as it is, so a
// change to it should fail here and be looked at, not follow along.
// With the Cognito sign-in host (the module has `${var.cognito_domain_name}` in connect-src) or without it
// (the module has no such placeholder): the server must serve either one, so the real file decides which is expected.
function policyWith(cognitoHost?: string): string {
  const extra = cognitoHost === undefined ? "" : " https://" + cognitoHost;
  return [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data:",
    "font-src 'self'",
    `connect-src 'self' https://api.e2e.test https://mcp.e2e.test${extra}`,
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "object-src 'none'",
  ].join("; ");
}

const PLACEHOLDER = "${var.cognito_domain_name}";
const MCP_PLACEHOLDER = "https://${var.mcp_domain_name}";
const realHasPlaceholder = readFileSync(join(realInfra, V), "utf8").includes(PLACEHOLDER);
const EXPECTED_POLICY = realHasPlaceholder ? policyWith("auth.e2e.test") : policyWith();

const children: ChildProcess[] = [];
const folders: string[] = [];

afterEach(() => {
  for (const child of children.splice(0)) child.kill();
  for (const folder of folders.splice(0)) rmSync(folder, { recursive: true, force: true });
});

function tempFolder(): string {
  const folder = mkdtempSync(join(tmpdir(), "static-server-"));
  folders.push(folder);
  return folder;
}

interface Run {
  port: number | null;
  exitCode: number | null;
  stderr: string;
}

/** Starts the server on a free port; resolves when it listens or exits. */
function start(args: string[], env: Record<string, string> = {}): Promise<Run> {
  return new Promise((done) => {
    const child = spawn(process.execPath, [serverPath, ...args], {
      env: {
        ...process.env,
        NEXT_PUBLIC_API_BASE_URL: "",
        NEXT_PUBLIC_MCP_URL: "",
        NEXT_PUBLIC_COGNITO_DOMAIN: "",
        ...env,
      },
    });
    children.push(child);
    let stderr = "";
    child.stderr.on("data", (chunk: Buffer) => {
      stderr += chunk.toString();
      const port = /serving .* on http:\/\/127\.0\.0\.1:(\d+)/.exec(stderr)?.[1];
      if (port !== undefined) done({ port: Number(port), exitCode: null, stderr });
    });
    child.on("exit", (code) => {
      done({ port: null, exitCode: code, stderr });
    });
  });
}

// Every file call in this test goes through these helpers: each path is inside a folder this test made with mkdtempSync.
function write(path: string, text: string): void {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
  writeFileSync(path, text);
}

function exists(path: string): boolean {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
  return existsSync(path);
}

function siteFolder(): string {
  const root = tempFolder();
  write(join(root, "index.html"), "<!doctype html><title>x</title>");
  write(join(root, "404.html"), "<!doctype html><title>not found</title>");
  write(join(root, "app.js"), "self.x=1");
  return root;
}

// Not the provider downloads of a `terraform init` (hundreds of MB, copied once per case): the server reads only the text files.
const withoutTerraformDownloads = (source: string): boolean => basename(source) !== ".terraform";

/** A copy of the real infra files the server reads, with `edit` applied to the named file's text (a new file starts empty). */
function infraCopy(
  edit?: { file: string; change: (text: string) => string; same?: boolean },
  from = realInfra,
): string {
  const copy = join(tempFolder(), "infra");
  cpSync(join(from, "modules/site"), join(copy, "modules/site"), {
    recursive: true,
    filter: withoutTerraformDownloads,
  });
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
  for (const env of readdirSync(join(from, "envs"), { withFileTypes: true }).filter((e) => e.isDirectory())) {
    cpSync(join(from, "envs", env.name), join(copy, "envs", env.name), {
      recursive: true,
      filter: withoutTerraformDownloads,
    });
  }
  if (edit !== undefined) {
    const path = join(copy, edit.file);
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
    const before = existsSync(path) ? readFileSync(path, "utf8") : "";
    const after = edit.change(before);
    if (edit.same !== true) {
      expect(after, `the edit to ${edit.file} changed nothing: the test's target text is gone`).not.toBe(before);
    }
    write(path, after);
  }
  return join(copy, "modules/site/variables.tf");
}

/** A copy of the Terraform files whose connect-src has the Cognito placeholder, or has none, whatever the real file has. */
function fixtureWith(placeholder: boolean): string {
  return infraCopy({
    file: V,
    same: true,
    change: (text) => {
      expect(text, "the MCP placeholder is the anchor of this fixture").toContain(MCP_PLACEHOLDER);
      return text
        .replace(` https://${PLACEHOLDER}`, "")
        .replace(MCP_PLACEHOLDER, placeholder ? `${MCP_PLACEHOLDER} https://${PLACEHOLDER}` : MCP_PLACEHOLDER);
    },
  });
}

// The three policy files the sign-in host is tried against: the real one, and one fixture of each kind.
const sources: [string, () => string[]][] = [
  ["the real Terraform file", () => []],
  ["a policy with the Cognito placeholder", () => [fixtureWith(true)]],
  ["a policy without the Cognito placeholder", () => [fixtureWith(false)]],
];

async function header(run: Run, path: string): Promise<{ status: number; policy: string | null }> {
  const response = await fetch(`http://127.0.0.1:${String(run.port)}${path}`);
  return { status: response.status, policy: response.headers.get("content-security-policy") };
}

describe("static-server policy", () => {
  it("sends the real Terraform policy, with the e2e hostnames, on pages, assets and the 404 page", async () => {
    const run = await start([siteFolder(), "0"]);
    expect(run.port, run.stderr).not.toBeNull();
    for (const [path, status] of [
      ["/", 200],
      ["/index.html", 200],
      ["/app.js", 200],
      ["/missing", 404],
    ] as const) {
      expect(await header(run, path), path).toEqual({ status, policy: EXPECTED_POLICY });
    }
  });

  it("takes the API and MCP hostnames of its policy from the https addresses given by the environment", async () => {
    const run = await start([siteFolder(), "0"], {
      NEXT_PUBLIC_API_BASE_URL: "https://api.other.test",
      NEXT_PUBLIC_MCP_URL: "https://mcp.other.test/mcp",
    });
    expect((await header(run, "/")).policy).toContain(
      "connect-src 'self' https://api.other.test https://mcp.other.test",
    );
  });

  describe.each(sources)("the sign-in host, with %s", (_name, source) => {
    const hasPlaceholder = (name: string): boolean =>
      name === "a policy with the Cognito placeholder" || (name === "the real Terraform file" && realHasPlaceholder);

    it("takes the host of the environment into connect-src, once, and into no other directive", async () => {
      const run = await start([siteFolder(), "0", ...source()], { NEXT_PUBLIC_COGNITO_DOMAIN: "auth.example.test" });
      expect(run.port, run.stderr).not.toBeNull();
      const policy = (await header(run, "/")).policy;
      expect(policy).toBe(policyWith("auth.example.test"));
      expect(policy?.match(/auth\.example\.test/g)).toHaveLength(1);
      for (const directive of policy?.split("; ") ?? []) {
        if (directive.includes("auth.example.test")) expect(directive).toMatch(/^connect-src /);
      }
    });

    it("has the host of the environment on top of the policy's own, whichever the policy is", async () => {
      const run = await start([siteFolder(), "0", ...source()], {
        NEXT_PUBLIC_API_BASE_URL: "https://api.other.test",
        NEXT_PUBLIC_MCP_URL: "https://mcp.other.test/mcp",
        NEXT_PUBLIC_COGNITO_DOMAIN: "auth.other.test",
      });
      expect((await header(run, "/")).policy).toContain(
        "connect-src 'self' https://api.other.test https://mcp.other.test https://auth.other.test;",
      );
    });

    it.each([
      "*.amazoncognito.com",
      "*",
      "https://auth.other.test",
      "auth.other.test:443",
      "auth.other.test/x",
      "auth.example.test; script-src *",
      "auth.example.test script-src",
      "localhost",
    ])("does not start when the sign-in domain is %s: it is not a plain hostname", async (value) => {
      const run = await start([siteFolder(), "0", ...source()], { NEXT_PUBLIC_COGNITO_DOMAIN: value });
      expect(run.port).toBeNull();
      expect(run.exitCode).not.toBe(0);
      expect(run.stderr).toContain("not a plain hostname");
    });

    it("has no sign-in host of its own when the environment gives none (a placeholder takes the default host)", async () => {
      const run = await start([siteFolder(), "0", ...source()]);
      expect(run.port, run.stderr).not.toBeNull();
      const policy = (await header(run, "/")).policy;
      expect(policy).toBe(hasPlaceholder(_name) ? policyWith("auth.e2e.test") : policyWith());
      expect(policy).not.toContain("*");
    });
  });

  it("uses the same API and MCP hostnames as the addresses the Playwright config builds the site with", () => {
    const config = readFileSync(resolve(webDir, "e2e/playwright.config.ts"), "utf8");
    const api = /NEXT_PUBLIC_API_BASE_URL:\s*"https:\/\/([^/"]+)"/.exec(config)?.[1];
    const mcp = /NEXT_PUBLIC_MCP_URL:\s*"https:\/\/([^/"]+)\/mcp"/.exec(config)?.[1];
    expect(`${String(api)} ${String(mcp)}`).toBe("api.e2e.test mcp.e2e.test");
  });

  it("starts from an unedited copy of the Terraform files (control for the edits below)", async () => {
    const run = await start([siteFolder(), "0", infraCopy()]);
    expect(run.port, run.stderr).not.toBeNull();
    expect((await header(run, "/")).policy).toBe(EXPECTED_POLICY);
  });

  it("copies the Terraform text files but not a .terraform folder (provider downloads) of the module or an environment", () => {
    const from = tempFolder();
    for (const file of [
      "modules/site/variables.tf",
      "modules/site/.terraform.lock.hcl",
      "modules/site/.terraform/providers/big",
      "envs/dev/main.tf",
      "envs/dev/.terraform/providers/big",
    ]) {
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- see above.
      mkdirSync(dirname(join(from, file)), { recursive: true });
      write(join(from, file), "x");
    }
    const copied = dirname(dirname(dirname(infraCopy(undefined, from))));
    expect(exists(join(copied, "modules/site/.terraform")), "modules/site/.terraform was copied").toBe(false);
    expect(exists(join(copied, "envs/dev/.terraform")), "envs/dev/.terraform was copied").toBe(false);
    expect(exists(join(copied, "modules/site/.terraform.lock.hcl")), "the lock file must still be copied").toBe(true);
    expect(exists(join(copied, "envs/dev/main.tf"))).toBe(true);
  });

  it("does not start, and has no fallback policy, when the policy file is missing", async () => {
    const run = await start([siteFolder(), "0", join(tempFolder(), "variables.tf")]);
    expect(run.port).toBeNull();
    expect(run.exitCode).toBe(1);
    expect(run.stderr).toMatch(/cannot read the Content-Security-Policy from .*variables\.tf/);
  });

  it("does not start when the file has no policy in it", async () => {
    const folder = tempFolder();
    write(join(folder, "variables.tf"), "# nothing here\n");
    const run = await start([siteFolder(), "0", join(folder, "variables.tf")]);
    expect(run.port).toBeNull();
    expect(run.exitCode).toBe(1);
    expect(run.stderr).toMatch(/could not find the policy list/);
  });

  it("names the file with the problem, not only the policy file, when another Terraform file cannot be read", async () => {
    const run = await start([siteFolder(), "0", infraCopy({ file: H, change: (t) => `${t}\n/* never closed\n` })]);
    expect(run.port).toBeNull();
    expect(run.exitCode).toBe(1);
    expect(run.stderr).toMatch(/modules\/site\/headers\.tf: unterminated \/\*/);
  });

  const weakenings: [string, string, (text: string) => string, RegExp][] = [
    [
      "'unsafe-inline' in script-src",
      "modules/site/variables.tf",
      (t) => t.replace("\"script-src 'self'\"", "\"script-src 'self' 'unsafe-inline'\""),
      /exactly one script-src, and it must be 'self'/,
    ],
    [
      "another script source in script-src",
      "modules/site/variables.tf",
      (t) => t.replace("\"script-src 'self'\"", "\"script-src 'self' https://cdn.example.test\""),
      /exactly one script-src/,
    ],
    [
      "a second script-src",
      "modules/site/variables.tf",
      (t) => t.replace("\"script-src 'self'\",", "\"script-src 'self'\",\n    \"script-src 'self'\","),
      /exactly one script-src/,
    ],
    [
      "no script-src",
      "modules/site/variables.tf",
      (t) => t.replace("    \"script-src 'self'\",\n", ""),
      /exactly one script-src/,
    ],
    [
      "script-src-elem",
      "modules/site/variables.tf",
      (t) =>
        t.replace("\"script-src 'self'\",", "\"script-src 'self'\",\n    \"script-src-elem 'self' 'unsafe-inline'\","),
      /script-src-elem/,
    ],
    [
      "script-src-attr",
      "modules/site/variables.tf",
      (t) => t.replace("\"script-src 'self'\",", "\"script-src 'self'\",\n    \"script-src-attr 'unsafe-inline'\","),
      /script-src-attr/,
    ],
    [
      "a content_security_policy override in an environment",
      "envs/dev/modules_site.tf",
      (t) => `${t}\n  content_security_policy = "default-src * 'unsafe-inline'"\n`,
      /envs\/dev\/modules_site\.tf sets content_security_policy/,
    ],
    [
      "a content_security_policy override in another environment's file",
      "envs/prod/main.tf",
      (t) => `${t}\n    content_security_policy = "default-src *"\n`,
      /envs\/prod\/main\.tf sets content_security_policy/,
    ],
    [
      "headers.tf not using local.content_security_policy",
      "modules/site/headers.tf",
      (t) =>
        t.replace(
          "content_security_policy = local.content_security_policy",
          'content_security_policy = "default-src *"',
        ),
      /headers\.tf does not use local\.content_security_policy/,
    ],
    [
      "the local no longer falling back to the strict default",
      "modules/site/variables.tf",
      (t) =>
        t.replace(
          "coalesce(var.content_security_policy, local.default_content_security_policy)",
          "var.content_security_policy",
        ),
      /not the default policy/,
    ],
    [
      "the variable defaulting to something other than null",
      "modules/site/variables.tf",
      (t) =>
        t.replace(
          "default     = null\n\n  validation {\n    condition     = var.content_security_policy",
          'default     = "default-src *"\n\n  validation {\n    condition     = var.content_security_policy',
        ),
      /no longer defaults to null/,
    ],
    [
      "a value in the policy the server cannot fill in",
      "modules/site/variables.tf",
      (t) => t.replace("${var.mcp_domain_name}", "${var.public_hostname}"),
      /other than the API, MCP and Cognito hostnames/,
    ],

    // --- The Terraform text must be read as Terraform would: live lines only, whole values, every list item a plain string. ---
    [
      "a commented-out correct line above a live permissive one in headers.tf",
      H,
      (t) =>
        t.replace(
          "content_security_policy = local.content_security_policy",
          '# content_security_policy = local.content_security_policy\n      content_security_policy = "default-src *"',
        ),
      /headers\.tf does not use local\.content_security_policy/,
    ],
    [
      "headers.tf using a local that only starts like the real one",
      H,
      (t) =>
        t.replace(
          "content_security_policy = local.content_security_policy",
          "content_security_policy = local.content_security_policy_dev",
        ),
      /headers\.tf does not use local\.content_security_policy/,
    ],
    [
      "headers.tf with the right line followed by a second assignment in the block",
      H,
      (t) =>
        t.replace(
          "content_security_policy = local.content_security_policy",
          'content_security_policy = local.content_security_policy\n      content_security_policy = "default-src *"',
        ),
      /headers\.tf does not use local\.content_security_policy/,
    ],
    [
      "a second content_security_policy block in headers.tf",
      H,
      (t) =>
        `${t}\nresource "aws_cloudfront_response_headers_policy" "other" {\n  security_headers_config {\n    content_security_policy {\n      content_security_policy = local.content_security_policy\n      override                = true\n    }\n  }\n}\n`,
      /headers\.tf does not use local\.content_security_policy/,
    ],
    [
      "headers.tf with override = false",
      H,
      (t) => t.replace(/(content_security_policy = local\.content_security_policy\s+override\s+=\s+)true/, "$1false"),
      /headers\.tf does not set override = true/,
    ],
    [
      "headers.tf with the policy as a heredoc",
      H,
      (t) =>
        t.replace(
          "content_security_policy = local.content_security_policy",
          "content_security_policy = <<EOT\ndefault-src *\nEOT",
        ),
      /headers\.tf does not use local\.content_security_policy/,
    ],
    [
      "a second local with the same name in another file of the module",
      "modules/site/extra.tf",
      () => 'locals {\n  content_security_policy = "default-src *"\n}\n',
      /extra\.tf also mentions the policy/,
    ],
    [
      "a commented-out override in an environment followed by a live one",
      "envs/dev/modules_site.tf",
      (t) => `${t}\n# content_security_policy = null\ncontent_security_policy = "default-src *"\n`,
      /envs\/dev\/modules_site\.tf sets content_security_policy/,
    ],
    [
      "an override in an environment's tfvars file",
      "envs/prod/prod.auto.tfvars",
      () => 'content_security_policy = "default-src *"\n',
      /envs\/prod\/prod\.auto\.tfvars sets content_security_policy/,
    ],
    [
      "an override in an environment as a heredoc",
      "envs/dev/main.tf",
      (t) => `${t}\nlocals {\n  content_security_policy = <<EOT\ndefault-src *\nEOT\n}\n`,
      /envs\/dev\/main\.tf sets content_security_policy/,
    ],
    [
      "a local reference before script-src in the policy list",
      V,
      (t) => t.replace("\"script-src 'self'\",", "local.extra_scripts,\n    \"script-src 'self'\","),
      /not a plain quoted string/,
    ],
    [
      "a function call as a policy list item",
      V,
      (t) => t.replace("\"script-src 'self'\",", 'lower("script-src *"),\n    "script-src \'self\'",'),
      /not a plain quoted string/,
    ],
    [
      "a policy list item with no comma before the next",
      V,
      (t) => t.replace("\"script-src 'self'\",", '"script-src \'self\'"\n    "script-src *",'),
      /not a plain quoted string/,
    ],
    [
      "the live script-src commented out",
      V,
      (t) => t.replace("\"script-src 'self'\",", "# \"script-src 'self'\","),
      /exactly one script-src/,
    ],
    [
      "a permissive script-src with the strict one only in a comment",
      V,
      (t) => t.replace("\"script-src 'self'\",", '"script-src *",\n    // "script-src \'self\'",'),
      /exactly one script-src/,
    ],
    [
      "a mixed-case Script-Src that allows inline scripts",
      V,
      (t) => t.replace("\"script-src 'self'\"", "\"Script-Src 'self' 'unsafe-inline'\""),
      /exactly one script-src/,
    ],
    [
      "a mixed-case second Script-Src",
      V,
      (t) => t.replace("\"script-src 'self'\",", '"script-src \'self\'",\n    "Script-Src *",'),
      /exactly one script-src/,
    ],
    [
      "a mixed-case Script-Src-Elem",
      V,
      (t) => t.replace("\"script-src 'self'\",", '"script-src \'self\'",\n    "Script-Src-Elem *",'),
      /script-src-elem/,
    ],
    [
      "script-src in an item that holds two directives",
      V,
      (t) => t.replace("\"script-src 'self'\"", "\"script-src 'self'; script-src *\""),
      /exactly one script-src/,
    ],
    [
      "an interpolation inside a script-src string",
      V,
      (t) => t.replace("\"script-src 'self'\"", "\"script-src 'self' https://${var.api_domain_name}\""),
      /exactly one script-src, and it must be 'self'/,
    ],
    [
      "an interpolation with a quote inside it",
      V,
      (t) => t.replace("\"script-src 'self'\"", '"script-src \'self\' ${lower("X")}"'),
      /unsupported string|not a plain quoted string/,
    ],
    [
      "an unterminated string",
      V,
      (t) => t.replace("\"script-src 'self'\",", "\"script-src 'self',"),
      /unsupported string|unterminated|not a plain quoted string/,
    ],
    [
      "something after the policy list on its line",
      V,
      (t) => t.replace("\"object-src 'none'\",\n  ])", '"object-src \'none\'",\n  ]) == "" ? "x" : "script-src *"'),
      /or has something after it/,
    ],
    [
      "a second assignment of the default policy",
      V,
      (t) => `${t}\nlocals {\n  default_content_security_policy = join("; ", ["script-src *"])\n}\n`,
      /assigned more than once/,
    ],
    [
      "a commented-out coalesce followed by a live permissive line",
      V,
      (t) =>
        t.replace(
          "content_security_policy = coalesce(var.content_security_policy, local.default_content_security_policy)",
          '# content_security_policy = coalesce(var.content_security_policy, local.default_content_security_policy)\n  content_security_policy = "default-src *"',
        ),
      /not the default policy/,
    ],
    [
      "a conditional after the coalesce",
      V,
      (t) =>
        t.replace(
          "coalesce(var.content_security_policy, local.default_content_security_policy)",
          'coalesce(var.content_security_policy, local.default_content_security_policy) == "" ? "x" : "script-src *"',
        ),
      /not the default policy/,
    ],
    [
      "the coalesce line wrapped over two lines",
      V,
      (t) => t.replace("coalesce(var.content_security_policy, ", "coalesce(var.content_security_policy,\n    "),
      /not the default policy/,
    ],
    [
      "the variable default commented out and replaced",
      V,
      (t) => t.replace("default     = null", '# default     = null\n  default     = "default-src *"'),
      /no longer defaults to null/,
    ],
  ];

  it.each(weakenings)("does not start when Terraform has %s", async (_name, file, change, message) => {
    const run = await start([siteFolder(), "0", infraCopy({ file, change })]);
    expect(run.port, "the server must not listen").toBeNull();
    expect(run.exitCode).toBe(1);
    expect(run.stderr).toMatch(message);
  });

  // Comments are not code: adding or moving them must not stop the server (the reader refuses by shape, not by text).
  const harmless: [string, string, (text: string) => string][] = [
    [
      "a trailing comment on the headers.tf line",
      H,
      (t) => t.replace("= local.content_security_policy", "= local.content_security_policy # the policy"),
    ],
    [
      "a block comment inside the policy list",
      V,
      (t) => t.replace("\"script-src 'self'\",", "/* scripts */ \"script-src 'self'\", // only ours"),
    ],
    [
      "a commented-out override in an environment",
      "envs/dev/modules_site.tf",
      (t) => `${t}\n# content_security_policy = "default-src *"\n`,
    ],
    [
      "a block comment over several lines between the = and the value in headers.tf",
      H,
      (t) =>
        t.replace(
          "= local.content_security_policy",
          "= /* the policy,\n   one line below */ local.content_security_policy",
        ),
    ],
    [
      "a heredoc with an empty body in an environment",
      "envs/dev/main.tf",
      (t) => `${t}\nlocals {\n  note = <<EOT\nEOT\n}\n`,
    ],
  ];

  it.each(harmless)("still starts with %s", async (_name, file, change) => {
    const run = await start([siteFolder(), "0", infraCopy({ file, change })]);
    expect(run.port, run.stderr).not.toBeNull();
    expect((await header(run, "/")).policy).toBe(EXPECTED_POLICY);
  });
});

#!/usr/bin/env node
// Serves a Next.js static export (`out/`) over HTTP so Playwright and
// Lighthouse exercise the artifact that ships, never `next dev` (AGENTS.md
// "Static export only"). Built on node:http instead of an `http-server`/
// `serve` dependency: this WP may not add a dependency (WP01 owns the
// list), and a 40-line server is well inside what the standard library
// already does.

import { type Dirent, readdirSync, readFileSync } from "node:fs";
import { readFile, stat } from "node:fs/promises";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { dirname, extname, join, normalize, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const TEXT_PLAIN = "text/plain; charset=utf-8";

const MIME_TYPES: Record<string, string> = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".mjs": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
  ".ico": "image/x-icon",
  ".webmanifest": "application/manifest+json",
  ".txt": TEXT_PLAIN,
  ".woff2": "font/woff2",
};

// The Content-Security-Policy the site is served with in AWS, so every spec
// and Lighthouse run sees the same rules the real site gets. It is read from
// Terraform (`infra/modules/site/variables.tf`, the module that sets the
// CloudFront header), never copied here: a copy would keep passing after the
// real policy changed. If it cannot be read or understood the server does not
// start, and there is no fallback policy. The only inputs Terraform gets from
// outside are the API, MCP and Cognito hostnames in `connect-src`; tests use these.
const DEFAULT_POLICY_FILE = resolve(
  dirname(fileURLToPath(import.meta.url)),
  "../../../infra/modules/site/variables.tf",
);
const DEFAULT_TEST_API_HOST = "api.e2e.test";
const DEFAULT_TEST_MCP_HOST = "mcp.e2e.test";
const DEFAULT_TEST_COGNITO_HOST = "auth.e2e.test";
// The shape infra/modules/site/variables.tf allows for the Cognito domain: a bare hostname, so no "*" fits.
function isBareHostname(value: string): boolean {
  const labels = value.split(".");
  return (
    labels.length >= 2 &&
    labels.every(
      (label) =>
        label.length >= 1 &&
        label.length <= 63 &&
        /^[a-z0-9-]+$/.test(label) &&
        !label.startsWith("-") &&
        !label.endsWith("-"),
    )
  );
}

/** The Cognito hostname from the environment: undefined when unset or empty, and a throw for anything but a bare hostname. */
function cognitoHostFromEnv(name: string): string | undefined {
  // eslint-disable-next-line security/detect-object-injection -- name is this file's one literal variable name.
  const raw = process.env[name];
  if (raw === undefined || raw === "") return undefined;
  if (!isBareHostname(raw)) throw new Error(`${name} is not a plain hostname`);
  return raw;
}

/** The hostname of an https address in the environment; anything else (unset, or a local http address) takes the default. */
function hostFromEnv(name: string, fallback: string): string {
  // eslint-disable-next-line security/detect-object-injection -- name is one of this file's two literal variable names.
  const raw = process.env[name];
  if (raw === undefined || !URL.canParse(raw)) return fallback;
  const url = new URL(raw);
  return url.protocol === "https:" ? url.hostname : fallback;
}

/** Terraform reads are limited to the policy file and its neighbours: paths come from this script or a test's argument. */
function readTf(path: string): string {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see the comment above.
  return readFileSync(path, "utf8");
}

function listDir(path: string): Dirent[] {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- see readTf.
  return readdirSync(path, { withFileTypes: true });
}

// The Terraform reader below is deliberately small. It understands only the
// exact shape infra uses today and refuses everything else, so a change that
// is merely different (a wrapped line, an extra list item, a second block)
// stops the server until this file is updated on purpose. It is not a parser.
//
// Every check runs on `liveCode()`: the file with comments and heredoc bodies
// removed, so a commented-out line never counts as live and never hides one.
// Strings are left alone, so a `#` or `//` inside one is not a comment.
const TOKEN_PARTS = [
  /"(?:[^"\\\n]|\\.)*"/, // a string: kept as it is
  /#[^\n]*|\/\/[^\n]*/, // a line comment
  /\/\*[\s\S]*?\*\//, // a block comment
  /<<-?([A-Za-z_]\w*)[ \t]*(?=\n)[\s\S]*?\n[ \t]*\1[ \t]*(?=\n|$)/, // a heredoc, whole (the body may be empty)
  /"|\/\*|<<-?[A-Za-z_]/, // what is left of an unterminated string, comment or heredoc
];
// eslint-disable-next-line security/detect-non-literal-regexp -- built only from the literal parts above.
const TOKENS = new RegExp(TOKEN_PARTS.map((part) => part.source).join("|"), "g");

function checkString(token: string): string {
  const opened = (token.match(/\$\{/g) ?? []).length;
  const closed = (token.match(/\$\{[^}"{]*\}/g) ?? []).length;
  if (token === '"' || token.includes("%{") || opened !== closed) {
    throw new Error(`unsupported string in Terraform: ${token.slice(0, 40)}`);
  }
  return token;
}

/** The file without comments and heredoc bodies. Anything it cannot tokenize (unterminated string, comment or heredoc) throws. */
function liveCode(tf: string): string {
  return tf.replaceAll("\r\n", "\n").replace(TOKENS, (token: string) => {
    if (token.startsWith('"')) return checkString(token);
    if (token.startsWith("#") || token.startsWith("//")) return "";
    if (token.startsWith("/*") && token.endsWith("*/")) return " "; // one space, as HCL reads it: a comment never ends the line it sits in
    if (token.startsWith("<<") && token.includes("\n")) return "<<HEREDOC";
    throw new Error(`unterminated ${token.slice(0, 2)} in Terraform`);
  });
}

/** `liveCode()` of a file, with its path in the error: the message must name the file with the problem. */
function liveCodeOf(path: string): string {
  try {
    return liveCode(readTf(path));
  } catch (error) {
    throw new Error(`${path}: ${error instanceof Error ? error.message : String(error)}`, { cause: error });
  }
}

const ASSIGNMENT = /(?<![\w.-])([A-Za-z_][\w-]*)[ \t]*=(?!=)([^\n]*)/g;

/** The whole live value (to the end of the line, spaces collapsed) of every `name = value` in the code. */
function assignments(code: string, name: string): string[] {
  return [...code.matchAll(ASSIGNMENT)]
    .filter((match) => match[1] === name)
    .map((match) => (match[2] ?? "").replace(/\s+/g, " ").trim());
}

function between(text: string, start: RegExp, end: string, what: string): string {
  const from = start.exec(text);
  if (from === null) throw new Error(`could not find ${what}`);
  const rest = text.slice(from.index + from[0].length);
  const to = rest.indexOf(end);
  if (to === -1) throw new Error(`could not find the end of ${what}`);
  return rest.slice(0, to);
}

const POLICY_LIST_START = /(?<![\w-])default_content_security_policy[ \t]*=[ \t]*join\(\s*"; "\s*,\s*\[/g;

interface Hosts {
  api: string;
  mcp: string;
  cognito: string | undefined;
}

const COGNITO_PLACEHOLDER = "${var.cognito_domain_name}";

/**
 * Fills in the hostnames. A policy with the Cognito placeholder takes the environment's host, else the default one.
 * A policy without it (Terraform before the sign-in settings) gets the environment's host added to `connect-src` only,
 * and nothing when none is given.
 */
function fillHosts(joined: string, hosts: Hosts): string {
  const policy = joined
    .replaceAll("${var.api_domain_name}", hosts.api)
    .replaceAll("${var.mcp_domain_name}", hosts.mcp)
    .replaceAll(COGNITO_PLACEHOLDER, hosts.cognito ?? DEFAULT_TEST_COGNITO_HOST);
  if (policy.includes("${")) throw new Error("the policy uses a value other than the API, MCP and Cognito hostnames");
  const host = hosts.cognito;
  if (joined.includes(COGNITO_PLACEHOLDER) || host === undefined) return policy;
  const directives = policy.split("; ");
  const index = directives.findIndex((directive) => directive.startsWith("connect-src "));
  if (index < 0) throw new Error("the policy has no connect-src to add the sign-in domain to");
  return directives.map((directive, at) => (at === index ? `${directive} https://${host}` : directive)).join("; ");
}

/** Rebuilds the module's default policy from its `join("; ", [...])` list, filling in the hostnames. */
function buildPolicy(code: string, hosts: Hosts): string {
  const starts = [...code.matchAll(POLICY_LIST_START)];
  const first = starts[0];
  if (first === undefined) throw new Error("could not find the policy list");
  if (starts.length !== 1 || assignments(code, "default_content_security_policy").length !== 1) {
    throw new Error("the default policy is assigned more than once");
  }
  // Every item must be a plain quoted string followed by a comma (or the closing bracket): a reference such as
  // local.x in the list would be skipped by a text search, and browsers use the first script-src they see.
  const item = /\s*"([^"\\\n]*)"\s*(?:,|(?=\]))/y;
  const directives: string[] = [];
  let at = first.index + first[0].length;
  for (;;) {
    item.lastIndex = at;
    const found = item.exec(code);
    if (found === null) break;
    directives.push(found[1] ?? "");
    at = item.lastIndex;
  }
  const end = /\s*\]\s*\)[ \t]*(?:\n|$)/y;
  end.lastIndex = at;
  if (!end.test(code)) {
    throw new Error("the policy list has an item that is not a plain quoted string, or has something after it");
  }
  if (directives.length === 0) throw new Error("the policy list is empty");
  return fillHosts(directives.join("; "), hosts);
}

const COALESCE = "coalesce(var.content_security_policy, local.default_content_security_policy)";

/** The policy only counts if it is the one the module attaches: no override, no other source of scripts. */
function checkPolicy(policy: string, code: string): void {
  const directives = policy
    .split(";")
    .map((directive) => directive.trim().replace(/\s+/g, " "))
    .filter((directive) => directive !== "");
  const named = directives.map((directive) => ({ name: (directive.split(" ")[0] ?? "").toLowerCase(), directive }));
  const names = named.map((entry) => entry.name);
  for (const forbidden of ["script-src-elem", "script-src-attr"]) {
    if (names.includes(forbidden)) throw new Error(`the policy has a ${forbidden} directive`);
  }
  const scriptSrc = named.filter((entry) => entry.name === "script-src").map((entry) => entry.directive);
  if (scriptSrc.length !== 1 || scriptSrc[0]?.toLowerCase() !== "script-src 'self'") {
    throw new Error(
      `the policy must have exactly one script-src, and it must be 'self'; got: ${scriptSrc.join(" | ")}`,
    );
  }
  if (assignments(code, "content_security_policy").join("\n") !== COALESCE) {
    throw new Error("local.content_security_policy is not the default policy unless the variable is set");
  }
  const blocks = [...code.matchAll(/variable\s+"content_security_policy"\s*\{/g)].length;
  const variable = between(
    code,
    /variable\s+"content_security_policy"\s*\{/,
    "\n}",
    'variable "content_security_policy"',
  );
  if (blocks !== 1 || assignments(variable, "default").join("\n") !== "null") {
    throw new Error('variable "content_security_policy" no longer defaults to null');
  }
}

/** headers.tf must attach local.content_security_policy, once, with override on. */
function checkHeaders(code: string): void {
  const start = /(?<![\w"-])content_security_policy\s*\{/g;
  const blocks = [...code.matchAll(start)].length;
  const block = between(code, start, "}", "the content_security_policy block in headers.tf");
  const attached = assignments(block, "content_security_policy").join("\n") === "local.content_security_policy";
  if (blocks !== 1 || assignments(code, "content_security_policy").length !== 1 || !attached) {
    throw new Error("headers.tf does not use local.content_security_policy, once, in one block");
  }
  if (assignments(block, "override").join("\n") !== "true") throw new Error("headers.tf does not set override = true");
}

/** Reads the files that decide the policy the header carries: the module's own .tf files and every environment's. */
function checkWiring(policyFile: string): void {
  const moduleDir = dirname(policyFile);
  for (const file of listDir(moduleDir).filter((entry) => entry.name.endsWith(".tf"))) {
    const path = join(moduleDir, file.name);
    if (resolve(path) === resolve(policyFile)) continue;
    const code = liveCodeOf(path);
    if (file.name === "headers.tf") checkHeaders(code);
    else if (code.includes("content_security_policy")) throw new Error(`${file.name} also mentions the policy`);
  }
  if (!listDir(moduleDir).some((entry) => entry.name === "headers.tf")) throw new Error("headers.tf is missing");
  const envsDir = resolve(moduleDir, "../../envs");
  for (const env of listDir(envsDir).filter((entry) => entry.isDirectory())) {
    for (const file of listDir(join(envsDir, env.name)).filter((entry) => /\.tf(vars|\.json)?$/.test(entry.name))) {
      if (liveCodeOf(join(envsDir, env.name, file.name)).includes("content_security_policy")) {
        throw new Error(
          `infra/envs/${env.name}/${file.name} sets content_security_policy; the module default is not what ships`,
        );
      }
    }
  }
}

/** The policy header value for this run. Throws, with the reason, if it cannot be trusted. */
function loadPolicy(policyFile: string): string {
  try {
    const hosts = {
      api: hostFromEnv("NEXT_PUBLIC_API_BASE_URL", DEFAULT_TEST_API_HOST),
      mcp: hostFromEnv("NEXT_PUBLIC_MCP_URL", DEFAULT_TEST_MCP_HOST),
      cognito: cognitoHostFromEnv("NEXT_PUBLIC_COGNITO_DOMAIN"),
    };
    const code = liveCode(readTf(policyFile));
    const policy = buildPolicy(code, hosts);
    checkPolicy(policy, code);
    checkWiring(policyFile);
    return policy;
  } catch (error) {
    throw new Error(
      `cannot read the Content-Security-Policy from ${policyFile}: ${error instanceof Error ? error.message : String(error)}`,
      { cause: error },
    );
  }
}

/** Resolves a request path to a file under root, trying the export's own `.html` and `index.html` fallbacks. */
async function resolveFile(root: string, requestPath: string): Promise<string | null> {
  const decoded = decodeURIComponent(requestPath.split("?")[0] ?? "/");
  // Strips any leading "../" so a request can never escape `root` (defence
  // in depth; this server only ever serves a build directory we created).
  const safePath = normalize(decoded).replace(/^(?:\.\.[/\\])+/, "");
  const candidates =
    safePath === "/" || safePath === "" ? ["index.html"] : [safePath, `${safePath}.html`, join(safePath, "index.html")];
  for (const candidate of candidates) {
    const full = join(root, candidate);
    try {
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- full is built from `root` (a CLI arg this process trusts) plus a path normalized above to stay inside it.
      const info = await stat(full);
      if (info.isFile()) return full;
    } catch {
      // Not this candidate; try the next one.
    }
  }
  return null;
}

function startServer(root: string, port: number, policy: string): void {
  const server = createServer((req, res) => {
    // On every response, like CloudFront's response-headers policy does in AWS.
    res.setHeader("Content-Security-Policy", policy);
    resolveFile(root, req.url ?? "/")
      .then(async (filePath) => {
        if (filePath === null) {
          // Serve the export's own 404.html when the build produced one,
          // so a 404-page spec sees the real body a host would serve
          // instead of this server's placeholder text.
          const notFoundPage = await resolveFile(root, "/404.html");
          if (notFoundPage !== null) {
            // eslint-disable-next-line security/detect-non-literal-fs-filename -- notFoundPage came from resolveFile, which only returns paths under root.
            const body = await readFile(notFoundPage);
            res.writeHead(404, { "Content-Type": MIME_TYPES[".html"] });
            res.end(body);
            return;
          }
          res.writeHead(404, { "Content-Type": TEXT_PLAIN });
          res.end("Not found");
          return;
        }
        // eslint-disable-next-line security/detect-non-literal-fs-filename -- filePath came from resolveFile, which only returns paths under root.
        const body = await readFile(filePath);
        res.writeHead(200, { "Content-Type": MIME_TYPES[extname(filePath)] ?? "application/octet-stream" });
        res.end(body);
      })
      .catch(() => {
        res.writeHead(500, { "Content-Type": TEXT_PLAIN });
        res.end("Internal error");
      });
  });
  server.listen(port, "127.0.0.1", () => {
    console.warn(
      `static-server: serving ${root} on http://127.0.0.1:${String((server.address() as AddressInfo).port)}`,
    );
  });
}

const [, , rootArg, portArg, policyArg] = process.argv;
if (!rootArg) {
  console.error("usage: node static-server.ts <root-dir> [port] [policy-file]");
  process.exitCode = 1;
} else {
  try {
    startServer(rootArg, Number(portArg ?? 4310), loadPolicy(policyArg ?? DEFAULT_POLICY_FILE));
  } catch (error) {
    console.error(`static-server: ${error instanceof Error ? error.message : String(error)}`);
    process.exitCode = 1;
  }
}

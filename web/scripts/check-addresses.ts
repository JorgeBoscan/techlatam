#!/usr/bin/env node
// Keeps a build honest about the three addresses it is made with: the API
// (`NEXT_PUBLIC_API_BASE_URL`), the site (`NEXT_PUBLIC_SITE_URL`) and the MCP
// server (`NEXT_PUBLIC_MCP_URL`, ending in `/mcp`). Two uses:
//
//   node check-addresses.ts env
//     Before `next build`. When `DEPLOY_BUILD=1`, stops the build if any of the
//     three is missing (an empty value counts as missing), is not https, or the
//     MCP address is not a plain https address whose path is exactly `/mcp` (no
//     `?`, `#`, whitespace, user name or password). It also stops the build if
//     the Cognito sign-in settings are missing or malformed:
//     `NEXT_PUBLIC_COGNITO_DOMAIN` must be a bare hostname (no scheme, port,
//     path or wildcard) and `NEXT_PUBLIC_COGNITO_CLIENT_ID` must match
//     `^[a-z0-9]{1,128}$`. A deployed site is never in mock sign-in mode, so
//     both are required. Without DEPLOY_BUILD it does nothing: a local build
//     uses the local `.env` and the defaults.
//
//   node check-addresses.ts out <export-dir> [api|site|mcp ...]
//     After the build. For each named address (all three by default) that is
//     set to an https address: the export must use that hostname somewhere, and
//     must not still use the production default's hostname (unless that is the
//     address given). A set address that is not https (a local http one) is
//     skipped; a deploy build has already refused it. Only `https://<host>`
//     is read, so contact addresses on the default domain (`hello@techlatam.dev`)
//     are not counted.
//
// The defaults below are the production addresses the site falls back to
// (`lib/seo/site.ts`, `components/app/tokens/mcp-config.ts`); the API has no
// fallback in code, its production address is only the one to reject here. A
// test keeps the first two in step with those files (this script can't import
// them: tsc rejects the ".ts" an import needs).

import { readdirSync, readFileSync } from "node:fs";
import { extname, join, relative } from "node:path";

type Name = "api" | "site" | "mcp";

const ADDRESSES: Record<Name, { env: string; production: string }> = {
  api: { env: "NEXT_PUBLIC_API_BASE_URL", production: "https://api.techlatam.dev" },
  site: { env: "NEXT_PUBLIC_SITE_URL", production: "https://techlatam.dev" },
  mcp: { env: "NEXT_PUBLIC_MCP_URL", production: "https://mcp.techlatam.dev/mcp" },
};
const NAMES = Object.keys(ADDRESSES) as Name[];
const TEXT_FILES = new Set([".html", ".js", ".mjs", ".txt", ".xml", ".json", ".css"]);

function isName(value: string): value is Name {
  return (NAMES as string[]).includes(value);
}

/** The address from the environment; an empty value is missing. */
function given(name: Name): string | undefined {
  // eslint-disable-next-line security/detect-object-injection -- name is one of the three literal keys of ADDRESSES.
  const value = process.env[ADDRESSES[name].env];
  return value === undefined || value === "" ? undefined : value;
}

function parse(value: string): URL | null {
  return URL.canParse(value) ? new URL(value) : null;
}

function describeEnv(name: Name, value: string | undefined): string[] {
  // eslint-disable-next-line security/detect-object-injection -- name is one of the three literal keys of ADDRESSES.
  const variable = ADDRESSES[name].env;
  if (value === undefined) return [`${variable} is missing`];
  const url = parse(value);
  if (url?.protocol !== "https:") return [`${variable} must be an https address, got "${value}"`];
  // One strict check on the raw text: the address must be exactly the parsed origin plus "/mcp". A URL parser is
  // forgiving (it drops outer spaces, tabs and newlines, reads "\" as "/", lowercases "HTTPS", ignores a user
  // name and password in `origin`), so anything it would tidy up differs from the text and is refused: "?" and "#"
  // (even empty), whitespace anywhere, a backslash, a user name or password, upper-case "HTTPS". A port is kept
  // by `origin`, so it is allowed; `:443` is dropped by it, so it is refused.
  if (name === "mcp" && value !== `${url.origin}/mcp`) {
    return [
      `${variable} must be a plain https address, and the path must be exactly /mcp, got ${JSON.stringify(value)}`,
    ];
  }
  return [];
}

// The same hostname shape infra/modules/site/variables.tf allows (dot-separated labels, no "*"), written without a
// backtracking pattern.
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
const COGNITO_CLIENT_ID = /^[a-z0-9]{1,128}$/;

function describeCognito(variable: string, valid: (value: string) => boolean, shape: string): string[] {
  // eslint-disable-next-line security/detect-object-injection -- variable is one of the two literal names below.
  const value = process.env[variable];
  if (value === undefined || value === "") return [`${variable} is missing`];
  return valid(value) ? [] : [`${variable} must be ${shape}, got ${JSON.stringify(value)}`];
}

function checkEnv(): string[] {
  if (process.env.DEPLOY_BUILD !== "1") return [];
  return [
    ...NAMES.flatMap((name) => describeEnv(name, given(name))),
    ...describeCognito(
      "NEXT_PUBLIC_COGNITO_DOMAIN",
      isBareHostname,
      "a bare hostname (no scheme, port, path or wildcard)",
    ),
    ...describeCognito(
      "NEXT_PUBLIC_COGNITO_CLIENT_ID",
      (value) => COGNITO_CLIENT_ID.test(value),
      "1 to 128 lower-case letters and digits",
    ),
  ];
}

function walk(dir: string, visit: (file: string) => void): void {
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is the export folder given on the command line, or a folder found under it.
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) walk(join(dir, entry.name), visit);
    else if (TEXT_FILES.has(extname(entry.name))) visit(join(dir, entry.name));
  }
}

/** A hostname at the end of a sentence ("... https://techlatam.dev.") is the same host. */
function withoutTrailingDots(host: string): string {
  let end = host.length;
  while (end > 0 && host.charAt(end - 1) === ".") end -= 1;
  return host.slice(0, end);
}

/** Every hostname the export names after `https://`, with the files that name it. */
function httpsHosts(exportDir: string): Map<string, string[]> {
  const hosts = new Map<string, string[]>();
  walk(exportDir, (file) => {
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- file comes from walk(), under the export folder.
    const text = readFileSync(file, "utf8");
    for (const match of text.matchAll(/https:\/\/([a-z0-9.-]+)/gi)) {
      const host = withoutTrailingDots((match[1] ?? "").toLowerCase());
      const files = hosts.get(host) ?? [];
      if (!files.includes(relative(exportDir, file))) files.push(relative(exportDir, file));
      hosts.set(host, files);
    }
  });
  return hosts;
}

function checkOne(name: Name, hosts: Map<string, string[]>): string[] {
  const address = given(name);
  const url = address === undefined ? null : parse(address);
  if (url?.protocol !== "https:") return [];
  // eslint-disable-next-line security/detect-object-injection -- name is one of the three literal keys of ADDRESSES.
  const { env, production } = ADDRESSES[name];
  const productionHost = new URL(production).hostname;
  const problems: string[] = [];
  if (!hosts.has(url.hostname)) problems.push(`nothing in the export uses https://${url.hostname} (${env})`);
  const leaked = hosts.get(productionHost);
  if (url.hostname !== productionHost && leaked !== undefined) {
    problems.push(
      `https://${productionHost} is still used although ${env} is https://${url.hostname}: ${leaked.slice(0, 3).join(", ")}`,
    );
  }
  return problems;
}

function checkOutput(exportDir: string, names: Name[]): string[] {
  const hosts = httpsHosts(exportDir);
  return names.flatMap((name) => checkOne(name, hosts));
}

function main(): void {
  const [, , mode, exportDir, ...rest] = process.argv;
  const unknown = rest.filter((name) => !isName(name));
  let problems: string[];
  if (mode === "env") {
    problems = checkEnv();
  } else if (mode === "out" && exportDir !== undefined && unknown.length === 0) {
    problems = checkOutput(exportDir, rest.length > 0 ? rest.filter(isName) : NAMES);
  } else {
    console.error("usage: node check-addresses.ts env | out <export-dir> [api|site|mcp ...]");
    process.exitCode = 1;
    return;
  }
  if (problems.length > 0) {
    console.error(`check-addresses: FAIL\n  ${problems.join("\n  ")}`);
    process.exitCode = 1;
    return;
  }
  console.warn(`check-addresses ${mode}: ok`);
}

if (process.argv[1]?.endsWith("check-addresses.ts") === true) {
  main();
}

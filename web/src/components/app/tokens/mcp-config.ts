/**
 * The MCP client configuration snippets (T088). One builder per client,
 * all taking the same `token` argument, so the filled-in variant shown
 * inside the creation dialog (F1) and the placeholder variant shown from
 * the Connect page (FR-045) are the *same* strings with one substitution
 * — there is no second copy of the instructions to drift.
 *
 * Every snippet is built from data and serialised (JSON.stringify, a
 * line array, a shell-quoted argument), never by pasting the token into
 * a hand-written template: a token containing a quote or a brace must
 * not be able to produce a broken config block (T088 edge case).
 */

/**
 * The MCP endpoint clients connect to, always ending in `/mcp`. An endpoint
 * is configuration, not behaviour, so it is read from the environment (the
 * static export inlines `NEXT_PUBLIC_*` at build time, and only for dot
 * notation); an empty value counts as missing. The fallback is the production
 * address from docs/design/pages/SetupSteps.dc.html, which keeps the page
 * correct in a build that does not set the variable.
 * `scripts/check-addresses.ts` refuses a deploy build without it and checks the
 * built pages use it. The landing page shows the same address (see
 * `landing-connect-ai.tsx`), so there is one place it can come from.
 */
const configuredMcpUrl = process.env.NEXT_PUBLIC_MCP_URL;
export const MCP_SERVER_URL =
  configuredMcpUrl !== undefined && configuredMcpUrl !== "" ? configuredMcpUrl : "https://mcp.techlatam.dev/mcp";

/** The literal stand-in shown instead of a real token (FR-045). */
export const TOKEN_PLACEHOLDER = "YOUR_TOKEN";

/** The environment variable the Codex and Cursor configurations read the token from. */
const TOKEN_ENV_VAR = "TECHLATAM_TOKEN";

export const CLIENT_IDS = ["claudeDesktop", "claudeCode", "codex", "cursor", "other"] as const;

export type ClientId = (typeof CLIENT_IDS)[number];

export interface ClientSetup {
  readonly id: ClientId;
  /** The configuration block to copy. */
  readonly code: string;
  /**
   * The shell line that puts the token in the environment, for the two
   * clients whose configuration file reads it from there instead of
   * inlining it. Absent for the clients that carry the token directly.
   */
  readonly envCode?: string;
}

/** Wraps a value as a single-quoted POSIX shell word, so quotes in it cannot end the word. */
function shellQuote(value: string): string {
  return `'${value.replaceAll("'", "'\\''")}'`;
}

/**
 * The shell word for a value, written the way the design shows it (double quotes: `--header "Authorization: Bearer
 * YOUR_TOKEN"`) when it holds nothing a shell would expand, and single-quoted otherwise, so a stray quote or `$` in
 * a value can never end the word (real tokens are `tl_pat_` plus letters and digits, so they take the plain form).
 */
function shellWord(value: string): string {
  return /^[\w :./-]*$/.test(value) ? `"${value}"` : shellQuote(value);
}

function claudeDesktopCode(token: string): string {
  return [
    `URL: ${MCP_SERVER_URL}`,
    "Authentication: No sign in",
    `Request header: Authorization = Bearer ${token}`,
  ].join("\n");
}

function claudeCodeCode(token: string): string {
  const header = shellWord(`Authorization: Bearer ${token}`);
  return [`claude mcp add --transport http techlatam ${MCP_SERVER_URL} \\`, `  --header ${header}`].join("\n");
}

/**
 * One TOML block for the "ChatGPT / Codex" tab (SetupSteps.dc.html): the Codex CLI, the Codex IDE extension and the
 * ChatGPT desktop app read the same `~/.codex/config.toml`.
 * `JSON.stringify` produces a valid TOML basic string for the values.
 */
function codexCode(): string {
  return [
    "[mcp_servers.techlatam]",
    `url = ${JSON.stringify(MCP_SERVER_URL)}`,
    `bearer_token_env_var = ${JSON.stringify(TOKEN_ENV_VAR)}`,
  ].join("\n");
}

function cursorCode(): string {
  const bearer = JSON.stringify(`Bearer \${env:${TOKEN_ENV_VAR}}`);
  return [
    "{",
    '  "mcpServers": {',
    '    "techlatam": {',
    `      "url": ${JSON.stringify(MCP_SERVER_URL)},`,
    `      "headers": { "Authorization": ${bearer} }`,
    "    }",
    "  }",
    "}",
  ].join("\n");
}

function otherCode(token: string): string {
  return [`URL: ${MCP_SERVER_URL}`, "Transport: Streamable HTTP", `Header: Authorization: Bearer ${token}`].join("\n");
}

function envCode(token: string): string {
  return `export ${TOKEN_ENV_VAR}=${shellWord(token)}`;
}

/** The five tabs of the design, in its order. */
export function clientSetups(token: string): ClientSetup[] {
  return [
    { id: "claudeDesktop", code: claudeDesktopCode(token) },
    { id: "claudeCode", code: claudeCodeCode(token) },
    { id: "codex", code: codexCode(), envCode: envCode(token) },
    { id: "cursor", code: cursorCode(), envCode: envCode(token) },
    { id: "other", code: otherCode(token) },
  ];
}

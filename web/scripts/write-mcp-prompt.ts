// Writes src/lib/mcp-prompt.json, the website's paste-box prompt (v0-29): the MCP profile_from_cv prompt's shared body
// (internal/mcpserver/profile_prompt_body.txt, which the Go server embeds) with the paste ending
// (profile_prompt_paste_end.txt) instead of the MCP one: the two never hold separate copies of the body. The
// output is generated and git-ignored, written by `npm run write:generated` before every build, dev, lint and test,
// and rewritten only when it changes.
//
// Usage: node scripts/write-mcp-prompt.ts
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const web = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const part = (name: string): string =>
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- fixed file names in internal/mcpserver, never input
  readFileSync(resolve(web, "../internal/mcpserver", name), "utf8").trim();
const target = resolve(web, "src/lib/mcp-prompt.json");

// The shared body with the paste ending: a plain AI chat has no set_profile tool, so it asks for the JSON only.
const pastePrompt = `${part("profile_prompt_body.txt")} ${part("profile_prompt_paste_end.txt")}`;
const json = `${JSON.stringify({ pastePrompt }, null, 2)}\n`;
if (!existsSync(target) || readFileSync(target, "utf8") !== json) writeFileSync(target, json);

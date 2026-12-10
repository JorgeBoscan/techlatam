// Writes src/lib/mcp-prompt.json, the website's prompts per language (v0-29, v0-36, v0-37): for each locale the MCP
// profile_from_cv prompt's shared body (internal/mcpserver/profile_prompt_body.<locale>.txt, which the Go server
// embeds) with the paste ending (profile_prompt_paste_end.<locale>.txt) for the paste box, and with the MCP ending
// (profile_prompt_mcp_end.<locale>.txt, which names set_profile) for the connect panel: the two never hold separate
// copies of the body, and no language holds a copy of another. The output is generated and git-ignored, written by
// `npm run write:generated` before every build, dev, lint and test, and rewritten only when it changes.
//
// Usage: node scripts/write-mcp-prompt.ts
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const web = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const part = (name: string, locale: string): string =>
  // eslint-disable-next-line security/detect-non-literal-fs-filename -- fixed file names in internal/mcpserver, never input
  readFileSync(resolve(web, "../internal/mcpserver", `profile_prompt_${name}.${locale}.txt`), "utf8").trim();
const target = resolve(web, "src/lib/mcp-prompt.json");

// The locales, as SUPPORTED_LOCALES in src/i18n/locales.ts (a test checks the two agree; node cannot import that file
// without its extension). A missing file stops the script.
const LOCALES = ["en", "es", "pt"];

const prompts = Object.fromEntries(
  LOCALES.map((locale) => [
    locale,
    {
      // The shared body with the paste ending: a plain AI chat has no set_profile tool, so it asks for the JSON only.
      pastePrompt: `${part("body", locale)} ${part("paste_end", locale)}`,
      // A connected assistant has the set_profile tool, so it is asked to call it.
      mcpPrompt: `${part("body", locale)} ${part("mcp_end", locale)}`,
    },
  ]),
);
const json = `${JSON.stringify(prompts, null, 2)}\n`;
if (!existsSync(target) || readFileSync(target, "utf8") !== json) writeFileSync(target, json);

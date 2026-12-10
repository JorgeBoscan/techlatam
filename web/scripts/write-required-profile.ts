// Writes src/lib/required-profile.json, the website mock's copy of the required profile set: just the
// "x-required-profile" array of schemas/mcp/set_profile.input.json (v0-36), the one place the list is written. The
// whole schema is not imported because the bundler refuses paths outside web/ and the schema's $id and $ref are
// techlatam.dev addresses that check-addresses refuses in the e2e build. The output is generated and git-ignored,
// written by `npm run write:generated` before every build, dev, lint and test, and rewritten only when it changes.
// A unit test (api-mock/index.test.ts) fails when the copy and the schema differ.
//
// Usage: node scripts/write-required-profile.ts
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const web = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const source = resolve(web, "../schemas/mcp/set_profile.input.json");
const target = resolve(web, "src/lib/required-profile.json");

const schema = JSON.parse(readFileSync(source, "utf8")) as { "x-required-profile"?: unknown };
const pointers = schema["x-required-profile"];
if (!Array.isArray(pointers) || pointers.length === 0 || !pointers.every((p) => typeof p === "string")) {
  throw new Error("set_profile.input.json has no x-required-profile list of JSON pointers");
}
const json = `${JSON.stringify({ required: pointers }, null, 2)}\n`;
if (!existsSync(target) || readFileSync(target, "utf8") !== json) writeFileSync(target, json);

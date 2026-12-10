// Runs the dev gate's composed CloudFront Function (dev-gate.js.tftpl, rendered
// the way the module does) in a bare VM, as in CloudFront. Only `require` of
// node's crypto is provided: the runtime offers `crypto` the same way.
const test = require("node:test");
const assert = require("node:assert/strict");
const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const CREDENTIAL = "Basic " + Buffer.from("techlatam:test-only-credential-0000").toString("base64");
const hash = (v) => crypto.createHash("sha256").update(v).digest("hex");

// Same substitutions as function.tf: the hash, and trailing-slash.js with
// its handler renamed.
const slash = fs
  .readFileSync(path.join(__dirname, "trailing-slash.js"), "utf8")
  .replace("function handler(event)", "function trailingSlash(event)");
const source = fs
  .readFileSync(path.join(__dirname, "dev-gate.js.tftpl"), "utf8")
  .replace("${expected_sha256}", hash(CREDENTIAL))
  .replace("${trailing_slash_source}", () => slash);

const ctx = vm.createContext({ require: (m) => (m === "crypto" ? crypto : assert.fail("unexpected require " + m)) });
vm.runInContext(source, ctx);

const run = (uri, authorization) => {
  const headers = authorization === undefined ? {} : { authorization: { value: authorization } };
  return ctx.handler({ request: { uri, querystring: {}, method: "GET", headers } });
};

const CHALLENGE = 'Basic realm="techlatam dev", charset="UTF-8"';

test("robots.txt is answered without credentials", () => {
  const r = run("/robots.txt");
  assert.equal(r.statusCode, 200);
  assert.equal(r.body, "User-agent: *\nDisallow: /\n");
  assert.equal(r.headers["content-type"].value, "text/plain; charset=utf-8");
});

test("no credential gets a Basic challenge", () => {
  const r = run("/en/faq");
  assert.equal(r.statusCode, 401);
  assert.equal(r.headers["www-authenticate"].value, CHALLENGE);
  assert.equal(r.headers["cache-control"].value, "no-store");
});

test("wrong credential is refused", () => {
  const wrong = "Basic " + Buffer.from("techlatam:wrong").toString("base64");
  assert.equal(run("/", wrong).statusCode, 401);
  assert.equal(run("/", "").statusCode, 401);
});

test("right credential drops one trailing slash", () => {
  assert.equal(run("/en/faq/", CREDENTIAL).uri, "/en/faq");
});

test("right credential keeps the root", () => {
  assert.equal(run("/", CREDENTIAL).uri, "/");
});

test("the source never holds the credential itself", () => {
  assert.ok(!source.includes("test-only-credential"));
  assert.ok(!source.includes(CREDENTIAL));
});

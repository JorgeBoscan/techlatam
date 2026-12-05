// Runs the CloudFront Function's own source in a bare VM (no module system,
// as in CloudFront) and calls handler() the way CloudFront does.
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");

const ctx = vm.createContext({});
vm.runInContext(fs.readFileSync(path.join(__dirname, "trailing-slash.js"), "utf8"), ctx);

// CloudFront passes the query string separately from the uri.
const run = (uri, querystring = {}) => ctx.handler({ request: { uri, querystring, method: "GET" } }).uri;

const table = [
  ["root", "/", "/"],
  ["locale root, trailing slash", "/en/", "/en"],
  ["locale root, none", "/en", "/en"],
  ["spanish locale", "/es/", "/es"],
  ["nested page, trailing slash", "/en/countries/", "/en/countries"],
  ["nested page, none", "/en/faq", "/en/faq"],
  ["missing page, trailing slash", "/en/nope/", "/en/nope"],
  ["no extension", "/en/faq/pricing", "/en/faq/pricing"],
  ["file with extension", "/_next/static/x.js", "/_next/static/x.js"],
  ["file in a locale", "/en/faq/index.html", "/en/faq/index.html"],
  ["only one slash removed", "/en//", "/en/"],
];
for (const [name, uri, want] of table) {
  test(name, () => assert.equal(run(uri), want));
}

test("query string is left alone", () => {
  const build = () => ({ a: { value: "x/" }, b: { value: "1" } });
  const out = ctx.handler({ request: { uri: "/en/faq/", querystring: build() } }).querystring;
  assert.deepEqual(out, build());
});

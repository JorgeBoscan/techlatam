import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { countriesFile } from "./countries-source";
import type { CoverageFile } from "./coverage";
import { coverage } from "./coverage-source";
import { fetchLiveCountries, fetchLiveCoverage, resetLiveCountries } from "./live";

const answer = (body: BodyInit | null, status = 200): Response => new Response(body, { status });
const stub = (fn: () => Promise<Response>): ReturnType<typeof vi.fn> => {
  const spy = vi.fn(fn);
  vi.stubGlobal("fetch", spy);
  return spy;
};

beforeEach(resetLiveCountries);
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("fetchLiveCountries", () => {
  it("returns a valid document, from the same origin, once per page load", async () => {
    const spy = stub(() => Promise.resolve(answer(JSON.stringify(countriesFile()))));
    const [a, b] = await Promise.all([fetchLiveCountries(), fetchLiveCountries()]);
    expect(a?.generated).toBe(countriesFile().generated);
    expect(b).toBe(a);
    expect(spy).toHaveBeenCalledTimes(1);
    expect(spy.mock.calls[0]?.[0]).toBe("/v1/public/countries");
    expect(spy.mock.calls[0]?.[1]).toMatchObject({ credentials: "same-origin" });
  });

  it("gives up after 3 seconds", async () => {
    const abort = new AbortController();
    const timeout = vi.spyOn(AbortSignal, "timeout").mockReturnValue(abort.signal);
    stub(
      () =>
        new Promise<Response>((_resolve, reject) => {
          abort.signal.addEventListener("abort", () => {
            reject(new DOMException("timeout", "TimeoutError"));
          });
        }),
    );
    const result = fetchLiveCountries();
    abort.abort();
    expect(await result).toBeNull();
    expect(timeout).toHaveBeenCalledWith(3000);
  });

  it.each([
    ["a network error", () => Promise.reject(new TypeError("offline"))],
    ["a 404", () => Promise.resolve(answer("<html></html>", 404))],
    ["a 429", () => Promise.resolve(answer("{}", 429))],
    ["not JSON", () => Promise.resolve(answer("<html>page</html>"))],
    ["an invalid document", () => Promise.resolve(answer(JSON.stringify({ version: 1, generated: "yesterday" })))],
    [
      "a document without config",
      () => Promise.resolve(answer(JSON.stringify({ ...countriesFile(), config: undefined }))),
    ],
  ])("returns null for %s", async (_name, fn) => {
    stub(fn);
    expect(await fetchLiveCountries()).toBeNull();
  });
});

describe("fetchLiveCoverage", () => {
  // JSON drops `boardName`, a function: what is left is the coverage.v1 document itself.
  const file = JSON.parse(JSON.stringify(coverage())) as CoverageFile;

  it("returns a valid coverage document from its own same-origin path, once per page load, beside the countries call", async () => {
    const spy = stub(() => Promise.resolve(answer(JSON.stringify(file))));
    const [a, b] = await Promise.all([fetchLiveCoverage(), fetchLiveCoverage()]);
    expect(a?.generated).toBe(file.generated);
    expect(b).toBe(a);
    expect(spy).toHaveBeenCalledTimes(1);
    expect(spy.mock.calls[0]?.[0]).toBe("/v1/public/coverage");
    expect(spy.mock.calls[0]?.[1]).toMatchObject({ credentials: "same-origin" });
  });

  it.each([
    ["a 404", () => Promise.resolve(answer("nope", 404))],
    ["a 500", () => Promise.resolve(answer("{}", 500))],
    ["a network error", () => Promise.reject(new TypeError("network"))],
    ["a body that is not JSON", () => Promise.resolve(answer("<html>"))],
    ["a countries document", () => Promise.resolve(answer(JSON.stringify(countriesFile())))],
    ["an extra key", () => Promise.resolve(answer(JSON.stringify({ ...file, jobs: [] })))],
    ["a bad company", () => Promise.resolve(answer(JSON.stringify({ ...file, companies: [{ name: "" }] })))],
  ])("returns null for %s", async (_name, fn) => {
    stub(fn);
    expect(await fetchLiveCoverage()).toBeNull();
  });
});

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { countriesFile } from "./countries-source";
import { fetchLiveCountries, resetLiveCountries } from "./live";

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

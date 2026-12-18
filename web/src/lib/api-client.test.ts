// @vitest-environment node
//
// T031: the real `fetch` transport is never exercised in mock mode (R3's
// residual risk), so this test points it at a minimal `http` stub server
// instead — no mocking dependency, just Node's own `http` module. Runs in
// the default `npm test`, not behind a flag.
import http from "node:http";

import { afterAll, afterEach, beforeAll, describe, expect, it, vi } from "vitest";

import { apiClient, ApiError, createRealTransport, sentWithCurrentToken, setSessionToken } from "@/lib/api-client";

interface RecordedRequest {
  method: string | undefined;
  url: string | undefined;
  headers: http.IncomingHttpHeaders;
}

let server: http.Server;
let baseUrl: string;
let lastRequest: RecordedRequest | undefined;
let nextResponse: { status: number; body: string; contentType?: string } = { status: 200, body: "{}" };

beforeAll(async () => {
  server = http.createServer((req, res) => {
    lastRequest = { method: req.method, url: req.url, headers: req.headers };
    res.writeHead(nextResponse.status, { "Content-Type": nextResponse.contentType ?? "application/json" });
    res.end(nextResponse.body);
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const address = server.address();
  if (!address || typeof address === "string") throw new Error("expected a TCP address");
  baseUrl = `http://127.0.0.1:${String(address.port)}`;
});

afterAll(async () => {
  await new Promise<void>((resolve) =>
    server.close(() => {
      resolve();
    }),
  );
});

describe("the real fetch transport against a stub server (T031)", () => {
  it("attaches the bearer token to the Authorization header", async () => {
    nextResponse = { status: 200, body: JSON.stringify({ status: "ok" }) };
    const transport = createRealTransport({ baseUrl, getToken: () => "secret-session-token" });

    await transport.request("/healthz", "get");

    expect(lastRequest?.headers.authorization).toBe("Bearer secret-session-token");
  });

  it("joins the base URL correctly whether or not it ends with a trailing slash", async () => {
    nextResponse = { status: 200, body: JSON.stringify({ status: "ok" }) };

    const withoutSlash = createRealTransport({ baseUrl });
    await withoutSlash.request("/healthz", "get");
    expect(lastRequest?.url).toBe("/healthz");

    const withSlash = createRealTransport({ baseUrl: `${baseUrl}/` });
    await withSlash.request("/healthz", "get");
    expect(lastRequest?.url).toBe("/healthz");
  });

  it("parses a 200 JSON body as the contract's typed response", async () => {
    nextResponse = { status: 200, body: JSON.stringify({ status: "ok", version: "test" }) };
    const transport = createRealTransport({ baseUrl });

    const body = await transport.request("/healthz", "get");

    expect(body).toEqual({ status: "ok", version: "test" });
  });

  it("produces distinguishable errors for 401, 501 and 503", async () => {
    const transport = createRealTransport({ baseUrl });

    nextResponse = { status: 401, body: JSON.stringify({ error: { code: "unauthorized", message: "no" } }) };
    await expect(transport.request("/v1/me", "get")).rejects.toMatchObject({ status: 401, code: "unauthorized" });

    nextResponse = { status: 501, body: JSON.stringify({ error: { code: "not_implemented", message: "soon" } }) };
    await expect(transport.request("/v1/me", "get")).rejects.toMatchObject({ status: 501, code: "not_implemented" });

    nextResponse = { status: 503, body: JSON.stringify({ error: { code: "service_paused", message: "paused" } }) };
    await expect(transport.request("/healthz", "get")).rejects.toMatchObject({ status: 503, code: "service_paused" });

    try {
      nextResponse = { status: 401, body: JSON.stringify({ error: { code: "unauthorized", message: "no" } }) };
      await transport.request("/v1/me", "get");
      expect.unreachable("expected the request to throw");
    } catch (error) {
      expect(error).toBeInstanceOf(ApiError);
    }
  });

  it("does not throw an unhandled parse error on a non-JSON error body", async () => {
    nextResponse = { status: 502, body: "<html>Bad Gateway</html>", contentType: "text/html" };
    const transport = createRealTransport({ baseUrl });

    await expect(transport.request("/v1/me", "get")).rejects.toMatchObject({ status: 502 });
  });

  it("hands the export response back as a download rather than parsing it", async () => {
    const payload = JSON.stringify({ profile: {}, applications: [] });
    nextResponse = { status: 200, body: payload };
    const transport = createRealTransport({ baseUrl });

    const result = await transport.request("/v1/me/export", "get", { responseType: "blob" });

    expect(result).toBeInstanceOf(Blob);
    expect(await (result as Blob).text()).toBe(payload);
  });

  it("fails if the header wiring breaks (proof this test can actually catch a regression)", async () => {
    nextResponse = { status: 200, body: JSON.stringify({ status: "ok" }) };
    const transport = createRealTransport({ baseUrl, getToken: () => undefined });

    await transport.request("/healthz", "get");

    expect(lastRequest?.headers.authorization).toBeUndefined();
  });
});

describe("array query parameters (v0-33 FR-003)", () => {
  // The contract declares every array filter `style: form, explode: false`, so
  // the Go binder rejects a repeated key with 400. Goes through the real URL
  // builder (the mock transport never serializes, which hid this).
  it("sends an array as one comma-joined value, never a repeated key", async () => {
    nextResponse = { status: 200, body: "{}" };
    const transport = createRealTransport({ baseUrl });

    await transport.request("/v1/jobs", "get", {
      params: { query: { application_status: ["saved", "applied", "interview", "offer", "rejected", "discarded"] } },
    });

    const query = new URL(lastRequest?.url ?? "", baseUrl).searchParams;
    expect(query.getAll("application_status")).toEqual(["saved,applied,interview,offer,rejected,discarded"]);
  });

  it("joins a two-value Today facet and skips an empty array", async () => {
    nextResponse = { status: 200, body: "{}" };
    const transport = createRealTransport({ baseUrl });

    await transport.request("/v1/jobs", "get", {
      params: { query: { work_mode: ["remote", "hybrid"], seniority: [], limit: 20 } },
    });

    const query = new URL(lastRequest?.url ?? "", baseUrl).searchParams;
    expect(query.getAll("work_mode")).toEqual(["remote,hybrid"]);
    expect(query.has("seniority")).toBe(false);
    expect(query.get("limit")).toBe("20");
  });
});

describe("one automatic GET retry on 503 (v0-33 FR-002, NFR-002)", () => {
  const unavailable = (retryAfter?: string): Response =>
    new Response(JSON.stringify({ error: { code: "unavailable", message: "busy" } }), {
      status: 503,
      headers: retryAfter === undefined ? {} : { "Retry-After": retryAfter },
    });
  const ok = (): Response => new Response(JSON.stringify({ status: "ok" }), { status: 200 });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  function stubFetch(...responses: Response[]) {
    const fetchMock = vi.fn<() => Promise<Response>>();
    for (const response of responses) fetchMock.mockResolvedValueOnce(response);
    vi.stubGlobal("fetch", fetchMock);
    vi.useFakeTimers();
    return fetchMock;
  }

  it("retries a GET once after 500 ms when there is no Retry-After", async () => {
    const fetchMock = stubFetch(unavailable(), ok());
    const result = createRealTransport({ baseUrl }).request("/v1/me", "get");

    await vi.advanceTimersByTimeAsync(499);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    await expect(result).resolves.toEqual({ status: "ok" });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("waits the Retry-After seconds", async () => {
    const fetchMock = stubFetch(unavailable("1"), ok());
    const result = createRealTransport({ baseUrl }).request("/v1/me", "get");

    await vi.advanceTimersByTimeAsync(999);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    await expect(result).resolves.toEqual({ status: "ok" });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("caps the wait at 2000 ms", async () => {
    const fetchMock = stubFetch(unavailable("30"), ok());
    const result = createRealTransport({ baseUrl }).request("/v1/me", "get");

    await vi.advanceTimersByTimeAsync(1999);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    await expect(result).resolves.toEqual({ status: "ok" });
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("reads an HTTP-date Retry-After, capped, and falls back to 500 ms when unparsable", async () => {
    const fetchMock = stubFetch(unavailable(new Date(Date.now() + 90_000).toUTCString()), ok());
    const dated = createRealTransport({ baseUrl }).request("/v1/me", "get");
    await vi.advanceTimersByTimeAsync(1999);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);
    await expect(dated).resolves.toEqual({ status: "ok" });

    const second = stubFetch(unavailable("soon"), ok());
    const garbled = createRealTransport({ baseUrl }).request("/v1/me", "get");
    await vi.advanceTimersByTimeAsync(500);
    await expect(garbled).resolves.toEqual({ status: "ok" });
    expect(second).toHaveBeenCalledTimes(2);
  });

  it("surfaces the 503 after exactly two calls", async () => {
    const fetchMock = stubFetch(unavailable(), unavailable());
    const result = createRealTransport({ baseUrl }).request("/v1/me", "get");
    const settled = expect(result).rejects.toMatchObject({ status: 503 });

    await vi.advanceTimersByTimeAsync(5000);
    await settled;
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("never retries a PATCH or POST, nor a GET with another status", async () => {
    for (const method of ["patch", "post"] as const) {
      const fetchMock = stubFetch(unavailable(), ok());
      const result = createRealTransport({ baseUrl }).request("/v1/me", method);
      const settled = expect(result).rejects.toMatchObject({ status: 503 });
      await vi.advanceTimersByTimeAsync(5000);
      await settled;
      expect(fetchMock).toHaveBeenCalledTimes(1);
    }
    const fetchMock = stubFetch(
      new Response(JSON.stringify({ error: { code: "boom", message: "x" } }), { status: 500 }),
      ok(),
    );
    const result = createRealTransport({ baseUrl }).request("/v1/me", "get");
    const settled = expect(result).rejects.toMatchObject({ status: 500 });
    await vi.advanceTimersByTimeAsync(5000);
    await settled;
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("stops waiting when the caller aborts", async () => {
    const fetchMock = stubFetch(unavailable("2"), ok());
    const controller = new AbortController();
    const result = createRealTransport({ baseUrl }).request("/v1/me", "get", { signal: controller.signal });
    const settled = expect(result).rejects.toMatchObject({ name: "AbortError" });

    await vi.advanceTimersByTimeAsync(100);
    controller.abort();
    await settled;
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});

// v1-32 FR-005: a refusal says something about the session only when it was sent with the token still in use.
describe("sentWithCurrentToken", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  /** A 401 from the real client, which records the token generation it was sent with. */
  async function refused(): Promise<ApiError> {
    vi.stubEnv("NEXT_PUBLIC_API_MOCK", "0");
    vi.stubEnv("NEXT_PUBLIC_API_BASE_URL", baseUrl);
    nextResponse = { status: 401, body: JSON.stringify({ error: { code: "unauthorized", message: "no" } }) };
    const error = await apiClient.request("/v1/me", "get").then(
      () => undefined,
      (caught: unknown) => caught,
    );
    if (!(error instanceof ApiError)) throw new Error("expected the request to be refused");
    return error;
  }

  it("is true for an error with no record of its request", () => {
    expect(sentWithCurrentToken(new ApiError(401, "unauthorized", "no"))).toBe(true);
  });

  it("is true when the token has not changed since the request was sent", async () => {
    setSessionToken("token-one");
    expect(sentWithCurrentToken(await refused())).toBe(true);
  });

  it("is false once the token has changed since the request was sent (an older generation)", async () => {
    setSessionToken("token-two");
    const error = await refused();
    setSessionToken("token-three");
    expect(sentWithCurrentToken(error)).toBe(false);
  });
});

// @vitest-environment node
//
// T031: the real `fetch` transport is never exercised in mock mode (R3's
// residual risk), so this test points it at a minimal `http` stub server
// instead — no mocking dependency, just Node's own `http` module. Runs in
// the default `npm test`, not behind a flag.
import http from "node:http";

import { afterAll, beforeAll, describe, expect, it } from "vitest";

import { ApiError, createRealTransport } from "@/lib/api-client";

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

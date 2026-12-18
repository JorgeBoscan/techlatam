import { ApiError } from "@/lib/api-mock/errors";
import type { components, operations, paths } from "@/types/api";

// Types come from the contract (web/AGENTS.md): never hand-write an API
// type. This module exists so the generated types are imported by real,
// compiled code — FR-012's "the website and the contract cannot drift"
// is only true if the compiler actually checks a usage of them.

export type HealthResponse = operations["getHealth"]["responses"][200]["content"]["application/json"];

export type ErrorResponse = components["schemas"]["Error"];

/**
 * Fetches `/healthz` and returns it typed by the contract's health
 * response. A `satisfies` check below fails to compile if the contract's
 * shape changes incompatibly.
 */
export async function getHealth(baseUrl: string): Promise<HealthResponse> {
  const response = await fetch(new URL("/healthz", baseUrl));
  const body: unknown = await response.json();
  return body as HealthResponse;
}

// Contract round-trip proof: this literal must satisfy the generated
// response type. A breaking change to the `/healthz` schema in
// api/openapi.yaml turns this into a compile error after `make generate`.
export const exampleHealthResponse = {
  status: "ok",
  version: "0.1.0",
  commit: "7b86279",
} satisfies HealthResponse;

// ---------------------------------------------------------------------------
// WP06 — the transport seam (T026) and the query layer's data source.
//
// `apiClient` is the one place any screen reaches the API. Which transport
// backs it — the in-memory stand-in or real `fetch` against the v0-05 API —
// is chosen by `NEXT_PUBLIC_API_MOCK`, never by component code. Nothing
// outside this file and `api-mock/**` may import `fetch` or reach a
// transport directly (verified by grep in the WP06 handover note).
// ---------------------------------------------------------------------------

/** The HTTP methods the generated `paths` type can carry. */
export type HttpMethod = "get" | "put" | "post" | "patch" | "delete";

/** Only the methods a given path actually declares (not `never`). */
export type DefinedMethods<P extends keyof paths> = {
  [M in HttpMethod]: paths[P][M] extends never ? never : M;
}[HttpMethod];

type OperationOf<P extends keyof paths, M extends DefinedMethods<P>> = paths[P][M];

type ParamsOf<Op> = Op extends { parameters: infer Params } ? Params : Record<string, never>;

type RequestBodyOf<Op> = Op extends { requestBody: { content: { "application/json": infer Body } } }
  ? Body
  : // A multipart route (the CV upload) takes a `FormData`; the contract's per-field types describe the parts.
    Op extends { requestBody: { content: { "multipart/form-data": unknown } } }
    ? FormData
    : undefined;

type SuccessStatusOf<Responses> = Extract<keyof Responses, 200 | 201 | 202 | 204>;

type SuccessBodyOf<Op> = Op extends { responses: infer Responses }
  ? SuccessStatusOf<Responses> extends infer Status
    ? Status extends keyof Responses
      ? Responses[Status] extends { content: { "application/json": infer Body } }
        ? Body
        : undefined
      : never
    : never
  : never;

/** One request, typed from the generated `paths` for the given path/method. */
export interface ApiRequestInit<P extends keyof paths, M extends DefinedMethods<P>> {
  params?: ParamsOf<OperationOf<P, M>>;
  body?: RequestBodyOf<OperationOf<P, M>>;
  /**
   * `"json"` (default) parses the body as the contract's typed response.
   * `"blob"` hands the raw body back untouched — used for `/v1/me/export`,
   * which the website downloads without ever parsing (data-model.md,
   * "Contract-typed shapes the pages read" § Export).
   */
  responseType?: "json" | "blob";
  /** Cancels the request, and the wait before the one GET retry. */
  signal?: AbortSignal;
  /** Lets the request finish after the page is left (the screen-view beacon). */
  keepalive?: boolean;
}

/**
 * The transport seam. One method is enough: both the stand-in
 * (`api-mock/index.ts`) and the real `fetch` transport below implement it,
 * and both are checked against the same generated `paths` type, so neither
 * can drift from the contract without a compile error.
 */
export interface Transport {
  request<P extends keyof paths, M extends DefinedMethods<P>>(
    path: P,
    method: M,
    init?: ApiRequestInit<P, M>,
  ): Promise<SuccessBodyOf<OperationOf<P, M>>>;
}

// `ApiError` is re-exported from here so callers only ever import from
// `api-client.ts`; its definition lives in `api-mock/errors.ts` to keep
// the module graph a single direction (see that file's comment).
export { ApiError };

function joinUrl(baseUrl: string, path: string): string {
  const base = baseUrl.endsWith("/") ? baseUrl.slice(0, -1) : baseUrl;
  const suffix = path.startsWith("/") ? path : `/${path}`;
  return `${base}${suffix}`;
}

// Every path and query parameter the contract declares is one of these —
// never an object — so stringifying one is always safe (no
// `[object Object]`, no `no-base-to-string` lint risk).
type ScalarParam = string | number | boolean;
type PathParams = Record<string, ScalarParam>;
type QueryParams = Record<string, ScalarParam | ScalarParam[] | undefined>;

function substitutePathParams(path: string, pathParams: PathParams | undefined): string {
  if (!pathParams) return path;
  let result = path;
  for (const [key, value] of Object.entries(pathParams)) {
    result = result.replace(`{${key}}`, encodeURIComponent(String(value)));
  }
  return result;
}

function appendQueryParams(url: URL, query: QueryParams | undefined): void {
  if (!query) return;
  for (const [key, value] of Object.entries(query)) {
    if (value === undefined) continue;
    if (Array.isArray(value)) {
      // The contract declares every array filter `form, explode: false`: one
      // comma-joined value. Repeated keys are a 400 from the Go binder.
      if (value.length > 0) url.searchParams.set(key, value.map(String).join(","));
    } else {
      url.searchParams.set(key, String(value));
    }
  }
}

function buildUrl(baseUrl: string, path: string, params?: { path?: PathParams; query?: QueryParams }): string {
  const withPathParams = substitutePathParams(path, params?.path);
  const url = new URL(joinUrl(baseUrl, withPathParams));
  appendQueryParams(url, params?.query);
  return url.toString();
}

async function parseErrorBody(response: Response): Promise<ErrorResponse | undefined> {
  const text = await response.text();
  if (!text) return undefined;
  try {
    return JSON.parse(text) as ErrorResponse;
  } catch {
    // A non-JSON error body (e.g. an upstream proxy's HTML page) must not
    // throw an unhandled parse error — fall back to an undefined body and
    // let the caller use the HTTP status text instead (T031).
    return undefined;
  }
}

export interface RealTransportOptions {
  baseUrl: string;
  getToken?: () => string | undefined;
}

/**
 * The real transport: `fetch` against `NEXT_PUBLIC_API_BASE_URL`, with the
 * session's bearer token attached. Exported (rather than kept private) only
 * so T031 can point an instance at a stub server — `apiClient` below is
 * still the single production-facing export.
 */
function buildFetchInit(method: string, body: unknown, signal?: AbortSignal, keepalive?: boolean): RequestInit {
  const headers: Record<string, string> = {};
  const requestInit: RequestInit = {
    method: method.toUpperCase(),
    headers,
    ...(signal ? { signal } : {}),
    ...(keepalive ? { keepalive } : {}),
  };
  if (body instanceof FormData) {
    // No Content-Type: fetch sets multipart/form-data with the boundary itself.
    requestInit.body = body;
  } else if (body !== undefined) {
    headers["Content-Type"] = "application/json";
    requestInit.body = JSON.stringify(body);
  }
  return requestInit;
}

async function readSuccessResponse(response: Response, responseType: "json" | "blob" | undefined): Promise<unknown> {
  if (response.status === 204) return undefined;
  if (responseType === "blob") return response.blob();
  const text = await response.text();
  return text ? JSON.parse(text) : undefined;
}

async function throwForFailedResponse(response: Response): Promise<never> {
  const errorBody = await parseErrorBody(response);
  throw new ApiError(
    response.status,
    errorBody?.error.code ?? `http_${String(response.status)}`,
    errorBody?.error.message ?? response.statusText,
    errorBody,
  );
}

const RETRY_DEFAULT_MS = 500;
const RETRY_MAX_MS = 2000;

/** `Retry-After` as integer seconds or an HTTP date, in ms, capped; 500 ms when absent or unparsable. */
function retryDelayMs(response: Response): number {
  const header = response.headers.get("Retry-After")?.trim();
  if (!header) return RETRY_DEFAULT_MS;
  const seconds = /^\d+$/.test(header) ? Number(header) * 1000 : Date.parse(header) - Date.now();
  return Number.isNaN(seconds) ? RETRY_DEFAULT_MS : Math.min(Math.max(seconds, 0), RETRY_MAX_MS);
}

function wait(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(signal.reason as Error);
      return;
    }
    const onAbort = () => {
      clearTimeout(timer);
      reject(signal?.reason as Error);
    };
    const timer = setTimeout(() => {
      signal?.removeEventListener("abort", onAbort);
      resolve();
    }, ms);
    signal?.addEventListener("abort", onAbort, { once: true });
  });
}

/** One retry, for a throttled or briefly unavailable GET only; writes are never repeated. */
async function fetchWithGetRetry(url: string, init: RequestInit): Promise<Response> {
  const response = await fetch(url, init);
  if (response.status !== 503 || init.method !== "GET") return response;
  await wait(retryDelayMs(response), init.signal ?? undefined);
  return fetch(url, init);
}

export function createRealTransport(options: RealTransportOptions): Transport {
  return {
    async request(path, method, init) {
      const params = init?.params as { path?: PathParams; query?: QueryParams } | undefined;
      const url = buildUrl(options.baseUrl, path, params);
      const token = options.getToken?.();

      const requestInit = buildFetchInit(method, init?.body, init?.signal, init?.keepalive);
      if (token) {
        (requestInit.headers as Record<string, string>)["Authorization"] = `Bearer ${token}`;
      }

      const response = await fetchWithGetRetry(url, requestInit);
      if (!response.ok) await throwForFailedResponse(response);

      return (await readSuccessResponse(response, init?.responseType)) as never;
    },
  };
}

/**
 * `NEXT_PUBLIC_*` values are inlined by Next at build time (T026 edge
 * case), so this check genuinely runs against the build's actual flag —
 * not a value read at request time in the browser.
 */
export function isMockMode(): boolean {
  const flag = process.env.NEXT_PUBLIC_API_MOCK;
  if (flag === undefined || flag === "") {
    return process.env.NODE_ENV === "development";
  }
  return flag === "1" || flag === "true";
}

// --- C-011: the stand-in must not ship. -----------------------------------
// This module-level check runs wherever `api-client.ts` is imported, which
// today is `src/app/page.tsx` (`exampleHealthResponse`) and, from this WP
// onward, every query hook. Next's static export prerenders every page in
// Node during `next build`, so this throw happens during the build itself,
// not at runtime in the browser — verified by running
// `NEXT_PUBLIC_API_MOCK=1 npm run build` and observing the build fail.
//
// The one exception is the Playwright e2e build (`npm run build:e2e`,
// which is the only thing that sets `NEXT_PUBLIC_E2E_MOCK_BUILD`). That
// build is served by `e2e/checks/static-server.ts` to localhost and is
// never deployed: there is no v0-05 API for it to talk to and no session
// it could resolve, so without the stand-in every `(app)` page renders
// blank and the signed-in specs cannot test anything. What C-011 is
// actually protecting — that the *production* build excludes the
// stand-in — is enforced where it ships: `npm run build` leaves
// `NEXT_PUBLIC_E2E_MOCK_BUILD` unset (so this throw stands), the mock
// branches are statically dead in it, and `check:no-job-text` fails the
// build if a fixture reaches `out/` anyway. Widening this past the one
// explicitly-named flag would remove that protection.
if (process.env.NODE_ENV === "production" && isMockMode() && process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") {
  throw new Error(
    "NEXT_PUBLIC_API_MOCK must not be set for a production build (C-011): the stand-in API must never ship.",
  );
}

let realTransport: Transport | undefined;

function getRealTransport(): Transport {
  if (!realTransport) {
    const baseUrl = process.env.NEXT_PUBLIC_API_BASE_URL;
    if (!baseUrl) {
      // Fail loudly rather than silently requesting a relative path
      // (T026 edge case).
      throw new Error("NEXT_PUBLIC_API_BASE_URL is required when NEXT_PUBLIC_API_MOCK is not set.");
    }
    realTransport = createRealTransport({ baseUrl, getToken: () => sessionToken });
  }
  return realTransport;
}

let sessionToken: string | undefined;
/** Counts the times the session token changed. A request notes it when it starts; the token itself is never kept. */
let tokenGeneration = 0;

/** Sets the bearer token the real transport attaches to every request. */
export function setSessionToken(token: string | undefined): void {
  // eslint-disable-next-line security/detect-possible-timing-attacks -- change detection on the tab's own in-memory value, no secret is checked against input
  if (token !== sessionToken) tokenGeneration += 1;
  sessionToken = token;
}

/**
 * False when the token has changed since the request that failed with `error` was sent: a refusal then says nothing about
 * the token in use. True for an error with no record of its request (the stand-in, or one built elsewhere).
 */
export function sentWithCurrentToken(error: ApiError): boolean {
  return error.sent === undefined || error.sent.tokenGeneration === tokenGeneration;
}

/**
 * The one client every screen imports. Which transport it delegates to —
 * the stand-in or the real API — is resolved per call from
 * `NEXT_PUBLIC_API_MOCK`, so a mode switch never requires touching page or
 * component code (SC-009).
 */
export const apiClient: Transport = {
  request(path, method, init) {
    // The guard is this literal comparison, inline and not a call to
    // `isMockMode()`, because that is what makes the stand-in absent from
    // a production build rather than merely unused by it. `next.config.ts`
    // pins `NEXT_PUBLIC_API_MOCK` to a build-time literal, so here the
    // whole branch — and the `import()` inside it — is statically dead in
    // a production build and the bundler never pulls `api-mock/**` in,
    // lazily or otherwise. A top-level `import { mockTransport }` bundled
    // every fixture (including a deliberate `<script>` job title) into the
    // shipped chunks no matter what the flag said at runtime (C-011);
    // `scripts/check-no-job-text.ts` is the check that keeps it out.
    // It is read per call, not hoisted into a module-level constant: unit
    // tests set the env var in their first statement, which ESM import
    // hoisting runs *after* this module is evaluated.
    if (process.env.NEXT_PUBLIC_API_MOCK === "1") {
      return import("@/lib/api-mock").then(({ mockTransport }) => mockTransport.request(path, method, init));
    }
    // The transport reads the token synchronously, before its first await, so the generation read here is the one the
    // request carries.
    const generation = tokenGeneration;
    return getRealTransport()
      .request(path, method, init)
      .catch((error: unknown) => {
        if (error instanceof ApiError) error.sent = { method: method.toUpperCase(), tokenGeneration: generation };
        throw error;
      });
  },
};

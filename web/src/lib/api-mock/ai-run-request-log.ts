/** One request the stand-in received, as the e2e specs read it back. A file body is reduced to its name and size. */
export interface LoggedMockRequest {
  readonly path: string;
  readonly method: string;
  readonly params: unknown;
  readonly body: unknown;
}

declare global {
  interface Window {
    /** Every request the stand-in saw since the page loaded (e2e build only). */
    __tlMockRequests?: LoggedMockRequest[];
  }
}

function plain(body: unknown): unknown {
  if (!(body instanceof FormData)) return body ?? null;
  return [...body.entries()].map(([name, value]) =>
    value instanceof File ? { name, file: value.name, size: value.size } : { name, value },
  );
}

/**
 * Writes the request's path, method, params (path and query) and body to `window.__tlMockRequests`, so a spec can prove
 * what the browser did and did not send (the CV's contact details stay on the device, FR-010). Only in the e2e build:
 * a production build never loads the stand-in, and any other build records nothing.
 */
export function logMockRequest(
  path: string,
  method: string,
  init: { params?: unknown; body?: unknown } | undefined,
): void {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return;
  window.__tlMockRequests ??= [];
  window.__tlMockRequests.push({ path, method, params: init?.params ?? null, body: plain(init?.body) });
}

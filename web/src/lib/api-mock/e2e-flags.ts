/**
 * The e2e build's way to reach states a click cannot: `localStorage` keys a Playwright init script writes, read only in
 * the e2e build (`NEXT_PUBLIC_E2E_MOCK_BUILD`), like `tl.e2eRole` (role.ts); the real API is what decides these in
 * production. Blocked storage reads as "not set", the safe direction.
 */
export function e2eValue(key: string): string | null {
  if (process.env.NEXT_PUBLIC_E2E_MOCK_BUILD !== "1") return null;
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function isE2eFlag(key: string): boolean {
  return e2eValue(key) === "1";
}

/** `localStorage.tl.e2eSessionDelayMs = "1500"` (e2e build only): `GET /v1/me` answers that much later, a cold Lambda's wait. */
export function sessionDelayMs(path: string, method: string): number {
  if (path !== "/v1/me" || method.toLowerCase() !== "get") return 0;
  const ms = Number(e2eValue("tl.e2eSessionDelayMs"));
  return Number.isFinite(ms) && ms > 0 ? ms : 0;
}

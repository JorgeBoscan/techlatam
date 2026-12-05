import { vi } from "vitest";

/**
 * Stubs `window.matchMedia` for one test (`vitest.setup.ts` installs no global one on purpose): the phone layout when
 * `phone` is true, the desktop layout otherwise. Pair it with `vi.unstubAllGlobals()` in `afterEach`.
 */
export function stubViewport(phone: boolean): void {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: phone && query.includes("max-width"),
    media: query,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

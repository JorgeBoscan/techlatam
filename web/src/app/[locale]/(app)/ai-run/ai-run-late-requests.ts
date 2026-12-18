import { act } from "@testing-library/react";
import { expect } from "vitest";

/** How long a finished test is watched: the mock answers at once (latency 0), so a trailing request starts within it. */
const WATCH_MS = 25;

/**
 * Catches a request that starts after its test ended (v1-30). A run flow reads the CV and then starts the run; a test
 * that stops at the CV request leaves the start to fire later, inside the next test, where it changes the shared stand-in
 * API's state (the ranking it starts uses up the next test's monthly run), so a later test fails only sometimes. Call
 * `note` from the spied `apiClient.request` and `check` from `afterEach`, before the spy is restored. It only catches a
 * late request under CPU load: at rest the trailing request starts before the test ends, so it is seen as in time; under
 * load it starts after, and lands here (or in the next test). A pass at rest proves nothing about it.
 */
export function watchLateRequests(): {
  note: (path: string, method: string) => void;
  check: () => Promise<void>;
} {
  let over = false;
  const late: string[] = [];
  return {
    note: (path, method) => {
      // Only writes: a read changes nothing in the stand-in, so a read that comes late harms no other test.
      if (over && method !== "get") late.push(`${method.toUpperCase()} ${path}`);
    },
    check: async () => {
      over = true;
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, WATCH_MS));
      });
      expect(late, "requests that started after the test ended").toEqual([]);
    },
  };
}

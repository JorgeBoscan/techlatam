import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

// Testing Library's cleanup after every test, and nothing else here.
// Resist adding global mocks (e.g. matchMedia) — a global mock is how a
// test suite stops noticing real breakage. See T002's edge case note.
afterEach(() => {
  cleanup();
});

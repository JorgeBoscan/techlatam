import { cleanup, configure } from "@testing-library/react";
import { afterEach } from "vitest";

// Testing Library's cleanup after every test, and the one timing setting below. Nothing else here.
// Resist adding global mocks (e.g. matchMedia) — a global mock is how a
// test suite stops noticing real breakage. See T002's edge case note.

// findBy*/waitFor wait up to 4 s (the default is 1 s, vitest's own test limit is 5 s): the gate runs the Go race tests
// beside this suite, and a busy machine took longer than 1 s to show a state the code had already reached (v1-28).
configure({ asyncUtilTimeout: 4000 });

afterEach(() => {
  cleanup();
});

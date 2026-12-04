import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { afterEach, describe, expect, it, vi } from "vitest";

import { challengeFor, createState, createVerifier } from "./pkce";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("PKCE (RFC 7636)", () => {
  it("derives the appendix B challenge from the appendix B verifier", async () => {
    expect(await challengeFor("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk")).toBe(
      "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
    );
  });

  it("makes the challenge from the verifier, so it is never the verifier itself (method S256, not plain)", async () => {
    const verifier = createVerifier();
    expect(await challengeFor(verifier)).not.toBe(verifier);
  });

  it("builds the verifier from 64 random bytes and the state from 32, base64url without padding", () => {
    const sizes: number[] = [];
    vi.spyOn(crypto, "getRandomValues").mockImplementation(<T extends ArrayBufferView | null>(array: T): T => {
      const bytes = array as unknown as Uint8Array;
      sizes.push(bytes.length);
      bytes.fill(0xfb); // 0xfb bytes encode to "-" and "_" characters, so the URL-safe alphabet is exercised
      return array;
    });
    const verifier = createVerifier();
    const state = createState();
    expect(sizes).toStrictEqual([64, 32]);
    expect(verifier).toMatch(/^[A-Za-z0-9_-]{86}$/);
    expect(state).toMatch(/^[A-Za-z0-9_-]{43}$/);
    expect(verifier).toContain("_");
  });

  it("takes its randomness from crypto.getRandomValues and never from Math.random", () => {
    const random = vi.spyOn(Math, "random");
    const source = vi.spyOn(crypto, "getRandomValues");
    createVerifier();
    createState();
    expect(random).not.toHaveBeenCalled();
    expect(source).toHaveBeenCalledTimes(2);
  });
});

describe("sign-in code never uses Math.random", () => {
  const dirs = [import.meta.dirname, join(import.meta.dirname, "..", "..", "app", "(root)", "auth", "callback")];
  const sources = dirs.flatMap((dir) =>
    // eslint-disable-next-line security/detect-non-literal-fs-filename -- dir is one of the two fixed folders above.
    readdirSync(dir)
      .filter((name) => /\.tsx?$/.test(name) && !/\.test\.tsx?$/.test(name))
      // eslint-disable-next-line security/detect-non-literal-fs-filename -- name comes from listing the fixed folders above.
      .map((name) => ({ name, text: readFileSync(join(dir, name), "utf-8") })),
  );

  it("reads some source files (so the scan below is not vacuous)", () => {
    expect(sources.length).toBeGreaterThan(5);
  });

  it.each(sources.map((source) => [source.name, source.text]))("%s has no Math.random", (_name, text) => {
    expect(text).not.toContain("Math.random");
  });
});

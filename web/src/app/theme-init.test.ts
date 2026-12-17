import { readFileSync } from "node:fs";
import { join } from "node:path";
import { runInNewContext } from "node:vm";

import { afterEach, describe, expect, it, vi } from "vitest";

// public/theme-init.js is a plain script (strict CSP: no inline script), so it is run the way a browser runs it: its
// source evaluated once against the page's own window.
const SOURCE = readFileSync(join(process.cwd(), "public", "theme-init.js"), "utf8");

function run(): void {
  // eslint-disable-next-line sonarjs/code-eval -- the test runs our own public script, read from disk, in the jsdom window.
  runInNewContext(SOURCE, { window, document });
}

const root = document.documentElement;
const hint = (initial: unknown): string => JSON.stringify({ signedIn: true, initial, role: "user" });
const initialProperty = (): string => root.style.getPropertyValue("--tl-initial");

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
  window.sessionStorage.clear();
  root.removeAttribute("data-js");
  root.removeAttribute("data-session");
  root.removeAttribute("data-initial");
  root.removeAttribute("style");
  root.classList.remove("light", "dark");
});

// v1-27: a browser that holds a stored session marks <html> (data-session), and CSS then shows the signed-in header from
// the first paint. Only the token's presence is tested, never its value; the display hint is not a mark by itself, but
// its one-character initial is handed to CSS (--tl-initial) for the avatar.
describe("theme-init.js session mark", () => {
  it("no session keys: data-js is set, and neither data-session nor --tl-initial is", () => {
    run();
    expect(root.hasAttribute("data-js")).toBe(true);
    expect(root.hasAttribute("data-session")).toBe(false);
    expect(initialProperty()).toBe("");
  });

  it.each([
    [
      "the refresh token",
      () => {
        window.localStorage.setItem("techlatam.refresh_token", "x");
      },
    ],
    [
      "the legacy session token",
      () => {
        window.sessionStorage.setItem("techlatam.refresh_token", "x");
      },
    ],
  ])("%s present: data-session is set, and --tl-initial is not (no hint)", (_name, seed) => {
    seed();
    run();
    expect(root.getAttribute("data-session")).toBe("");
    expect(initialProperty()).toBe("");
  });

  it("the token and a hint: both are set, the initial as a quoted CSS string", () => {
    window.localStorage.setItem("techlatam.refresh_token", "x");
    window.localStorage.setItem("techlatam.session_hint", hint("Ñ"));
    run();
    expect(root.getAttribute("data-session")).toBe("");
    expect(initialProperty()).toBe('"Ñ"');
    expect(root.hasAttribute("data-initial")).toBe(true); // CSS hides the neutral avatar's icon on it
  });

  it("a hint without a token (signed out elsewhere): nothing is set", () => {
    window.localStorage.setItem("techlatam.session_hint", hint("A"));
    run();
    expect(root.hasAttribute("data-session")).toBe(false);
    expect(initialProperty()).toBe("");
  });

  it("a hint whose initial is one character in two UTF-16 units is used", () => {
    window.localStorage.setItem("techlatam.refresh_token", "x");
    window.localStorage.setItem("techlatam.session_hint", hint("𝐀"));
    run();
    expect(initialProperty()).toBe('"𝐀"');
  });

  it.each([
    ["a quote", '"'],
    ["a backslash", "\\"],
    ["a string of two letters", "AB"],
    ["a long string", "ABCDEFG"],
    ["a closing brace and a rule", '"}body{display:none'],
    ["a space", " "],
    ["a control character", "\n"],
    ["a lone surrogate", "\ud835"],
    ["empty", ""],
    ["a number", 7],
  ])("a bad initial (%s): the mark is set and --tl-initial is not", (_name, initial) => {
    window.localStorage.setItem("techlatam.refresh_token", "x");
    window.localStorage.setItem("techlatam.session_hint", hint(initial));
    run();
    expect(root.hasAttribute("data-session")).toBe(true);
    expect(initialProperty()).toBe("");
    expect(root.hasAttribute("data-initial")).toBe(false);
  });

  it("a hint that is not JSON, or not a signed-in hint, sets nothing but the mark", () => {
    window.localStorage.setItem("techlatam.refresh_token", "x");
    window.localStorage.setItem("techlatam.session_hint", "not json");
    run();
    expect(root.hasAttribute("data-session")).toBe(true);
    expect(initialProperty()).toBe("");
    window.localStorage.setItem("techlatam.session_hint", JSON.stringify({ signedIn: false, initial: "A" }));
    run();
    expect(initialProperty()).toBe("");
  });

  it("the token's value is never read into the page", () => {
    window.localStorage.setItem("techlatam.refresh_token", "secret-token-value");
    run();
    expect(root.outerHTML).not.toContain("secret-token-value");
    expect(initialProperty()).not.toContain("secret");
  });

  it("the stored theme is still applied", () => {
    window.localStorage.setItem("tl.theme", "dark");
    run();
    expect(root.classList.contains("dark")).toBe(true);
  });

  it("storage that throws: nothing is set, and data-js still is", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    run();
    expect(root.hasAttribute("data-js")).toBe(true);
    expect(root.hasAttribute("data-session")).toBe(false);
    expect(initialProperty()).toBe("");
  });
});

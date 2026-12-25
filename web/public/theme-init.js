// Pre-paint theme script (ARCHITECTURE §12). CSP decision (WP04): the
// project's strict Content Security Policy forbids inline scripts
// (§12/web/AGENTS.md: "no third-party scripts" + a strict CSP), and no
// hash/nonce admission mechanism exists for one yet — the real
// `Content-Security-Policy` header is set at the AWS edge (CloudFront
// Function / response-headers policy), not locally. Rather than ask the
// AWS lane to admit an inline-script hash that could silently go stale
// on every edit, this script is served as an ordinary same-origin file
// and loaded with `<script src="/theme-init.js">`, which only needs
// `script-src 'self'` — already implied by a strict CSP with no
// third-party scripts. If a future CSP revision forbids `'self'`
// scripts too, this file's hash would need admitting instead.
//
// Deliberately tiny, synchronous and dependency-free: it must run
// before first paint. It only ever applies an EXPLICIT stored choice —
// "system" (the default) needs no class at all, because colors.css's
// `@media (prefers-color-scheme: dark)` block already renders the
// right theme with zero JavaScript, which is also what keeps this
// script's job small and keeps NFR-010's no-JS case trivially correct.
//
// It also marks a browser that holds a stored session (`data-session` on <html>, v1-27) and hands the display hint's
// initials to CSS; see the comments at those lines.
(function () {
  // The avatar's letters for the first paint: the display hint's `initials` (one or two characters; a hint written
  // before v1-70 holds `initial`, read the same), as the CSS variable `--tl-initial` (a quoted string the avatar draws
  // with `::before`, globals.css). Set through the CSSOM, which the strict CSP allows (there is no style attribute in
  // the markup), and only for one or two visible characters, each with no quote, backslash, control or space, so
  // nothing else can reach the stylesheet. A hint that does not parse sets nothing. Same rule as session-hint.ts.
  function isOneChar(v) {
    if (typeof v !== "string" || !/^(?:[^\ud800-\udfff]|[\ud800-\udbff][\udc00-\udfff])$/.test(v)) return false;
    var c = v.charCodeAt(0);
    // Not a control character, space, quote or backslash (nor any other blank character).
    return c > 0x20 && c !== 0x22 && c !== 0x5c && c !== 0x7f && !(c >= 0x80 && c <= 0xa0) && !/\s/.test(v);
  }
  function isInitials(v) {
    if (typeof v !== "string") return false;
    var chars = v.match(/[\ud800-\udbff][\udc00-\udfff]|[^]/g) ?? [];
    return chars.length >= 1 && chars.length <= 2 && chars.every(isOneChar);
  }
  function setInitial(raw) {
    try {
      var parsed = /** @type {unknown} */ (JSON.parse(String(raw)));
      if (typeof parsed !== "object" || parsed === null) return;
      var hint = /** @type {{signedIn?: unknown, initials?: unknown, initial?: unknown}} */ (parsed);
      var initials = "initials" in hint ? hint.initials : hint.initial;
      if (hint.signedIn === true && isInitials(initials)) {
        document.documentElement.style.setProperty("--tl-initial", '"' + String(initials) + '"');
        // Hides the neutral avatar's profile icon (globals.css): the letter takes its place.
        document.documentElement.setAttribute("data-initial", "");
      }
    } catch {
      // No hint, or not JSON: the avatar stays neutral.
    }
  }
  // Marks the page as running JavaScript, so CSS can hide what only works with it (the language button in the bar:
  // globals.css, `html:not([data-js])`). Outside the try on purpose: it must be set even when storage is blocked.
  document.documentElement.setAttribute("data-js", "");
  try {
    var stored = window.localStorage.getItem("tl.theme");
    if (stored === "light" || stored === "dark") {
      document.documentElement.classList.add(stored);
    }
    // A browser that holds a stored session (the refresh token, in localStorage or the legacy sessionStorage copy) is
    // marked, so CSS shows the signed-in header from the first paint (globals.css, `.tl-when-in` / `.tl-when-out`,
    // v1-27). Presence only: the token's value is never used. A display hint alone does not mark the page.
    if (
      window.localStorage.getItem("techlatam.refresh_token") !== null ||
      window.sessionStorage.getItem("techlatam.refresh_token") !== null
    ) {
      document.documentElement.setAttribute("data-session", "");
      setInitial(window.localStorage.getItem("techlatam.session_hint"));
    }
  } catch {
    // localStorage unavailable (private browsing, disabled storage):
    // fall through to the system default via the CSS media query.
  }
})();

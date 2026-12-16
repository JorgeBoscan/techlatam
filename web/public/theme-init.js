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
(function () {
  // Marks the page as running JavaScript, so CSS can hide what only works with it (the language button in the bar:
  // globals.css, `html:not([data-js])`). Outside the try on purpose: it must be set even when storage is blocked.
  document.documentElement.setAttribute("data-js", "");
  try {
    var stored = window.localStorage.getItem("tl.theme");
    if (stored === "light" || stored === "dark") {
      document.documentElement.classList.add(stored);
    }
  } catch {
    // localStorage unavailable (private browsing, disabled storage):
    // fall through to the system default via the CSS media query.
  }
})();

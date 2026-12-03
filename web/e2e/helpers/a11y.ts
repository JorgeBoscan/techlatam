import type { Page } from "@playwright/test";
import { expect } from "@playwright/test";

export interface A11yViolation {
  rule: string;
  impact: "serious" | "moderate";
  selector: string;
  message: string;
}

// Each check below is passed directly to `page.evaluate`, which ships
// only the function's own source to the browser (no outer closures) — so
// each one is self-contained rather than calling a shared describe()
// helper, and each stays small enough on its own to need no further
// splitting.

function checkHtmlLang(): A11yViolation[] {
  if (document.documentElement.getAttribute("lang")) return [];
  return [{ rule: "html-has-lang", impact: "serious", selector: "html", message: "<html> has no lang (WCAG 3.1.1)." }];
}

function checkImageAlt(): A11yViolation[] {
  const found: A11yViolation[] = [];
  for (const el of document.querySelectorAll("img")) {
    if (el.hasAttribute("alt")) continue;
    const id = el.id ? `#${el.id}` : "";
    found.push({
      rule: "image-alt",
      impact: "serious",
      selector: `img${id}`,
      message: "<img> has no alt attribute (WCAG 1.1.1).",
    });
  }
  return found;
}

function checkInteractiveName(): A11yViolation[] {
  // Nested, not module-scope: page.evaluate ships only this function's own
  // source to the browser (see the file-level comment above), so a helper
  // it calls must live inside it (as checkFormLabels's hasAccessibleLabel
  // already does below).
  //
  // True when el is named by something other than its own text/aria
  // attributes: a descendant `img[alt]` with a non-empty alt (the sign-in
  // Google mark, which axe-core accepts), a descendant `svg > title` with
  // text (an icon-only button), or the element's own `title` attribute.
  // Without this, every icon-only control this mission ships would
  // false-fail here.
  const hasDescendantAccessibleName = (el: Element): boolean => {
    if (el.getAttribute("title")?.trim()) return true;
    for (const img of el.querySelectorAll("img[alt]")) {
      if (img.getAttribute("alt")?.trim()) return true;
    }
    // svgTitle.textContent is non-nullable, same DOM lib version as el.textContent below.
    for (const svgTitle of el.querySelectorAll("svg > title")) {
      if (svgTitle.textContent.trim()) return true;
    }
    return false;
  };

  const found: A11yViolation[] = [];
  for (const el of document.querySelectorAll('button, a, [role="button"]')) {
    // el.textContent is typed non-nullable here by this project's DOM lib version.
    const name = el.textContent.trim();
    const hasAria = el.hasAttribute("aria-label") || el.hasAttribute("aria-labelledby");
    if (name !== "" || hasAria || hasDescendantAccessibleName(el)) continue;
    const id = el.id ? `#${el.id}` : "";
    found.push({
      rule: "button-name",
      impact: "serious",
      selector: `${el.tagName.toLowerCase()}${id}`,
      message: "interactive element has no accessible name (WCAG 4.1.2).",
    });
  }
  return found;
}

function checkFormLabels(): A11yViolation[] {
  // Nested, not module-scope: page.evaluate ships only this function's own
  // source to the browser (see the file-level comment above), so a helper
  // it calls must live inside it.
  const hasAccessibleLabel = (el: Element): boolean => {
    if (el.hasAttribute("aria-label") || el.hasAttribute("aria-labelledby")) return true;
    if (el.id !== "" && document.querySelector(`label[for="${CSS.escape(el.id)}"]`) !== null) return true;
    return el.closest("label") !== null;
  };

  const excludedTypes = new Set(["hidden", "submit", "button"]);
  const found: A11yViolation[] = [];
  for (const el of document.querySelectorAll("input, select, textarea")) {
    const type = el.getAttribute("type");
    if (type !== null && excludedTypes.has(type)) continue;
    if (hasAccessibleLabel(el)) continue;
    const id = el.id ? `#${el.id}` : "";
    found.push({
      rule: "label-control",
      impact: "serious",
      selector: `${el.tagName.toLowerCase()}${id}`,
      message: "form control has no associated label (WCAG 1.3.1, 4.1.2).",
    });
  }
  return found;
}

function checkDuplicateIds(): A11yViolation[] {
  const found: A11yViolation[] = [];
  const seen = new Set<string>();
  for (const el of document.querySelectorAll("[id]")) {
    if (seen.has(el.id)) {
      found.push({
        rule: "duplicate-id",
        impact: "moderate",
        selector: `${el.tagName.toLowerCase()}#${el.id}`,
        message: `id "${el.id}" is used by more than one element (WCAG 4.1.1).`,
      });
    }
    seen.add(el.id);
  }
  return found;
}

const CHECKS = [checkHtmlLang, checkImageAlt, checkInteractiveName, checkFormLabels, checkDuplicateIds];

/**
 * A small, dependency-free structural rule set (five checks) run in-page
 * via Playwright's own `page.evaluate` — no axe-core or similar: WP01 owns
 * the dependency list, so this stops short of adding one rather than
 * installing it.
 *
 * This is a smoke check, NOT a WCAG AA audit. It does not check colour
 * contrast and it does not check keyboard operability — the two things
 * NFR-004 names — because neither is a structural DOM check. It only
 * catches: missing accessible names, unlabelled form controls, missing
 * document language, duplicate ids, and missing image alt text.
 *
 * The axe-backed audit in this mission is Lighthouse's accessibility
 * category, asserted in `web/lighthouserc.json` at >= 0.95; that currently
 * runs against one URL (`/index.html`) with nothing tying the URL list to
 * `web/e2e/routes.ts` as routes are added — see the handover note at
 * `kitty-specs/trilingual-website-01M8P6HG/tasks/WP02-browser-gates-and-ci/handover.md`.
 * WP19 owns the real accessibility sweep. Do not read a passing call to
 * this function as "this page is WCAG AA clean".
 */
export async function expectNoAccessibilityViolations(page: Page): Promise<void> {
  const results = await Promise.all(CHECKS.map((check) => page.evaluate(check)));
  const violations = results.flat();

  expect(
    violations,
    `found ${String(violations.length)} accessibility violation(s): ${violations
      .map((v) => `[${v.rule}/${v.impact}] ${v.selector}: ${v.message}`)
      .join("; ")}`,
  ).toEqual([]);
}

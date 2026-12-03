// One import path for every later WP's spec (T007) — do not import from
// ./layout, ./touch or ./a11y directly; add new shared assertions here too.
export type { A11yViolation } from "./a11y";
export { expectNoAccessibilityViolations } from "./a11y";
export { expectNoHorizontalPageScroll } from "./layout";
export { expectTouchTargets } from "./touch";

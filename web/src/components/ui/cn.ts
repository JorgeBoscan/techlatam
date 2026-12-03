/**
 * Joins class names, skipping falsy values. A one-line stand-in for the
 * `clsx`/`classnames` packages: WP01 did not install either, and nothing
 * here needs more than string concatenation.
 *
 * Real ceiling: this joins, it does not merge like `tailwind-merge`. Two
 * classes targeting the same property (e.g. a caller's `className="bg-panel"`
 * against this component's own `bg-surface`) both end up in the attribute,
 * and whichever Tailwind generated later in its own output wins — that is
 * generation order, not call-site order, so it is not something a caller
 * can predict or control. Prefer explicit variant props over `className`
 * colour/background overrides in callers; reach for `tailwind-merge` only
 * if that stops being enough.
 */
export function cn(...parts: (string | false | null | undefined)[]): string {
  return parts.filter((part): part is string => Boolean(part)).join(" ");
}

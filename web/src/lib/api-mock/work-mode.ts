// A leaf module (no imports) so fixtures and rules can both use it without an import cycle.

const CANONICAL_WORK_MODES = ["remote", "hybrid", "onsite"];

/**
 * The server's `profile.CanonicalWorkMode` (FR-021): lowercase, ignoring spaces, hyphens and underscores (only those three, not other whitespace), so "on_site",
 * "On-site" and "ON SITE" are "onsite" (and likewise remote and hybrid). Any other value is only trimmed and lowercased.
 */
export function canonicalWorkMode(value: string): string {
  const lowered = value.trim().toLowerCase();
  const compact = lowered.replace(/[ _-]/g, "");
  return CANONICAL_WORK_MODES.includes(compact) ? compact : lowered;
}

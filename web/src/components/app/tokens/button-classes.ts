/**
 * The three button looks this surface needs, in one place so the Connect
 * page and the three dialogs cannot drift apart. There is no shared
 * `Button` primitive in `components/ui/` yet (WP05 built dialog, tabs,
 * field and input, not a button), and inventing one here would be a
 * primitive no other work package agreed to — these are class strings,
 * not an abstraction.
 *
 * Contrast, measured against the real values in `colors.css` for both
 * themes (WCAG AA needs 4.5:1 for this text size; see that file for the
 * literal values — none are repeated here, per web/AGENTS.md):
 *   - `text-inverse-text` on `bg-accent`: 4.98:1 in both themes
 *     (`--color-accent` is identical in light and dark).
 *   - `text-text` on `bg-surface`: 18.11:1 light, 15.20:1 dark.
 *   - `text-danger` on `bg-surface`: 6.57:1 light, 6.01:1 dark.
 * The destructive action is deliberately a bordered button rather than a
 * filled one: `--color-danger` goes much lighter in dark mode, so a
 * filled danger button would need a text colour that is only legible in
 * one theme — the 3.45:1 failure another package shipped.
 */
const BASE = "inline-flex min-h-11 items-center justify-center rounded-[10px] px-4 text-sm font-semibold";

/** Disabled styling is on every button: each one guards a request that must not be sent twice. */
const DISABLED = "disabled:cursor-not-allowed disabled:opacity-60";

export const PRIMARY_BUTTON = `${BASE} ${DISABLED} bg-accent text-inverse-text`;

export const SECONDARY_BUTTON = `${BASE} ${DISABLED} border border-border bg-surface text-text`;

export const DANGER_BUTTON = `${BASE} ${DISABLED} border border-danger bg-surface text-danger`;

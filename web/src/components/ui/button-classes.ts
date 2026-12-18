/**
 * The design system's button looks, as class strings in one place so the
 * Connect page, the Settings data rights and the dialogs cannot drift apart
 * (there is no `Button` component, and these are strings, not an abstraction).
 * Two sizes, both from the designs:
 * - PAGE buttons (ConnectAI.dc.html "Setup steps", "Create a token", "Revoke"):
 *   radius 8, padding 9/14, 14 px / 600. Drawn at 40 px, built at 44 (every
 *   button is at least 44 px, maintainer 2026-12-04).
 * - DIALOG buttons (TokenCreate/TokenShown/TokenRevoke/SetupSteps.dc.html
 *   footers): radius 12, padding 13/20, 15 px / 600, 48 px high, as drawn.
 *
 * A request in flight uses `aria-disabled`, never `disabled`: a disabled button
 * cannot hold focus, so a keyboard user would lose their place the moment they
 * pressed it. The handlers ignore the click while pending.
 *
 * Contrast (colors.css): `text-on-accent` on `bg-accent` 5.48:1 in both
 * themes; `text-text` on `bg-surface` 18.11:1 light, 15.20:1 dark; `text-bg`
 * on `bg-danger` 6.30:1 light, 6.79:1 dark (the design's own pairing).
 */
const COMMON =
  "inline-flex cursor-pointer items-center justify-center gap-2 whitespace-nowrap font-semibold focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent-text";

const PENDING = "aria-disabled:cursor-not-allowed aria-disabled:opacity-60";

const PAGE = `${COMMON} ${PENDING} min-h-11 rounded-lg border px-3.5 py-[9px] text-[14px]`;

const DIALOG = `${COMMON} ${PENDING} min-h-12 box-border rounded-xl border px-5 py-[13px] text-[15px]`;

const PRIMARY = "border-accent bg-accent text-on-accent";

const SECONDARY = "border-border bg-surface text-text";

export const PAGE_PRIMARY_BUTTON = `${PAGE} ${PRIMARY}`;

export const PAGE_SECONDARY_BUTTON = `${PAGE} ${SECONDARY}`;

export const DIALOG_PRIMARY_BUTTON = `${DIALOG} ${PRIMARY}`;

export const DIALOG_SECONDARY_BUTTON = `${DIALOG} ${SECONDARY}`;

export const DIALOG_DANGER_BUTTON = `${DIALOG} border-danger bg-danger text-bg`;

/**
 * The filled danger button that opens a destructive dialog (Privacy.dc.html "Delete my account": `danger` fill, `bg` text,
 * radius 8, padding 8 / 14, 13 px / 600). The drawn height is 36 px; it is 44 here (the touch-target rule), everything
 * else as drawn. `text-bg` on `bg-danger` is 6.30:1 light, 6.79:1 dark.
 */
export const PAGE_DANGER_BUTTON = `${COMMON} ${PENDING} min-h-11 rounded-lg border border-danger bg-danger px-3.5 py-2 text-[13px] text-bg`;

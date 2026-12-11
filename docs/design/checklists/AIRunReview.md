# AI run: service review card

Source: `docs/design/pages/AIRun.dc.html` lines 50-55 (the unsent card), read as source. Built under the vote card of `/en/ai-run` (`web/src/app/[locale]/(app)/ai-run/ai-run-review.tsx`, mounted by `ai-run-results.tsx`). Evidence: `web/e2e/design/out/ai-run-review/<state>-<width>[-dark].png`. Reference image: `docs/design/screenshots/*/AIRun.png`. Interactions: `web/e2e/specs/ai-run-review.spec.ts`. The `sent` and `locked` states have no render (maintainer-approved 2026-12-10): the same card with the values filled in; they are checked against the same measurements.

Accessible name: the render's card is `<section aria-label="Rate TechLatam">`; the built card names itself with `aria-labelledby` pointing at its visible title ("How is techlatam working for you?", lowercase brand, maintainer 2026-12-06), so the name is the heading a person sees and it follows the translation. Maintainer-noted deviation, same landmark and behaviour. Interactions (design run): `web/e2e/design/interactions/ai-run-review.spec.ts`.

## Layout

| # | Item | Source | 390 | 1440 | Result |
|---|------|--------|-----|------|--------|
| 1 | Card: `section`, 1px `accent` border, radius 18, padding 20, 12 px gap between children, no fill | AIRun:50 | `offer-390` | `offer-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 2 | Title "How is techlatam working for you?": Space Grotesk 700, 18 px, line 1.2, -0.01em; "Not now" on the same row, right, wraps under on a phone | AIRun:51 | `offer-390` | `offer-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 3 | "Not now": no border, no fill, `muted` text, 32 px high | AIRun:51 | `offer-390` | `offer-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 4 | Fieldset: legend "Your rating" 13 px / 600; five radios 20 px with labels "1 star" to "5 stars" (14 px, 10 px right margin), wrapping, 4 px gap | AIRun:52 | `offer-390` | `offer-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 5 | Comment label "Comment (optional, up to 500 characters)" 13 px / 600; textarea 3 rows, 1px `line` border, radius 8, padding 10, 14 px | AIRun:53 | `offer-390` | `offer-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 6 | "Send review": accent fill, `on-accent` text, radius 8, padding 9/14, 14 px / 600 (built 44 px high, the render's 40: touch targets, maintainer 2026-12-04) | AIRun:54 | `offer-390` | `offer-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 7 | Note "Only the techlatam team sees reviews. You can change yours this month.": 12 px, `muted`, line 1.6 | AIRun:54 | `offer-390` | `offer-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 8 | Dark: border `accent`, text and `muted` from the dark tokens, textarea on `surface` | AIRun renderVals | `offer-390-dark` | `offer-1440-dark` | pass. Unchecked radios keep the browser's own light fill in dark, as the render's `accent-color` radios do |

## States and interactions

| # | Item | Source | Result |
|---|------|--------|--------|
| 9 | `sent`: same card, the stars and the comment filled in, "Not now" gone, button "Update review", the note "Sent. You can change it this month." above the privacy note | no render (approved) | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 10 | `locked`: stars and comment read-only (radio group `aria-readonly`, radios not `disabled` so the chosen star keeps its accent fill; textarea read-only), no button, no "Not now", the locked note instead of the privacy note | no render (approved) | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 11 | Never shown to an admin, and not after "Not now" or when the request fails | spec FR-004 | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 12 | Keyboard: the radios are one native group (arrow keys move the star), Send is a button, a missing star is told in an alert; the counter appears from 450 characters | spec | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 13 | A failure is an inline alert under the button, never a dialog; the page and the vote stay usable | WP02 | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |

# TokenRevoke (revoke-a-token dialog)

Source: `docs/design/pages/TokenRevoke.dc.html`. Built route: `/en/connect`, dialog opened with the "Revoke" button of the last row ("CI pipeline"). Evidence: `web/e2e/design/out/token-revoke/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/TokenRevoke.png`. The design draws the dialog on its own page, so `fitDialog` frames the capture the same way.

Evidence names: `o390` = `open-390.png`, `o1440` = `open-1440.png`, `oDark` = `open-1440-dark.png`, `o390D` = `open-390-dark.png`. Behaviour comes from `web/e2e/design/interactions/token-revoke.spec.ts`.

`closed (WP15): the site line height is now `normal`, re-measured by the design suite`: site line height 1.5 versus the design's `normal`.

## Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1 | No header or footer is drawn | `.tl-dlg-wrap` | n/a | n/a | n/a | pass |

## Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 2 | Scrim, dialog 72 px from the top, centred, 24 px side padding | `.tl-dlg-wrap` | o390 | o1440 | oDark | pass |
| 3 | Dialog: `surface`, 1 px `line`, radius 18, shadow, max-width 480, padding 28, gap 18 | `.tl-dlg` | o390 | o1440 | oDark | pass (480 wide, padding 28, radius 18 measured) |
| 4 | Phone: full screen, no border, radius or shadow, padding 16; panel again from 641 px | `@media (max-width:640px)` | o390 | o1440 | o390D | pass (switch pinned) |
| 5 | Header: title left, 44 px close right | first child | o390 | o1440 | oDark | pass |
| 6 | Footer buttons right-aligned, wrap, gap 12 | last child | o390 | o1440 | oDark | pass |

## Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 7 | Title "Revoke this token?": Space Grotesk 24 px, tracking -0.01em | `h2#dlg-title` | o390 | o1440 | oDark | pass |
| 8 | Name line: 15 px, line height 1.6, `ink`; the token name in bold, then " · created [date] · last used [time]" | first `p` | o390 | o1440 | oDark | pass (a never-used token reads "last used never": `revoke.metaNever`) |
| 9 | Consequence: 15 px, line height 1.6, `muted` | second `p` | o390 | o1440 | oDark | pass |
| 10 | Footer buttons 15 px / 600 | footer | o390 | o1440 | oDark | pass |

## Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 11 | Close button 44 x 44, `line`, radius 10 | `button[aria-label=Close]` | o390 | o1440 | oDark | pass |
| 12 | Cancel: `surface`, 1 px `line`, radius 12, padding 13/20, min-height 48 | `a` Cancel | o390 | o1440 | oDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (50.5 px high, drawn 48) |
| 13 | "Revoke token": `danger` fill and border, `bg` text, radius 12, padding 13/20 | `button` | o390 | o1440 | oDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (50.5 px high; colours pass, contrast 6.30:1 light, 6.79:1 dark) |

## Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 14 | `scrim`, `surface`, `line`, `ink`, `muted`, `danger`, `bg` | `{{...}}` | o390 | o1440 | oDark | pass |
| 15 | Token the design needs and `colors.css` lacks | n/a | n/a | n/a | n/a | pass (`--color-scrim` added) |
| 16 | AA contrast and no accessibility violations in both themes | n/a | o390 | o1440 | oDark | pass (axe in `token-revoke.spec.ts`) |

## States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 17 | One drawn state: the confirmation | the page | o390 | o1440 | oDark | pass |
| 18 | Request in flight: confirm is `aria-disabled` and reads "Revoking...", keeps focus, revokes once | not drawn | n/a | n/a | n/a | pass (real browser, paused clock) |
| 19 | Request failed: an alert in the dialog, the token is still listed | not drawn | n/a | n/a | n/a | pass (unit test; `danger` text) |

## Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 20 | Cancel, the X and Escape revoke nothing and return the focus to that row's Revoke button | `a href=ConnectAI#tokens` | n/a | n/a | n/a | pass (`toBeFocused`) |
| 21 | "Revoke token" removes exactly that row, closes, and moves the focus to the "Your tokens" heading (the row's button is gone) | `button` | n/a | n/a | n/a | pass |
| 22 | Focus stays inside: Tab and Shift+Tab wrap | modal | n/a | n/a | n/a | pass |
| 23 | The Revoke trigger is named by its text (label-in-name) | a11y | n/a | n/a | n/a | pass |

## Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 24 | None declared | n/a | n/a | n/a | n/a | pass |

## Allowed differences

- **A1: buttons** measure 50.5 px until WP15 (items 12, 13).
- **A2: placeholders.** "Claude Desktop (laptop)", "[date]" and "[time]" are the mock data's token name and dates.
- **A3: confirm text** shows "Revoking..." while the request runs (not drawn).

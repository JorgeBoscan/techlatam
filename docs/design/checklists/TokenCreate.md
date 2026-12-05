# TokenCreate (create-a-token dialog)

Source: `docs/design/pages/TokenCreate.dc.html`. Built route: `/en/connect`, dialog opened with "Create a token". Evidence: `web/e2e/design/out/token-create/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/TokenCreate.png`. The design draws the dialog on its own page over the scrim, so the row's `prepare` opens the dialog and `fitDialog` frames it the same way (the Connect page below is not part of the capture).

Evidence names: `o390` = `open-390.png`, `o1440` = `open-1440.png`, `oDark` = `open-1440-dark.png`, `o390D` = `open-390-dark.png`. Behaviour and measurements come from `web/e2e/design/interactions/token-create.spec.ts`.

`closed (WP15): the site line height is now `normal`, re-measured by the design suite`: the site sets line height 1.5 where the design uses `normal`; WP15 moves it, so nothing here patches it.

## Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1 | No header or footer is drawn: the dialog page is the scrim and the dialog only | `.tl-dlg-wrap` | n/a | n/a | n/a | pass (nothing to match; the built page behind the scrim is excluded from the capture) |

## Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 2 | Scrim fills the page, dialog starts 72 px from the top, centred, 24 px side padding | `.tl-dlg-wrap` | o390 | o1440 | oDark | pass |
| 3 | Dialog: `surface`, 1 px `line`, radius 18, shadow `0 8px 24px`, max-width 520, padding 28, column gap 18 | `.tl-dlg` | o390 | o1440 | oDark | pass (measured: 520 wide, padding 28, radius 18, 18 px rhythm) |
| 4 | Phone (640 px and below): full screen, no border, radius or shadow, padding 16; panel again from 641 px | `@media (max-width:640px) .tl-dlg` | o390 | o1440 | o390D | pass (switch pinned: fails if moved to `sm:`) |
| 5 | Header row: title left, 44 x 44 close button right, gap 12 | first child | o390 | o1440 | oDark | pass |
| 6 | Label, input, help text: label to input gap 6 | `div[gap:6px]` | o390 | o1440 | oDark | pass |
| 7 | Footer: buttons right-aligned, wrap, gap 12 | last child | o390 | o1440 | oDark | pass |

## Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 8 | Title "Create a token": Space Grotesk 24 px, tracking -0.01em | `h2#dlg-title` | o390 | o1440 | oDark | pass |
| 9 | Description: 15 px, line height 1.6, `muted` | first `p` | o390 | o1440 | oDark | pass |
| 10 | Label "Token name": 13 px / 600 | `label` | o390 | o1440 | oDark | pass |
| 11 | Help text: 13 px, line height 1.6, `muted`, 18 px under the input | last `p` | o390 | o1440 | oDark | pass (18 px measured) |
| 12 | Input text 15 px | `input` | o390 | o1440 | oDark | pass |
| 13 | Footer buttons 15 px / 600 | footer | o390 | o1440 | oDark | pass |

## Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 14 | Close button 44 x 44, 1 px `line`, `surface`, radius 10, 18 px X icon | `button[aria-label=Close]` | o390 | o1440 | oDark | pass (a real 44 px hit area measured with `elementFromPoint`) |
| 15 | Input: 1 px `line`, `surface`, radius 10, padding 11/12, min-height 46, holds "Claude Desktop on my laptop" in the design | `input#tok-name` | o390 | o1440 | oDark | pass (the built field starts empty and focused; the design's value is typed in by the row: allowed difference A2) |
| 16 | Cancel: `surface`, 1 px `line`, radius 12, padding 13/20, min-height 48 | `a` Cancel | o390 | o1440 | oDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (50.5 px high, drawn 48; padding, radius and font match) |
| 17 | Create token: `accent` fill, `on-accent` text, same box | `a` Create token | o390 | o1440 | oDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (50.5 px, same reason; contrast 5.48:1 in both themes) |
| 18 | Required marker, error and pending look use the same tokens as the rest of the system | design system | o390 | o1440 | oDark | pass (no required asterisk is drawn: `requiredMarker=""`) |

## Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 19 | `scrim`, `surface`, `line`, `ink`, `muted`, `accent`, `on-accent` | `{{...}}` | o390 | o1440 | oDark | pass (scrim is the new `--color-scrim`) |
| 20 | Token the design needs and `colors.css` lacks | n/a | n/a | n/a | n/a | pass (`--color-scrim` added by this WP, light and dark, see ConnectAI allowed differences) |
| 21 | AA contrast and no accessibility violations in both themes | n/a | o390 | o1440 | oDark | pass (axe in `token-create.spec.ts`; controls named by their visible text) |

## States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 22 | One drawn state: the naming step | the page | o390 | o1440 | oDark | pass |
| 23 | Empty name: an alert under the input, input `aria-invalid`, nothing created | not drawn | n/a | n/a | n/a | pass (not in the design; built from the same tokens: `danger` text; asserted in `token-create.spec.ts`) |
| 24 | Request in flight: the button is `aria-disabled` (keeps focus), a second press creates nothing | not drawn | n/a | n/a | n/a | pass (proven in a real browser with a paused clock; unit test counts one POST) |

## Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 25 | Opening focuses the name field | not scripted | o390 | o1440 | oDark | pass |
| 26 | Cancel, the X and Escape close it and return the focus to "Create a token" | `a href=ConnectAI` | n/a | n/a | n/a | pass (`toBeFocused` on the trigger) |
| 27 | An outside click closes it (naming step only) | scrim | n/a | n/a | n/a | pass (desktop; no outside on a full-screen phone dialog) |
| 28 | Focus stays inside: Tab and Shift+Tab wrap | modal | n/a | n/a | n/a | pass |
| 29 | "Create token" shows TokenShown | `a href=TokenShown` | n/a | n/a | n/a | pass (see TokenShown) |
| 30 | Anything typed is dropped when the dialog closes | privacy | n/a | n/a | n/a | pass (unit test) |

## Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 31 | None declared | n/a | n/a | n/a | n/a | pass |

## Allowed differences

- **A1: buttons.** Dialog buttons keep the design's 48 px minimum; they measure 50.5 px until WP15 moves the site line height (item 16 and 17).
- **A2: the input value.** The design draws the example name typed in. The built dialog opens empty and focused, as an input should; the row types the design's name so the capture matches.
- **A3: the description and help copy** are the design's words, translated in the three locale files.
- **A4: focus ring.** The design capture shows the field unfocused; the built dialog focuses it on open (so a keyboard user can type at once), so the capture shows the 2 px `accent` focus ring. Colours, size and spacing are the design's.

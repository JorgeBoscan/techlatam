# Discard dialog

Source: `docs/design/pages/DiscardDialog.dc.html`. Built as the dialog the job detail's Status control opens on "Closed" (`/en/jobs?id=00000000-0000-4000-8000-000000000009`); the card's "Discard…" button opens the same component (`JobDiscardDialog`, called by WP07's `job-card-actions.tsx`, whose props are unchanged). Evidence: `web/e2e/design/out/discard-dialog/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/DiscardDialog.png`. Judged on the built page at the WP08 head commit, with the dialog primitive from WP03 (approved) and the real self-hosted fonts (v0-10, merged into this lane at c554c13e). The render draws the dialog over an empty page (a scrim and nothing behind it); the built dialog sits over the real job detail page, which is the expected difference.

Evidence names: `o390` = `open-390.png`, `o1440` = `open-1440.png`, `oDark` = `open-1440-dark.png`, `o390D` = `open-390-dark.png`. Measurements are bounding boxes and computed styles of the built dialog.

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Backdrop is the `scrim` colour; the card sits 72 px from the top, centred; 24 px side margin on desktop | `.tl-dlg-wrap` `padding:72px 24px`, `background:{{scrim}}` | n/a | o1440 | oDark | pass: card at x=480, y=72 (measured); scrim from the primitive (inverse at 45%) |
| 2 | Card max width 480, `surface`, 1 px `line` border, radius 18, menu shadow, padding 28, gap 18 | `.tl-dlg role="dialog"` | n/a | o1440 | oDark | pass: 480 x 234, radius 18, border 1, padding 28, gap 18 (measured) |
| 3 | Phone: full screen, `surface`, no border, radius or shadow, padding 16 | `@media (max-width:640px) .tl-dlg-wrap, .tl-dlg` | o390 | n/a | o390D | pass: 390 x 844 at 0,0, radius 0, border 0, padding 16 (measured) |
| 4 | Header row: title left, 44 px close button right, gap 12, centred vertically | `div style="display:flex; justify-content:space-between; align-items:center; gap:12px"` | o390 | o1440 | oDark, o390D | pass: close at x=887..931 (measured) |
| 5 | Footer: Cancel then Discard, right-aligned, gap 12 | `div style="display:flex; gap:12px; justify-content:flex-end"` | o390 | o1440 | oDark, o390D | pass: gap 12 (731..822, 834..931) |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 6 | Title "Discard this job": Space Grotesk, 24 px, letter-spacing -0.01em, bold | `h2#dlg-title style="font-size:24px; letter-spacing:-0.01em"` | o390 | o1440 | oDark, o390D | pass: Space Grotesk loads (self-hosted, v0-10); 24 px, 700, -0.24 px (measured); the title is 177 px wide at 1440 and 176 px at 390, as in the reference |
| 7 | Question: 14 px, line height 1.6, `muted` | `p style="font-size:14px; line-height:1.6"` | o390 | o1440 | oDark, o390D | pass: 14 px, line height 1.6 (the primitive's 15 px is overridden) |
| 8 | Question wording: "Why are you discarding [title] at [company]? Your answer tunes your ranking. It will not come back." | `p` text | o390 | o1440 | oDark, o390D | closed (v0-15): the wording is as drawn (`job.discardDialog.body`) |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 9 | Reason radio group: 8 radios (Salary too low, Not my role, Wrong seniority, Missing skills, Location or time zone, Company not for me, Already applied elsewhere, Other), 18 px, 36 px rows, gap 8, `accent` checked colour, none pre-selected, legend "Reason" hidden | `fieldset` > `input type=radio name="dr"` | o390 | o1440 | oDark, o390D | closed (v0-15): the eight radios are drawn (`discard-dialog.tsx`, keys in `discard-reasons.ts`), none pre-selected, the answer required since v0-33 (see the v0-33 addition below); the chosen key goes to `PATCH /v1/jobs/{id}/status` as `reason` with `discarded`. This supersedes the earlier decision (2026-12-04) to leave the reasons out |
| 10 | Close button: 44 x 44, radius 10, `line` border, `surface`, `ink` X icon (18 px, stroke 2.2), accessible name "Close" | `button aria-label="Close"` | o390 | o1440 | oDark, o390D | pass: 44 x 44, radius 10 (measured); WP03's `DialogCloseButton` |
| 11 | Cancel: secondary, `surface`, `line` border, radius 12, padding 13/20, 15 / 600, min height 48 | `button` | o390 | o1440 | oDark, o390D | pass: 91 x 48, radius 12, padding 13/20, 15 / 600 (measured) |
| 12 | Discard: primary, `accent` fill, `onAccent` text, same size | `button` | o390 | o1440 | oDark, o390D | pass: 97 x 48 (measured) |
| 13 | Focus ring on the first control when the dialog opens | none (the render draws no focus) | o390 | o1440 | oDark, o390D | allowed: the dialog primitive moves focus to the Close button when it opens, and the ring (`accent-text`, 2 px) shows for keyboard users; the render has no focus styling. Same for every dialog (WP03) |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 14 | `scrim`, `surface`, `line`, `ink`, `muted`, `accent`, `onAccent` in both themes | script `renderVals` | o390 | o1440 | oDark, o390D | pass for every token except the dark scrim. closed (WP15): the dialog overlay uses the `--color-scrim` token (light 45%, dark 60%), as does the drawer; The dark scrim is the primitive's `inverse` at 45% (WP03's `DialogContent`), the render's dark scrim is black at 60%; not this WP's file; maintainer decision 2026-12-04: WP15 makes the change, after consolidate |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 15 | `open` (the only state the render draws) | the whole file | o390 | o1440 | oDark, o390D | pass for what is built; see rows 8 and 9 |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 16 | Opens from "Closed" in the job's Status control (and from the card's "Discard…") | the render has no trigger | o390 | o1440 | oDark, o390D | pass: `interactions/discard-dialog.spec.ts` |
| 17 | Cancel closes it and the status is unchanged | `button` Cancel | n/a | n/a | n/a | pass: `interactions/discard-dialog.spec.ts` |
| 18 | Close button and Escape close it, the status unchanged | `button aria-label="Close"` | n/a | n/a | n/a | pass: `interactions/discard-dialog.spec.ts`. Rounds 2 and 3: on Escape, Cancel, Close and Discard focus returns to the Status select (WCAG 2.4.3; the dialog has no trigger, so the select takes it back in `onCloseAutoFocus`). After Discard the status request is still in flight, so the select is `aria-disabled` (changes ignored) rather than `disabled`, which cannot take focus; checked in a real browser at 390 and 1440 px by `interactions/discard-dialog.spec.ts` "Discard confirms: ... focus returns to the Status select" (focused right after the dialog closes and again once the request settles), a Playwright step for each of the four closers, unit-tested too; mutation-proved (fix removed, select re-disabled, focus call removed: each fails the steps) |
| 19 | Discard confirms: the dialog closes and the job becomes closed | `button` Discard | n/a | n/a | n/a | pass: `interactions/discard-dialog.spec.ts` |
| 20 | Choosing a reason | `input type=radio` | n/a | n/a | n/a | pass (v0-33): choosing a reason clears the missing-reason error and Discard sends it; the API requires one of the 8 keys |
| 21 | Full screen on a phone | `.tl-dlg` rules | o390 | n/a | o390D | pass: `interactions/discard-dialog.spec.ts` checks the dialog covers the viewport |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 22 | No transitions or animations are declared | no `transition` or `@keyframes` in the source | n/a | n/a | n/a | pass |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Source fonts load from Google Fonts | FR-012 | The built page self-hosts the fonts (v0-10) |
| A2 | The dialog is over the real job page, not an empty page | The render is a one-dialog canvas | The scrim and the card match; only what is behind differs |

## Backend gaps (reported, not faked)

| Screen | Element | Missing |
|--------|---------|---------|
| Discard dialog | (closed in v0-33) The 8-reason radio group | `PATCH /v1/jobs/{id}/status` now takes `reason` as the `DiscardReason` enum, required with `discarded` |

## v0-15 screenshot pass

Captures in `docs/design/screenshots/v0-15/<screen>/` (390 and 1440 px, light and dark). Discard dialog: `open` and `reasonChosen` at both widths: the 480 px card, eight radios (18 px, 36 px rows, none pre-selected), Cancel and Discard match DiscardDialog.dc.html: pass.

## v0-33 addition (maintainer, 2026-12-09)

Missing-reason state, not in the render: Discard pressed with no reason keeps the job, shows "Choose a reason" (en/es/pt) under the radios in the danger text token, sets `aria-invalid="true"` and `aria-describedby` on the fieldset, and focuses the first radio; choosing a reason clears it. The reason is required, no longer optional. Screenshots of the error state at 390 and 1440 px.

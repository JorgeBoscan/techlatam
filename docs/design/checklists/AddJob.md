# AddJob (add a job from anywhere)

Source: `docs/design/pages/AddJob.dc.html`. Built route: `/en/add-job?from=today` (a route, not an overlay on the page it was opened from: DECISIONS, mission v0-24). Evidence: `web/e2e/design/out/add-job/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/AddJob.png`. Behaviour and measurements come from `web/e2e/design/interactions/add-job.spec.ts`; the entry points are checked in `Today.md` (L3, I9) and `Applications.md` (4.14, 7.9, 9.2).

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `dDark` = `default-1440-dark.png`, `d390D` = `default-390-dark.png`. The four states: `default`, `field-errors`, `limit-reached`, `server-error` (each at 390 and 1440, light and dark).

The render draws the dialog on its own page, over the scrim, with no header or footer. The built page is the same dialog over the signed-in shell, which the scrim covers.

## Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1 | Scrim fills the page: `scrim` (45% ink light, 60% black dark) | `.tl-dlg-wrap` `background: {{scrim}}`; `renderVals().scrim` | d390 | d1440 | dDark | pass |
| 2 | Dialog is `role="dialog"` `aria-modal="true"`, named by its h2 (`aria-labelledby="dlg-title"`) | `.tl-dlg` | spec | spec | n/a | pass |

## Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 3 | Wrap padding 72 / 24; at 640 and below padding 0 and `surface` background | `.tl-dlg-wrap`; `@media (max-width: 640px)` | d390 (full screen) | d1440 (panel 72 px from the top) | dDark | pass |
| 4 | Panel: max-width 520, width 100%, padding 28 (16 at 640 and below), column, gap 18, `surface` fill, 1 px `line` border, radius 18, shadow `0 8px 24px rgba(20,22,26,.12)` | `.tl-dlg` | d390: 390 wide, no radius, border or shadow, padding 16 | d1440: 520 wide at x 460, padding 28, radius 18 | dDark | pass |
| 5 | Header row: h2 left, 44 x 44 close button right, `space-between`, gap 12 | first child | d390 | d1440 | dDark | pass |
| 6 | Order, top to bottom: header, intro, link, Company + Job title, Location + Salary, Notes, counter line, buttons | child order | d390 | d1440 | dDark | pass |
| 7 | Company + Job title and Location + Salary are `repeat(auto-fit, minmax(200px, 1fr))`, gap 12: side by side at 520, one column at 390 | the two grids | d390 (stacked) | d1440 (pairs) | dDark | pass |
| 8 | Each field is a column with gap 6 (label, control) | field wrappers | d390 | d1440 | dDark | pass |
| 9 | Buttons row: gap 12, `flex-end`, Cancel then "Add to my list" | last child | d390 | d1440 | dDark | pass |
| 10 | No horizontal page scroll | n/a | spec | spec | n/a | pass |

## Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 11 | h2 "Add a job from anywhere": Space Grotesk, 24 px, letter spacing -0.01em, margin 0 | `h2#dlg-title` | d390 | d1440 | dDark | pass |
| 12 | Intro: 14 px, line height 1.6, `muted`, margin 0 | first `p` | d390 | d1440 | dDark | pass |
| 13 | Labels: 13 px, 600 | `label` | d390 | d1440 | dDark | pass |
| 14 | Inputs: 15 px | `input` | d390 | d1440 | dDark | pass |
| 15 | Notes: 14 px, line height normal, so the box is 73 px high at 1440 (measured by the spec, within 2 px) | `textarea` | d390 | d1440 | dDark | pass |
| 16 | Counter line: 12 px, line height 1.6, `muted` | last `p` | d390 | d1440 | dDark | pass |
| 17 | Buttons: 15 px, 600 | both buttons | d390 | d1440 | dDark | pass |

## Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 18 | Close button: 44 x 44, 1 px `line`, `surface`, `ink`, radius 10, 18 px X icon (stroke 2.2, round caps), `aria-label="Close"` | `button[aria-label=Close]` | d390 | d1440 | dDark | pass |
| 19 | Link field: `type="url"`, label "Link to the posting", for/id `aj-url`; 1 px `line`, `surface`, `ink`, radius 10, padding 11 / 12, min-height 46 | `input#aj-url` | d390 | d1440 | dDark | pass |
| 20 | Company ("Company", built id `aj-company`, the render's is `aj-co`) and Job title ("Job title", `aj-title`): text inputs, same look; the built ids differ from the render's, which is not visible on screen | inputs | d390 | d1440 | dDark | pass |
| 21 | Location ("Location (optional)", built id `aj-location`, the render's is `aj-loc`) and Salary ("Salary (optional)", built id `aj-salary`, the render's is `aj-sal`): text inputs, same look; the built ids differ from the render's, which is not visible on screen | inputs | d390 | d1440 | dDark | pass |
| 22 | Notes ("Notes (optional)", `aj-notes`): textarea, 3 rows, 1 px `line`, radius 8, padding 10, 14 px | `textarea#aj-notes` | d390 | d1440 | dDark | pass |
| 23 | Exactly six fields; no description, no paste-a-page, no preview of the link | whole form | spec | spec | n/a | pass |
| 24 | Cancel: secondary (`surface`, `ink`, 1 px `line`), radius 12, padding 13 / 20, min-height 48, no wrap | first button | d390 | d1440 | dDark | pass |
| 25 | "Add to my list": primary (`accent` fill and border, `onAccent` text), same box | second button | d390 | d1440 | dDark | pass |
| 26 | Counter text: "Only add jobs you're allowed to use. [N] of [N] added today." (the second sentence is dropped when there is no daily limit, an admin) | last `p` | d390 | d1440 | dDark | pass |

## Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 27 | Panel and inputs `surface`, borders `line`, text `ink`, secondary text `muted`, primary `accent` / `onAccent`; dark uses the page's dark values (`surface` #181E28, `line` #2A3241, `muted` #A7AFBC) | `renderVals()` | d390D | d1440 | dDark | pass |

## States

The render has one state (the empty dialog). The four below are not drawn; the maintainer approved them on 2026-12-05 and they are built from the design system's danger and muted tokens and its disabled primary button.

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 28 | Empty dialog (the render) | whole page | default-390 | default-1440 | default-1440-dark | pass |
| 29 | a) Field errors: a 13 px `danger` message under the field, the input border `danger`, `aria-invalid`, `aria-describedby`; validated on submit, then on blur and as the user types; the first failing field is focused | approved 2026-12-05 | field-errors-390 | field-errors-1440 | field-errors-1440-dark | pass |
| 30 | b) Limit reached: the counter line becomes "You've added {n} of {limit} today. You can add more after {local time}." in `danger`, and "Add to my list" is `disabled` | approved 2026-12-05 | limit-reached-390 | limit-reached-1440 | limit-reached-1440-dark | pass |
| 31 | c) Success: the dialog closes to the page it was opened from, and the list refetches so the job shows in New with "Added by you, from example.org". No toast | approved 2026-12-05 | spec | spec | n/a | pass |
| 32 | d) Server error: a 13 px `danger` message above the buttons, every input kept, the button enabled again | approved 2026-12-05 | server-error-390 | server-error-1440 | server-error-1440-dark | pass |

## Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 33 | Opens with the link field focused; Tab and Shift+Tab stay inside the dialog | a11y | spec | spec | n/a | pass |
| 34 | Escape, Close and Cancel go back to `from` (`today` by default, `applications`); an unknown `from` falls back to Today | the two buttons | spec | spec | n/a | pass |
| 35 | "Add to my list" submits; while it runs the button reads "Adding…" and ignores a second click | primary button | spec | spec | n/a | pass |
| 36 | Nothing requests the link: no fetch, image, icon or preview is built from it | privacy | spec | spec | n/a | pass |

## Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 37 | None declared | `<style>` has no animation or transition | n/a | n/a | n/a | pass |

## Allowed differences

| # | Item | Why | Result |
|---|------|-----|--------|
| A1 | The page behind the scrim is the signed-in shell, not the empty page the render shows | the dialog is a route inside the shell (it inherits the sign-in guard) | allowed |
| A2 | The Notes box has `surface` fill; the render sets none, so a browser default would show white on the dark theme | design system tokens | allowed |
| A3 | Heading, controls and buttons use the design system's shared dialog classes, which give the same values as the render (checked in the spec) | one dialog look across the app | allowed |

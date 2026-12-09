# Report dialog

Source: `docs/design/pages/ReportDialog.dc.html`. Built as the dialog "Report this job" opens on the job detail (`/en/jobs?id=00000000-0000-4000-8000-000000000009`), from `web/src/components/app/job/report-dialog.tsx` on the discard dialog's primitive. Evidence: `web/e2e/design/out/report-dialog/` (`empty`, `problemChosen`, at 390 and 1440, light and dark). Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/ReportDialog.png`. Measurements: `web/e2e/design/interactions/apply-kit-reports.spec.ts`. The render draws the dialog over an empty page; the built one sits over the job detail, which is the expected difference. The dialog row pins the page to the viewport before it captures, so the fixed dialog is drawn at its real position (the blank area under the page in the image is the tool's full-page tail).

## Layout

| # | Item | Source | 390 | 1440 | Result |
|---|------|--------|-----|------|--------|
| 1 | Card 480 wide, 72 px from the top, radius 18, padding 28, gap 18 | `.tl-dlg` | n/a | `empty-1440` | pass: x=480, y=72, 480 wide, radius 18, padding 28, row gap 18 (measured) |
| 2 | Phone: full screen, no radius, padding 16 | `@media (max-width:640px) .tl-dlg` | `empty-390` | n/a | pass: 0,0, 390 wide, radius 0, padding 16 (measured) |
| 3 | Header row: title left, 44 px close button right | `h2#dlg-title` + `button aria-label=Close` | `empty-390` | `empty-1440` | pass: the primitive's `DialogHeader` and `DialogCloseButton` |
| 4 | Footer: Cancel then Send report, right-aligned, gap 12, 48 px high | last `div` | `empty-390` | `empty-1440` | pass: Send report 48 px (measured) |

## Content and typography

| # | Item | Source | 390 | 1440 | Result |
|---|------|--------|-----|------|--------|
| 5 | Title "Report this job", Space Grotesk 24 px | `h2` | `empty-390` | `empty-1440` | pass: 24 px (measured) |
| 6 | Intro "Tell us what is wrong with this job. We keep a copy of what it looked like now." 14 px, 1.6, muted | `p` | `empty-390` | `empty-1440` | pass |
| 7 | Seven problems in order: Wrong location or eligibility, Wrong salary, Wrong seniority, Wrong role, The job is closed, Duplicate, Other; radios 18 px with the browser's own 4 / 3 px margin, none chosen, legend "Problem" hidden | `fieldset` | `empty-390` | `empty-1440` | pass: order, 18 px and the label start (x=543, within 2 px of the render) measured. Rows are 36 px on desktop as drawn and 44 px on a phone (touch targets, maintainer 2026-12-04) |
| 8 | ~~"Details (optional)" label and a three-row textarea~~ | `label`, `textarea rows=3` | `empty-390` | `empty-1440` | not built: maintainer decision 2026-12-07, reasons only, no free text (docs/DECISIONS.md); the dialog has no text field. The note column stays unused |
| 9 | Note "Jobs reported as closed or not eligible disappear from your list right away." 12 px, muted | `p` | `empty-390` | `empty-1440` | pass |
| 10 | Cancel secondary, Send report primary; radius 12, padding 13/20, 15 / 600 | `button` x2 | `problemChosen-390` | `problemChosen-1440` | pass |

## States and interactions

| # | Item | Source | Result |
|---|------|--------|--------|
| 11 | Send report disabled until a problem is chosen | not drawn by the render (it draws it enabled) | added from the brief; drawn at 60% opacity, same tokens. `empty-*` vs `problemChosen-*`; unit test and `interactions/apply-kit-reports.spec.ts` |
| 12 | Opens from "Report this job"; Cancel, the close button, Escape and the scrim close it; focus is trapped and returns to the button | the render has no trigger | pass: `interactions/apply-kit-reports.spec.ts` (Tab stays inside, Escape returns focus), unit tests for the other closers |
| 13 | Error line in the dialog (daily cap 429, no profile 409, job gone 404, other) | not drawn | added, same tokens (`danger`, 14 px): unit test |
| 14 | A report that hides the job goes back to Today; any other closes the dialog and the job page shows "You reported this job on [date]" with the Report button disabled (one report per person per job, also after a 409 `already_reported`) | not drawn | added: `e2e/specs/report-job.spec.ts`; screenshot `job-detail` state `reported` |

# Admin job reports

Source: `docs/design/pages/AdminReports.dc.html`. Built at `/en/admin/reports` (`web/src/components/app/admin/reports/admin-reports.tsx`, inside the admin frame `admin-frame.tsx` shared with the overview). Evidence: `web/e2e/design/out/admin-reports/` (`default`, `detail`, `resolved`) and `out/admin/default-*` (overview, to show it is unchanged apart from the new menu link). Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/AdminReports.png`. Measurements: `web/e2e/design/interactions/apply-kit-reports.spec.ts`. The shell (header, footer, tab bar) is the app's.

## Layout

| # | Item | Source | 390 | 1440 | Result |
|---|------|--------|-----|------|--------|
| 1 | Admin menu left (stacked above on a phone): "ADMIN" eyebrow, then the links; the current one on `panel` | `nav aria-label=Admin` | `default-390` | `default-1440` | pass for the links that exist: Overview and Job reports only (the design's other five pages are not built; each joins when it ships). Current link has `aria-current` (measured) |
| 2 | H1 "Job reports", Space Grotesk 32 (30 on a phone) | `h1.tl-h1` | `default-390` | `default-1440` | pass: same `H1` as the overview |
| 3 | Tabs "Open ([N])" filled `accent`, "Resolved" secondary; radius 8, 14 / 600 | two `button`s | `default-390` | `default-1440` | pass: radius 8, filled vs outlined (measured); built 44 px high, the render's 40 (touch targets, maintainer 2026-12-04). [N] is the number of open groups |
| 4 | Table card: radius 18, 1px `line`, padding 24 (16 on a phone), table inside `overflow-x: auto` | `.tl-card` | `default-390` | `default-1440` | pass (measured). On a phone the table scrolls inside the card as the render draws; the page does not scroll |
| 5 | Columns Job ("Title · Company"), Problem, Reports, First reported, Status, then "Open" button; header 13 px bold muted, cells 14 px, padding 8/12 and 10/12 | `table` | `default-390` | `default-1440` | pass: header 13 / 700, padding 12 (measured). Rows are 65 px, the render's 61 (44 px button) |
| 6 | Status chip: Open on `accent-soft`, Resolved on `chip`; 12 px, pill | `span` | `default-390`, `resolved-390` | `default-1440`, `resolved-1440` | pass; "Not a problem" uses the Resolved chip |
| 7 | "Report detail" card: H2 18 px, two panes side by side (stacked on a phone), then three actions | `.tl-card` > `h2` | `detail-390` | `detail-1440` | pass: panes side by side at 1440 and stacked at 390 (measured). The panes' dotted placeholder background is not drawn: they hold the job's text (see 8) |
| 8 | Pane captions "Job as it looked when reported (snapshot)" and "Job now" as the render's chips | `span` | `detail-390` | `detail-1440` | pass. The render draws only the captions over placeholders; under each the pane shows a labelled key list in plain text (Title, Company, Location, Source, Seniority, Salary, Eligibility, Score), leaving out what is missing; "Job now" has no Score (maintainer, 2026-12-06). Never markup; unit-tested |
| 9 | "Fix with a rule" primary link; "Mark resolved" and "Not a problem" secondary | `button` x3 | `detail-390` | `detail-1440` | pass. "Fix with a rule" is a plain `a target=_blank rel="noopener noreferrer"` to `rules_url`, hidden when absent or not https; the two resolve buttons are hidden for a group that is already closed |

## States and interactions

| # | Item | Source | Result |
|---|------|--------|--------|
| 10 | Open and Resolved tabs switch the table; the detail closes | the render draws both tabs, no behaviour | pass: unit tests, `e2e/specs/admin-reports.spec.ts` |
| 11 | A row's "Open" shows its detail | `button` Open | pass: unit tests, `detail-*` |
| 12 | "Mark resolved" and "Not a problem" move the group to Resolved | `button` | pass: unit tests, e2e |
| 13 | Empty tab, loading, load error with retry, resolve error | not drawn | added with the overview's tokens and strings: unit tests |
| 14 | A user session gets the not-found page and never asks for the list | not drawn | pass: unit test, e2e |

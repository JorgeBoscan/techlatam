# AIRun and AIRunStates: must-match checklist

Written from `docs/design/pages/AIRun.dc.html` (lines 44-49) and `AIRunStates.dc.html` (lines 44-49), read as source. Evidence: `web/e2e/design/out/ai-run/<state>-<width>[-dark].png` (`cd web && npx playwright test -c e2e/design/design.config.ts -g ai-run`). Reference image: `AIRun.png`. The service review prompt (AIRun.dc.html:50-55) is v1-01 and is not on the page.

States of the row (`web/e2e/design/rows/ai-run.ts`): `default` (consent given: the consented card above the upload card), `consent` (consent not given), `used`, `voted`, `budget`, `cooldown`, `correction`, `unreadable`, `running`, `unavailable`, `noMatches`, `failed`.

## 1. Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1 | Signed-in shell: desktop header with the four nav links, phone header with theme and menu buttons and the four-tab bar | `header.tl-only-d`, `header.tl-only-p`, `nav.tl-only-p` (the shell's, see Shell.md) | default-390 | default-1440 | default-1440-dark | pass |
| 2 | Footer: "techlatam · Free · No trackers" and the five links | `footer` | default-390 | default-1440 | default-1440-dark | pass |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 3 | Page column 1200 px, padding 32 / 24 (24 / 16 at 390), 20 px gap between blocks | `main.tl-main`, column `gap: 20px` | used-390 | used-1440 | n/a | pass |
| 4 | Header row wraps: title and subtitle left, usage pill right on desktop, below at 390 | `flex-wrap`, `justify-content: space-between`, `align-items: flex-end` | consent-390 | consent-1440 | n/a | pass |
| 5 | Result cards: two, `flex: 1 1 380px`, side by side at 1440 and stacked at 390, 16 px gap, aligned to the top | `flex-wrap`, `gap: 16px`, `align-items: flex-start` | used-390 | used-1440 | voted-1440-dark | pass |
| 6 | State cards: text block `flex 1 1 360px`, action at the right on desktop and wrapped below at 390; accent label 16 px above the card | AIRunStates `flex-wrap`, `gap: 12px`, label then card in a 16 px column | cooldown-390, unreadable-390 | correction-1440-dark | correction-1440-dark | pass |
| 7 | Vote card: question left, three buttons right (wrap at 390) | AIRun:49 `justify-content: space-between` | used-390 | used-1440 | voted-1440-dark | pass |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 8 | h1 Space Grotesk 700, 34 px (30 at 390), 1.1, -0.02em; subtitle 15 / 1.6 muted | AIRun:44 | consent-390 | consent-1440 | n/a | pass |
| 9 | Card headings 18 px 700 (consent, upload, "Results") | AIRun:45-47 `h2` | consent-390 | consent-1440 | n/a | pass |
| 10 | Card body text 14 / 1.6 muted; notes 13 / 1.6; the state card title is `strong` | AIRun:45, AIRunStates | cooldown-390 | correction-1440-dark | correction-1440-dark | pass |
| 11 | Accent labels 12 px 700, 0.08em, uppercase (`Regular ranking`, `AI ranking`, state labels) | `text-transform: uppercase` | used-390 | used-1440 | n/a | pass |
| 12 | Result rows: rank Space Grotesk 700 muted at 24 px width, title 600, "Company · score N" 13 px muted, "Why:" and "Concern:" 13 / 1.6 | AIRun:48 | used-390 | used-1440 | voted-1440-dark | pass |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 13 | Cards: radius 18, 1 px border, padding 24 (16 at 390), surface fill | `.tl-card` | used-390 | used-1440 | voted-1440-dark | pass |
| 14 | Usage pill: accent-soft fill, accent-text, 12 px 600, fully rounded; "Made by AI" pill the same | AIRun:44, :48 | consent-390 | used-1440 | voted-1440-dark | pass |
| 15 | Dashed drop zone: 2 px dashed border, radius 12, panel fill, bold line and a 13 px muted line | AIRun:46 `label[for=cv]` | consent-390 | consent-1440 | correction-1440-dark | pass |
| 16 | Run button: primary, radius 12, 13 / 20 padding, 15 px 600, 48 px | AIRun:46 | consent-390 | consent-1440 | correction-1440-dark | pass |
| 17 | State card actions: radius 8, 14 px 600; primary on "Run on current profile" and "Review profile", secondary on the rest | AIRunStates | cooldown-390 | correction-1440-dark | correction-1440-dark | pass |
| 18 | Running: dotted 160 x 36 panel with a "Progress" chip, no animation | AIRunStates:49 | running-390 | running-1440 | running-1440-dark | pass |
| 19 | Rows are separated by a 1 px border, every row including the last | AIRun:48 `border-bottom` | used-390 | used-1440 | n/a | pass |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 20 | Surfaces, borders, text and accent come from the design tokens in light and dark | `{{surface}}`, `{{line}}`, `{{ink}}`, `{{muted}}`, `{{accentText}}`, `{{accentSoft}}`, `{{panel}}`, `{{patternLine}}` | used-390 | used-1440 | voted-1440-dark | pass |

## 6. States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 21 | Consent card before consent, consent copy per C-009, box unticked | AIRun:45 | consent-390 | consent-1440 | consent-1440-dark | pass |
| 22 | Upload card with the run button (disabled until consent) | AIRun:46 | consent-390 | default-1440 | default-1440-dark | pass |
| 23 | Results with both lists, then the vote | AIRun:47-49 | used-390 | used-1440 | voted-1440-dark | pass |
| 24 | Already used this month, "See my AI ranking" | AIRunStates:44 | used-390 | used-1440 | n/a | pass |
| 25 | Monthly AI budget spent, "Edit profile" | AIRunStates:45 | budget-390 | budget-1440 | budget-1440-dark | pass |
| 26 | CV upload not available yet, "Run on current profile" | AIRunStates:46 | cooldown-390 | cooldown-1440 | cooldown-1440-dark | pass |
| 27 | Correction window open, "Review profile" | AIRunStates:47 | correction-390 | correction-1440 | correction-1440-dark | pass |
| 28 | Couldn't read your CV, "Try again" | AIRunStates:48 | unreadable-390 | unreadable-1440 | unreadable-1440-dark | pass |
| 29 | Running, "Progress" placeholder | AIRunStates:49 | running-390 | running-1440 | running-1440-dark | pass |
| 30 | No render: "AI is unavailable right now, try again later", "No matches to rank yet", the failed ranking: built from the same state card | FR-021 | unavailable-390, noMatches-390, failed-390 | unavailable-1440, noMatches-1440, failed-1440 | n/a | pass |
| 31 | No render: the vote's selected state uses the primary (accent) button | FR-021 | n/a | voted-1440 | voted-1440-dark | pass |
| 39 | The three headings have no numbers: "Your consent", "Upload your CV (optional)" (or "Upload your CV"), "Results". Maintainer-approved change to AIRun:45-47 (2026-12-11); onboarding keeps its numbers | AIRun:45-47 `h2` | default-390, consent-390 | default-1440, used-1440 | default-1440-dark | pass |
| 40 | Consented card (state `default`): same card as before consent (24 px padding, 12 px gap, 18 px heading, body, privacy link), the box ticked and disabled at 60 % in the render's 36 px row (AIRun:45 `min-height: 36px`), not the 44 px touch-target row (v1-17, 2026-12-15), then a 13 / 1.6 muted line "You consented to this AI processing on <date>." at full opacity. Maintainer-approved change to AIRun:45 (2026-12-11, placement confirmed 2026-12-15); shows only where a run can start | AIRun:45, FR-003 | default-390 | default-1440 | default-390-dark, default-1440-dark | pass |

## 7. Interactions

Exercised by `web/e2e/design/interactions/ai-run.spec.ts`.

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 32 | Ticking the consent box records it; the card stays with the box ticked and disabled and the date | `input#consent` | n/a | n/a | n/a | pass |
| 33 | The run button does nothing until the consent is ticked | no render (FR-021) | n/a | n/a | n/a | pass |
| 34 | The drop zone and the file input choose a file; over 5 MB or another type is refused before upload | AIRun:46 | n/a | n/a | n/a | pass |
| 35 | "Run this month's AI ranking" starts the run and shows the Running card | AIRun:46 | n/a | n/a | n/a | pass |
| 36 | Vote buttons: one selected at a time, changeable | AIRun:49 | n/a | n/a | n/a | pass |
| 37 | State card links go to Profile; "See my AI ranking" jumps to the results | AIRunStates | n/a | n/a | n/a | pass |
| 38 | "Try again" on the unreadable card shows the upload card again | AIRunStates:48 | n/a | n/a | n/a | pass |

## 8. Motion

None drawn. The Running card's placeholder is static.

## 9. Allowed differences

- Title and body copy name OpenRouter, the hosts from the API and zero retention, in place of AIRun.dc.html:45's provider sentence (copy change approved 2026-12-10, C-009).
- "techlatam" in lower case in the consent sentence (maintainer, 2026-12-06), where the render writes "TechLatam".
- The native file input under the drop zone has its "Choose File" button drawn as the secondary page button (radius 8, 14 px / 600, border and surface tokens) and is 44 px high (the render's input is the browser's 21 px); the consent row is 44 px high while it can be ticked (36 px, as drawn, once consent is given and the box is disabled), and the "Read the privacy policy" link and the result titles have a 44 px hit area: the touch-target rule outranks the render's heights.
- Each result row also shows the job's source tag (the job list's), which the render omits: every job returned anywhere discloses its source.
- "Used ... from [date]" shows a day, not a time.
- The disabled run button, the vote's selected state, the unavailable, no-matches and failed cards, and the "Tick the consent above" line have no render (FR-021, approved).
- The header's usage pill reads "Used this month: N · resets <date>" with no "of N" when the server names no limit (an admin).
- An AI result row for a job the model left out (v1-10, approved by the maintainer 2026-12-11; no render) comes last in the AI list and shows "Not ranked by the AI" in the note style (13 / 1.6 muted) in place of the "Why:" line, with no "Concern:" line. Checked in used-390, used-1440 and both dark: pass.

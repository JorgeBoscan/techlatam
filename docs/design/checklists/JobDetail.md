# Job detail

Source: `docs/design/pages/JobDetail.dc.html`. Built route: `/en/jobs?id=00000000-0000-4000-8000-000000000009` (an ATS fixture with a summary and an analysis and no status yet). Evidence: `web/e2e/design/out/job-detail/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/JobDetail.png` (row field `reference`); the built `default` images were compared with them side by side at 390 and 1440, light and dark. Judged on the built page at the WP08 head commit, with the OLD shell (WP02's header, footer, drawers and tab bar reach this lane only at consolidate) and the OLD `job-score.tsx` / `source-badge.tsx` / `breadcrumbs.tsx` (WP07's and WP06's versions reach it at consolidate). The real self-hosted fonts (v0-10) are in this lane since the mission-branch sync (c554c13e); the typography rows were re-measured and re-compared there, and nothing is compensated with sizes.

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `dDark` = `default-1440-dark.png`, `d390D` = `default-390-dark.png`; `a1440` / `aDark` = `acctOpen-1440.png` / `acctOpen-1440-dark.png`; `o390` / `o390D` = `allOpen-390.png` / `allOpen-390-dark.png`. Measurements are computed styles and bounding boxes read from the built page (`getBoundingClientRect`, `getComputedStyle`).

The render has two separate layouts: `tl-only-d` (desktop, above 640 px) and `tl-only-p` (phone, 640 px and below). The built page mounts exactly one of them (`useIsPhoneViewport`), never both with one hidden.

**The phone layout in the source is partly a wireframe.** Inside its three accordions the render draws dotted placeholder boxes labelled "Breakdown bars", "Posting details" and "Checklist and questions". They stand for the desktop's bars, posting card and Apply kit, and were built as that content (rows 40 and 41). The render does not show the Status control on a phone; it was kept (row 33).

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Desktop header (Today active, language and theme buttons, account circle "JB") and phone header (logo, theme button, menu button) | `header.tl-only-d`, `header.tl-only-p` | d390 | d1440 | d390D, dDark | closed (WP15): WP02's shell is in the integrated build |
| 2 | Account menu (`acctOpen`): 260 wide, Settings, Privacy center, FAQ, Admin, Sign out | `sc-if {{acctOpen}}`, `role="menu"` | n/a | a1440 | aDark | closed (WP15): WP02's shell is in the integrated build |
| 3 | Phone bottom tab bar: Today, Applications, Profile, Connect AI, Menu | `nav.tl-only-p` | d390 | n/a | d390D | closed (WP15): WP02's shell is in the integrated build |
| 4 | Footer `techlatam · Free · No trackers` with five links | `footer` | d390 | d1440 | d390D, dDark | closed (WP15): WP02's shell is in the integrated build |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 5 | Desktop main: max 1200, centred, padding 32/24; content x=144 to 1296 at 1440; column gap 20 | `main.tl-main`, `padding:32px 24px`, inner `gap:20px` | n/a | d1440 | dDark | pass: back link at x=144, cards end at x=1296, gaps 20 (measured) |
| 6 | Phone main: padding 16, gap 14, one column | `main style="padding:16px; gap:14px"` | d390 | n/a | d390D | pass: content x=16 to 374, gap 14 (measured) |
| 7 | Header row: wrap, gap 16, title block left (gap 8), controls right, top aligned | `div style="display:flex; flex-wrap:wrap; gap:16px; justify-content:space-between; align-items:flex-start"` | n/a | d1440 | dDark | pass |
| 8 | Two columns in a wrap row, gap 16, top aligned: "From the posting" (basis 460) and "Our analysis" (basis 400); they stack when the width is short | `div style="display:flex; flex-wrap:wrap; gap:16px; align-items:flex-start"`, `flex:1 1 460px` / `flex:1 1 400px` | n/a | d1440 | dDark | pass: 598 and 538 wide, tops aligned at y=271 (measured) |
| 9 | Apply kit is a full-width card under the columns | the third `div.tl-card` | n/a | d1440 | dDark | pass: x=144, 1152 wide |
| 10 | No horizontal page scroll at 390 and 1440 | `box-sizing`, `min-width:0` | d390 | d1440 | d390D, dDark | pass: scrollWidth equals clientWidth at both widths (measured); the long-title fixture is covered by `e2e/specs/job-detail.spec.ts` |
| 11 | Back link row: its own line above the title; the tap area is as large as fits (44 high) without moving the layout | `a` first child | d390 | d1440 | d390D, dDark | pass: 44 px tall box with -12 px margins, so the net row is 20 px (measured); approved difference A3. The page showed breadcrumbs before; the render draws this plain back link, so the breadcrumb is replaced and the shared `breadcrumbs.tsx` (restyled by WP06, lands at consolidate) is not touched or used here |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 12 | Back link: 14 px, `accentText`, no underline, text "← Back to Today" (desktop) or "← Today" (phone) | `a style="font-size:14px"`, `a{color:var(--tl-link)}` | d390 | d1440 | d390D, dDark | pass: 14 px, `text-accent-text` (the arrow is decorative and hidden from the accessible name) |
| 13 | h1: Space Grotesk 700, 36 px, line height 1.1, letter-spacing -0.02em (desktop); 26 px (phone) | `h1.tl-h1`, phone `h1` | d390 | d1440 | d390D, dDark | pass: Space Grotesk loads (the page's computed family is the self-hosted Space Grotesk, 300 to 700 variable, `document.fonts` shows it loaded); 36 / 39.6 / -0.72 px at 1440, 26 / 28.6 / -0.52 px at 390 (measured at the sync head c554c13e); the glyph shapes match the reference at 390 and 1440, light and dark |
| 14 | Company line: 16 px, line height 1.6, `muted` (desktop); 14 px (phone) | `p style="font-size:16px; line-height:1.6"` | d390 | d1440 | d390D, dDark | pass for the company. open: backend gap: the render reads "Company A · Remote · LATAM"; the contract's `Job` has `company` and no work mode or location field, so only the company is shown. Maintainer decision 2026-12-04: ships without it; open for the backend follow-up mission. |
| 15 | Source tag: mono 11 px, `muted`, dashed `line` border, radius 6, padding 3/8; desktop text "Source: name · board · retrieved [time]", phone "name · retrieved [time]", the phone tag as wide as the content | `span style="font-family:'JetBrains Mono'; font-size:11px; border:1px dashed; border-radius:6px; padding:3px 8px"` | d390 | d1440 | d390D, dDark | pass, with one allowed difference. 11 px, radius 6, padding 3/8 (measured). Text is name, attribution and the retrieval date (the `source` object's fields). **Allowed difference (PRD and ARCHITECTURE §11 over the render; web/AGENTS.md; orchestrator decision, round 2):** the phone tag also shows the attribution ("Greenhouse · via Greenhouse · retrieved Nov 10, 2026", "Added by you" for an added job), where the render draws "name · retrieved [time]"; the render's text is dropped because every job shown must disclose its complete source. **Round 3, maintainer decision 2026-12-04 (option a):** the phone drops the "Source:" prefix (the tag is a labelled group, "Source", for assistive tech anyway) and a long source wraps; nothing is truncated and the date is not shortened. Desktop keeps "Source: ..." (414 x 24.5 at 1440, pixel-identical to the previous build). Measured at 390 (inner width 358 px): the Greenhouse tag is 358 x 41 (two lines; the text is about 361 px on one line, the render's short form 249 px); the reviewer's full text with the prefix was 390 px. Checked by `interactions/job-detail.spec.ts` ("the source is disclosed ...": prefix absent on phone, present on desktop; "a long source name wraps on the phone and is never cut off": no horizontal overflow, name and date present) and unit tests for ATS, board and added ("Added by you") jobs; mutation-proved (prefix back, name cut, `truncate` each fail). The phone tag stretches across the content width as the render draws it: x 16 to 374 (358 px, measured; it was fit-to-text before); desktop keeps fit-to-text (414 px at 1440). The mono face is the self-hosted JetBrains Mono (v0-10 ships the Medium file only, so 400 text draws in the 500 cut; it matches the reference's look). The render's "Company A's job board" is the attribution field |
| 16 | Status label: 13 px / 600, inline left of the select | `label for="status" style="font-size:13px; font-weight:600"` | d390 | d1440 | d390D, dDark | pass: 13 / 600 (measured) |
| 17 | Eyebrows "From the posting", "Our analysis": 12 px / 700, letter-spacing .08em, uppercase, `accentText` | `span style="font-size:12px; font-weight:700; letter-spacing:.08em; text-transform:uppercase"` | n/a | d1440 | dDark | pass: 12 / 700 / 0.96 px, uppercase (measured). Built as `h2` so the sections are real headings; the look is the render's |
| 18 | Score reason: 14 px, line height 1.6, `ink` (the reason text alone, no "Why:" prefix) | `p style="font-size:14px; line-height:1.6; color:{{ink}}"` | d390 | d1440 | d390D, dDark | pass |
| 19 | Bar rows: label and value 13 px, value `muted` | `div style="font-size:13px"` | d390 | d1440 | d390D, dDark | pass: 13 px; sentence case ("Skills match") |
| 20 | Posting summary: 14 px, line height 1.6, `muted`, padding-top 12 | `p style="font-size:14px; line-height:1.6"` | o390 | d1440 | dDark, o390D | pass |
| 21 | Apply kit heading: Space Grotesk 700, 20 px, line height 1.2, letter-spacing -0.01em; intro 14 px `muted` | `h2 style="font-size:20px; line-height:1.2"` | o390 | d1440 | dDark, o390D | pass: Space Grotesk 700 loads; 20 / 24 / -0.2 px (measured at the sync head); glyphs match the reference at 1440 and 390, light and dark |
| 22 | Accordion titles: 16 px / 600 | `summary style="font-weight:600; min-height:32px"` | d390 | n/a | d390D | pass: 16 / 600; drawn 32 px high net (built 44 with -6 px margins; approved difference A3). The summary is `relative`, so it paints above the content that the bottom margin pulls 6 px up. Measured at 390 with `elementFromPoint` every 1 px down the summary at its left, middle and right: 44 px high and 132 of 132 points hit the summary for all three, open (Score breakdown) and closed (From the posting, Apply kit); the open summary was 38 px before this fix. Closed accordion 43 px (1 + 10 + 32), open text starts 6 px under the summary: unchanged. "From the posting" has one top padding (6 px under the summary), not two (it was 12 + 12) |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 23 | Cards: `surface`, 1 px `line` border, radius 18, padding 24 (16 on a phone) | `div.tl-card` | o390 | d1440 | dDark, o390D | pass: radius 18, padding 24 (measured). Phone cards are accordions, not cards |
| 24 | Status control: native `select#status`, 44 high, radius 10, `line` border, `surface`, padding 0/40/0/12, 14 / 500, chevron right | `select id="status"` | d390 | d1440 | d390D, dDark | pass: 44 high, radius 10, padding 0 40 0 12, 14 / 500 (measured) |
| 25 | Status options: New, Saved, Applied, Interview, Offer, Rejected, Discarded | the seven `option`s | d390 | d1440 | d390D, dDark | closed (v0-15): the select offers the seven statuses of `ApplicationStatus` (`job-status-select.tsx`); "New" clears the status and a discarded job can be moved back from it; Discarded asks for confirmation first |
| 26 | "Open posting": accent fill, `onAccent` text, radius 8, padding 9/14, 14 / 600, min height 40 | `button style="border-radius:8px; padding:9px 14px; min-height:40px"` | n/a | d1440 | dDark | pass, with approved difference A2: built 44 high (121 x 44); everything else exact. It is a link (`target="_blank"`, `rel="noopener noreferrer"`) to the posting, not a button |
| 27 | Score ring: 64 px, `accent` arc on a `chip` track, the score in Space Grotesk 15 / 700, "Confidence: high" under it 12 px `muted` | `svg role="img" aria-label="Score 82 of 100"` | d390 | d1440 | d390D, dDark | closed (WP15): the ring is in the integrated build (WP07's `job-score.tsx`, which is exactly this ring); the built evidence still shows the old filled chip with a percentage. The page uses `JobScore`, so no change is needed here. closed (WP15): the mock's `score` is now an integer 0 to 100, so the ring reads 9 on this job |
| 28 | Six score bars, each "name n / max": 8 px high, `accent` fill on a `panel` track, radius 4 (the spec says `chip`; the source says `panel` and wins) | `div style="height:8px; background:{{panel}}; border-radius:4px"` | d390 | d1440 | d390D, dDark | closed (v0-15): the bars read "n / max" from `analysis.breakdown_max` (`job-analysis-breakdown.tsx`); a key without a maximum shows the single number as a percentage; bars 8 px, radius 4, `panel` track, `accent` fill unchanged. The render's six named components still depend on the config keys the API returns |
| 29 | Facts list in "From the posting": Location, Work mode, Salary, Hiring model, Languages, Seniority, Required skills, Posted (170 px label column, 10/0 rows, `line` dividers) | `div style="display:flex; gap:12px; padding:10px 0; border-bottom:1px solid {{line}}"` | n/a | d1440 | dDark | closed (v0-15) for Location, Work mode, Salary and Seniority (same row layout: 170 px label column, 10/0 rows, `line` dividers; a missing fact draws no row). open: Hiring model, Languages, Required skills and Posted have no field in `Job`, so they stay undrawn Location is now served (migration 00013, 2026-12-05); passes. |
| 30 | Apply kit lists: "You meet" (checked) and "Missing or to confirm" (unchecked) checkboxes, and "Application questions (from the source)" | `strong` + `input type=checkbox` rows, `1. Why are you interested…` | n/a | d1440 | dDark | pass (v0-22 WP02): `apply-kit.tsx` reads `GET /v1/jobs/{id}/apply-kit`; the three columns are `flex: 1 1 260px`, gap 24 (desktop), 14 / 700 headings, 18 px checkboxes, "You meet" ticked, "Missing or to confirm" unticked, questions as "1. ..." text (no markup); an empty list is not drawn. Evidence `job-detail/kitOpen-{390,1440}.png`, `kitNoQuestions-{390,1440}.png`. Rows are 36 px on desktop as drawn and 44 px on a phone (touch targets, maintainer 2026-12-04). `checklist` is not shown (the render has no place for it) |
| 31 | Apply kit buttons: "Open official posting" (primary), "Tailor my CV for this job" (secondary link), "Mark as applied" (secondary); all radius 12, padding 13/20, 15 / 600, min height 48 | `button` / `a` | o390 | d1440 | dDark, o390D | pass for "Open official posting" and "Mark as applied": 48 high, radius 12, 15 / 600 (measured). pass for "Tailor my CV for this job" (v1-37): a secondary link between the two buttons, built with the same large secondary style as "Mark as applied", pointing to `/en/tailor?id=…` (unit-tested; reached by click in `interactions/tailoring.spec.ts`; on a phone it sits in the Apply kit accordion section) |
| 32 | "techlatam never submits applications" note under the Apply kit heading | `p` in the Apply kit | o390 | d1440 | dDark, o390D | pass |
| 33 | Phone Status control (not in the phone render) | none | d390 | n/a | d390D | added element (FR-015), maintainer decision 2026-12-04: kept. The same select, label and styling as the desktop's, under the source tag, so a phone user can still set every status |
| 34 | "Something wrong? Report this job" row with the explanation text | `div` after the Apply kit | n/a | d1440 | dDark | pass (v0-22 WP02): `ReportJob` under the Apply kit card: muted "Something wrong?", a secondary "Report this job" button (14 / 600, radius 8, built 44 px high), the muted explanation, one wrapping row. Phone: the render has no phone version of this row (the whole `tl-only-p` layout is a wireframe), so it sits under the Apply kit accordion, above the sticky bar; asked as a question in the WP02 report. Evidence `job-detail/kitOpen-*.png` |
| 35 | Phone sticky bar: Open posting (primary) and Save (secondary), 48 high, radius 12, gap 8, `surface` background, top border, sticky at the bottom | `div style="position:sticky; bottom:0; background:{{surface}}; padding:12px 0; border-top:1px solid {{line}}; display:flex; gap:8px"` | d390 | n/a | d390D | pass: 48 high, gap 8, padding 12/0 (measured). The sticky offset is the tab bar's height (56 px plus the safe area) so the bar is not hidden behind it; at the end of the page it sits where the render draws it. In the `allOpen` full-page capture the stuck bar overlaps the end of the Apply kit text: a full-page capture resizes the viewport to the page, which leaves a sticky bar at the offset and is not how a scrolled phone looks (`d390` shows the page end) |
| 36 | Phone "Save" becomes "Saved" (disabled) once the job is saved | no state in the render | d390 | n/a | d390D | added state (FR-015); the same wording as the card's save |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 37 | Page `bg`, text `ink`, card `surface`, border `line`, bar track `panel`, ring track `chip`; light #FBFAF7 / #14161A / #FFFFFF / #E2DED5 / #F3F1EC, dark #0E1116 / #F3F4F6 / #181E28 / #2A3241 / #141922 | script `renderVals` | d390 | d1440 | d390D, dDark | pass: all from `colors.css` variables, no literals |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 38 | `acctOpen` | `sc-if {{acctOpen}}` | n/a | a1440 | aDark | closed (WP15): WP02's shell is in the integrated build; the menu on the built page is the old one |
| 39 | `menuOpen` and `langOpen` (shell drawers) | `sc-if {{menuOpen}}`, `{{langOpen}}` | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build; not a state of this page's own content |
| 40 | Phone accordions: "Score breakdown" open by default, "From the posting" and "Apply kit" closed; each opens on a click of its title | `details open` / `details` | d390 | n/a | d390D | pass: default image shows the first open; `allOpen` shows all three (o390, o390D). The contents are the bars, the summary and the Apply kit (see the note under the title) |
| 41 | Phone accordion contents | the dotted placeholder boxes "Breakdown bars", "Posting details", "Checklist and questions" | o390 | n/a | o390D | added element (FR-015), maintainer decision 2026-12-04: kept. Built as the desktop's content (bars; summary; Apply kit); the source draws only labelled placeholders here |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 42 | "← Back to Today" / "← Today" goes to Today | `a href="Today.dc.html"` | d390 | d1440 | d390D, dDark | pass: `interactions/job-detail.spec.ts` |
| 43 | Status select changes and the change persists | `select#status` | d390 | d1440 | d390D, dDark | pass: `interactions/job-detail.spec.ts` (change, reload, value kept) |
| 44 | "Open posting" opens the posting in a new tab, `rel="noopener noreferrer"` | `button` (a link when built) | d390 | d1440 | d390D, dDark | pass: `interactions/job-detail.spec.ts` (attributes and the opened page's address) |
| 45 | "Mark as applied" sets Applied | `button` in the Apply kit | o390 | d1440 | dDark, o390D | pass: `interactions/job-detail.spec.ts` (button disables, status persists) |
| 46 | Phone accordion toggles; phone Save | `details`, `button` Save | d390 | n/a | d390D | pass: `interactions/job-detail.spec.ts` |
| 47 | Choosing Closed opens the Discard dialog | see DiscardDialog.md | n/a | n/a | n/a | pass: `interactions/discard-dialog.spec.ts` |
| 48 | Label in name: every named control starts its accessible name with its visible text | maintainer ruling | n/a | n/a | n/a | pass: `interactions/job-detail.spec.ts` and `job-detail-layouts.test.tsx` (the page's own controls carry no `aria-label` at all, so their names are their text). The shell's account button ("Account" over the visible email) fails Lighthouse's `label-content-name-mismatch`; shell, lands at consolidate (WP02) |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 49 | No transitions or animations are declared | no `transition` or `@keyframes` in the source | n/a | n/a | n/a | pass |
| 50 | Current item: Today is `aria-current="page"` with a 2 px `accent` underline and 600 weight in the header (1440), and the accent-text tab on a phone, while the job page is open | `nav aria-label="Main"` first `a` (`font-weight:600; border-bottom:2px solid accent`); `nav.tl-only-p` first `a` | d390 | d1440 | d390D, dDark | pass (WP15): `isNavActive` makes Today current on `/jobs`; header underline measured 2 px accent at weight 600, phone tab colour equal to `text-accent-text`, exactly one current item (`interactions/job-detail.spec.ts`, unit test in `nav-items.test.ts`) |
| 51 | Reported state under the card: "You reported this job on [date]" (date per locale, 14 px, `accent-text`) and the "Report this job" button disabled | not drawn | `reported-390` | `reported-1440` | `reported-390-dark`, `reported-1440-dark` | added element, built from the existing "Something wrong?" row (maintainer decision 2026-12-07: one report per person per job); pass: screenshots checked 2026-12-09 (390 and 1440, light and dark) |
| 52 | v0-40: every seniority, language and eligibility line of the Apply kit is in the page's language (es: "Nivel Senior", "Inglés C1", "Abierto a tu ubicación"); skill lines are as-is; a line without `value` shows its English label | not in render (the render's lines are English placeholders) | kitEs-390 | kitEs-1440 | kitEs-1440-dark | pass (images 2026-12-10: kitEs 390/1440 light/dark; unit test passes) |
| 53 | v0-40: the source tag names a job board once ("Source: Jobicy · retrieved [date]", phone: "Jobicy · retrieved [date]"); an ATS posting (server credit "via Greenhouse") reads as the render draws it ("Source: Greenhouse · Company A's job board · retrieved [date]"), es "Portal de empleo de", pt "Portal de vagas de" | JobDetail.dc.html source tag | n/a | n/a | n/a | pass (unit test: job-source-tag) |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Source fonts load from Google Fonts | FR-012 (a rule forbids the third-party asset) | The built page self-hosts the fonts (v0-10); the look must still match |
| A2 | A button drawn under 44 px is built at 44 px: "Open posting" in the header (source 40, built 44). A button drawn at 44 px or taller matches exactly (the Apply kit's and the phone bar's 48) | Maintainer decision 2026-12-04 (buttons at least 44 px) | Touch-target size |
| A3 | Where the design's spacing is tighter than 44 px, the look is kept and the tap area is made as large as fits: the back link (20 px net, 44 px target) and the accordion titles (32 px net, 44 px target) | Maintainer standing rule 2026-12-04 | The invisible padding is cancelled by a negative margin, so nothing moves. Measured with `elementFromPoint` at 390: all three accordion summaries are 44 px high and fully theirs (132 of 132 points, open and closed); the e2e step `every accordion summary is a full 44 px tap area` repeats it |
| A4 | Open posting and the Apply kit's "Open official posting" are links, not buttons | Accessibility | They navigate to another site; a link is the correct element and looks the same |
| A5 | The phone's sticky bar sits the tab bar's height (64 px plus its 1 px border) plus the safe area above the viewport bottom while stuck (was 56 px, which slid the bar 9 px under the 65 px tab bar; fixed 2026-12-06, `e2e/specs/job-detail.spec.ts` checks it) | The built tab bar is sticky at the viewport bottom | Keeps the bar visible above the tab bar; at the end of the page it is where the render puts it, under the last opened section |

## Backend gaps (reported, not faked)

| Screen | Element | Missing |
|--------|---------|---------|
| Job detail | 1. Facts list and the "Company · Remote · LATAM" line | closed (v0-15): Location, Work mode, Salary and Seniority rows and the "Company · mode · location" line come from the new `Job` fields (`job-facts.tsx`). Hiring model, Languages, Required skills and Posted have no field and stay undrawn Location is now served (migration 00013, 2026-12-05); passes. |
| Job detail | 2. Score bars "n / max" | closed (v0-15): `analysis.breakdown_max` |
| Job detail | 3. 7-option Status control | closed (v0-15): the contract has the seven statuses |
| Job detail | 4. Apply kit "You meet", "Missing or to confirm", "Application questions" | Closed in v0-22 (`GET /v1/jobs/{id}/apply-kit`) |
| Job detail | 5. "Tailor my CV for this job" | Built in v1-37 (F22): the link opens the Tailoring page |
| Job detail | 6. "Report this job" and ReportDialog | Not built (out of scope here) |
| Job detail (mock) | 7. Score ring value | Closed (WP15): the stand-in returns an integer 0 to 100 |

Gaps 4 to 6 ship without the missing element (maintainer decision 2026-12-04, repeated 2026-12-05); "Tailor my CV" (5) was built with F22 in v1-37. Gaps 1 to 3 are closed in v0-15, except the facts that have no field.

## v0-15 screenshot pass

Captures in `docs/design/screenshots/v0-15/<screen>/` (390 and 1440 px, light and dark). Job detail: `default` (facts rows Location/Work mode/Salary/Seniority, "n / max" bars, "Company · mode · location" line), `discarded` (select reads Discarded after the dialog), `allOpen` (phone accordions). Facts rows, bars (8 px, radius 4) and the 7-option select (44 px high, 14 / 500) match: pass. The phone label column is 110 px (render has a placeholder there): not settled by the source.

Location pass (job-location, `docs/design/screenshots/job-location/job-detail/`, default 390 and 1440, phone allOpen, light, opened and checked): the "Company · Remote · Buenos Aires, Argentina" line and the "From the posting" Location row show the served location as drawn; pass.

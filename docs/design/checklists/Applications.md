# Applications (My applications)

Source: `docs/design/pages/Applications.dc.html` (read as text, never rendered). Row: `web/e2e/design/rows/applications.ts`, route `/en/applications`. Reference: `docs/design/screenshots/{desktop,phone}-{light,dark}/Applications.png`. Interactions: `web/e2e/design/interactions/applications.spec.ts`.

Evidence images are `web/e2e/design/out/applications/<state>-<width>.png` (light) and `<state>-<width>-dark.png`, for the states `default` (the board; on a phone the grouped list), `vList`, `closedHidden`, `statusMenu` and `noMatches`, at 390 and 1440. The columns below name the state; the width and theme are read from the column. Measurements are real values read from the built page (`getBoundingClientRect`, computed style), 2026-12-04.

Reading notes. The source's two views are one markup: `vList` (the grouped sections, all widths) and `vBoard` (the five columns under `tl-only-d`, the same grouped sections under `tl-only-p`). So at 390 px both toggle positions draw the same page. The source's mock content is 2 Saved, 2 Applied, 1 Interview, 0 Offer, 2 Closed with "Show closed" ticked; the built mock has 1 / 1 / 1 / 1 / 2, and the checkbox starts ticked, as the source draws it, so the default image is the one to compare with the reference.

Open-item legend used below: `closed (WP15): WP02's shell is in the integrated build`, `closed (WP15): WP07's job card is in the integrated build`, `closed (WP15): fonts load, v0-10 merged` (closed: the real fonts are in and every typography row below is measured), `open: backend gap`.

## 1. Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1.1 | Desktop header: wordmark, Today / My applications (active: 600 `ink`, 2 px `accent` underline) / Profile / Connect your AI, language button, theme button, account avatar | `header.tl-only-d` | n/a | default-1440.png | default-1440-dark.png | closed (WP15): WP02's shell is in the integrated build |
| 1.2 | Phone header (wordmark, theme, menu) and the menu drawer | `header.tl-only-p`, `menuOpen` | default-390.png | n/a | default-390-dark.png | closed (WP15): WP02's shell is in the integrated build |
| 1.3 | Bottom tab bar, Applications active (700 `accentText`) | `nav.tl-only-p` | default-390.png | n/a | default-390-dark.png | closed (WP15): WP02's shell is in the integrated build |
| 1.4 | Footer | `footer` | default-390.png | default-1440.png | default-1440-dark.png | closed (WP15): WP02's shell is in the integrated build |
| 1.5 | No breadcrumbs on this page | the source has none | n/a | n/a | n/a | pass (nothing to build; WP06's breadcrumb restyle does not apply) |

## 2. Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 2.1 | Page container: max 1200, centred; padding 32 / 24 (24 / 16 at 640 px and below) | `main.tl-main` | default-390.png (h1 at x 16, y 24) | default-1440.png (h1 at x 144, y 105 = 72 header + 32) | default-1440-dark.png | pass |
| 2.2 | Page content is one column with 20 px gaps | `div` flex column gap 20 | default-390.png | default-1440.png | default-390-dark.png | pass (head to toolbar to body: 20 px) |
| 2.3 | Head: title block left, List/Board toggle right, wrapping (`flex-wrap`, gap 12, `align-items: flex-end`); on a phone the toggle wraps under the text | first row | default-390.png | default-1440.png | default-1440-dark.png | pass |
| 2.4 | Toolbar row: search `flex: 1 1 260px` (min-width 0), then the checkbox, wrapping, gap 12, bottom aligned | search row | default-390.png (search full width, checkbox on its own line, as the source wraps at 358 px) | default-1440.png (search 1030 wide beside the checkbox) | default-1440-dark.png | pass, except the third item (see 9.2) |
| 2.5 | Board (desktop only): five `section`s in a row, gap 12, `overflow-x: auto`, `padding-bottom: 8`; each `flex: 1 1 200px`, `min-width: 200`, `min-height: 420`; a page never scrolls sideways | `div.tl-only-d` | n/a | default-1440.png (each column 221 wide: (1152 - 4 x 12) / 5; 435 tall with cards) | default-1440-dark.png | pass |
| 2.6 | Phone and list view: sections stacked, gap 20; each section's header over its rows, gap 8; rows full width | `div.tl-only-p`, `vList` | vList-390.png | vList-1440.png | vList-390-dark.png | pass |
| 2.7 | A section with no rows is not drawn in the list (no "Offer 0" section) | the source's list has no Offer section | vList-390.png, closedHidden-390.png | vList-1440.png | vList-390-dark.png | pass (closedHidden-390.png: with Show closed unticked the empty Closed group is not drawn) |
| 2.8 | The phone/desktop switch is at 640 px (board from 641 px up) | `@media (max-width: 640px)` | default-390.png | default-1440.png | n/a | pass (`useIsDesktopViewport` now queries `min-width: 641px`; it was 768). Pinned by a unit test on the exact query and by an interaction step that resizes to 640 (grouped list, no "Drag a job here") and 641 (board columns); the 768, 640 and 639 mutations each fail it |
| 2.9 | No horizontal page scroll at 360, 390 and 1440 | NFR-002 | default-390.png | default-1440.png | n/a | pass (`specs/applications.spec.ts`, both widths) |

## 3. Typography

All sizes and weights below are the source's. The real fonts (Inter and Space Grotesk, v0-10) are in since the 1cd89dad merge; the rows were re-measured on them (2026-12-04).

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 3.1 | h1 "My applications": display font, 700, 34 px (30 px at 640 and below), line height 1.1, letter spacing -0.02em, margin 0 | `h1.tl-h1` | default-390.png (30 px, 33 high) | default-1440.png (34 px, 37 high) | default-1440-dark.png | pass (real fonts, 2026-12-04: Space Grotesk 700; 390: 30 px, line height 33, letter spacing -0.6 px; 1440: 34 px, line height 37.4, letter spacing -0.68 px = -0.02em; margin 0) |
| 3.2 | Description: 14 px, line height 1.6, `muted`, margin 0 | `p` under the h1 | default-390.png | default-1440.png (14 px, 22 high) | default-390-dark.png | pass (Inter 400, 14 px, line height 22.4 = 1.6, at both widths) |
| 3.3 | Search label: 13 px, 600 | `label[for=app-search]` | default-390.png | default-1440.png | default-1440-dark.png | pass (the shared `Field` label); real fonts: 13 px 600, 16 high |
| 3.4 | Search text 15 px | `input#app-search` | noMatches-390.png | noMatches-1440.png | noMatches-1440-dark.png | pass (15 px 400, 46 high with the line-height fix, real fonts) |
| 3.5 | "Show closed": 14 px | `label[for=app-closed]` | default-390.png | default-1440.png | default-1440-dark.png | pass |
| 3.6 | Column heading: 14 px bold, ink; count 13 px `muted` | `section strong`, count `span` | n/a | default-1440.png (14 px 700; count 13 px) | default-1440-dark.png | pass (Inter 14 px 700 heading, 17 high; count 13 px 400; at 1440. On the phone's list header: 14 px 700 title, 21 high before the line-height fix) |
| 3.7 | Mini card: title 14 px 600 `ink`; company 13 px `muted`; chips 12 px 500 `muted` | `div` card children | n/a | default-1440.png (title 14 px 600, chip 12 px 500) | default-1440-dark.png | pass (Inter at 1440: title 14 px 600, company 13 px 400 16 high, chip 12 px 500 23 high) |
| 3.8 | List row: title 15 px bold; "Company · score N" 13 px `muted`; section header 14 px (title bold, count `muted`) | `a` row, `strong`, `span` | vList-390.png (classes set title 15 px, header 14 px; header measured 14 px) | vList-1440.png | vList-390-dark.png | pass (Inter at 390, list view: title 15 px 700, meta 13 px 400, header 14 px 700) |
| 3.9 | Drag tile text 13 px `muted`, centred | "Drag a job here" `span` | n/a | default-1440.png | default-1440-dark.png | pass |
| 3.10 | Line height: none set on this page (`normal`) except the h1 (1.1) and the description (1.6) | root `div` has no `line-height`; `h1` 1.1, `p` 1.6 | default-390.png | default-1440.png | default-1440-dark.png | pass after a fix in `ApplicationsView`: the site's base is 1.5, which made the board's heading 21 high, the label 19.5 and the search 46.5 (design 17, 16, 46). The page container now sets `leading-[normal]`; measured: label 16, search 46, heading 17, columns 420 high. The base 1.5 comes from outside this page; other screens will meet the same gap |

## 4. Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 4.1 | Toggle group: inline, gap 2, padding 4, radius 12, `panel` fill, 1 px `line` border | `div[role=group]` | default-390.png (169 x 54, radius 12, padding 4) | default-1440.png | default-1440-dark.png | pass, with one allowed difference: 54 high, not 46 (see 9.1) |
| 4.2 | Toggle button: icon 16 + label, gap 6, padding 0 12, radius 8, 14 px 600; the active one is `surface` with `ink` text and `0 1px 2px` shadow, the other transparent with `muted` text | `button[aria-pressed]` | default-390.png | vList-1440.png (List active), default-1440.png (Board active) | default-1440-dark.png | pass (WP03's `segmented` tabs; 44 high, 71 wide, radius 8, padding 0 12); button height is an allowed difference (9.1) |
| 4.3 | Toggle order: List then Board; icons: three lines (List), three bars (Board) | the two `button`s, `svg` | default-390.png | default-1440.png | default-1440-dark.png | pass |
| 4.4 | The toggle shows on a phone too | not under `tl-only-d` | default-390.png | n/a | default-390-dark.png | pass (the built page had none; added) |
| 4.5 | Search input: radius 10, 1 px `line`, `surface`, padding 11 / 12, 15 px, min-height 46, no placeholder | `input#app-search` | default-390.png (358 x 46, radius 10, padding 11 12) | default-1440.png | default-1440-dark.png | pass (WP03's `Input`; 46 high, as the design) |
| 4.6 | Checkbox: 18 x 18, margin 0, `accent` accent colour, label 14 px, gap 10 | `input#app-closed` | default-390.png (ticked), closedHidden-390.png (unticked) | default-1440.png, closedHidden-1440.png | default-1440-dark.png | pass; the box is native, so unticked in the dark theme it draws white (the source's native checkbox does the same) |
| 4.7 | Board column: `panel`, radius 12, padding 12, gap 10, header with the status (14 px bold) left and the count right | `section[aria-label]` | n/a | default-1440.png (221 wide, radius 12, padding 12) | default-1440-dark.png | pass |
| 4.8 | Mini card: 1 px `line`, radius 10, padding 12, `surface`, gap 6, title link / company / chips | card `div` | n/a | default-1440.png (radius 10, padding 12) | default-1440-dark.png | pass; the card also carries the source line and the status menu (9.3, 9.4) |
| 4.9 | `chip` pill: 4 / 10 padding, radius 999, 12 px, `chip` fill, `muted` text, 500 | "Score 76" `span` | n/a | default-1440.png (23 to 26 high, 4 / 10 padding, 12 px 500) | default-1440-dark.png | pass |
| 4.10 | Score chip shows "Score N" and is left out when a job has no analysis | "Score 76" | n/a | default-1440.png | default-1440-dark.png | pass (no value is invented); the value reads 0.44 in the mock (9.7) |
| 4.11 | Empty column tile: 80 high, radius 12, 1 px `line`, `panel` with a 16 px dotted `patternLine` pattern, 12 padding; inside, a `surface` pill with radius 10, 8 / 12 padding, "Drag a job here" | `div` with `radial-gradient` | n/a | default-1440.png (Closed column) | default-1440-dark.png | pass (see 7.5 for drag) |
| 4.12 | List row: 1 px `line`, radius 12, padding 12 / 14, `surface`, title over "Company · score N" at the left, chip at the right, gap 12 | row `a` | vList-390.png (radius 12, padding 12 14) | vList-1440.png | vList-390-dark.png | pass; the row also carries the source line (9.3); the chip is the status menu (9.4) |
| 4.13 | Row chip text: "Saved" / "Applied [date]" / "Next: [date]" / "Rejected" / "Discarded: salary" | row chip `span` | vList-390.png | vList-1440.png | vList-390-dark.png | closed (v0-15) for "Rejected" and "Discarded: [reason]": the chip shows the translated reason from `Job.discard_reason`, which persists across reloads; an unknown or free-text reason reads "Discarded". open: "Saved", "Applied [date]" and "Next: [date]" have no date field, so the chip keeps the plain status name |
| 4.14 | "+ Add a job from anywhere": `surface`, `ink`, 1 px `line`, radius 8, 9 / 14 padding, 14 px 600, min-height 40, links to AddJob | `a[href=AddJob.dc.html]` | n/a | n/a | n/a | open: decided, hidden until AddJob ships: AddJob has no built route (out of scope for v0, spec line 214) and the PRD wins (maintainer decision for Today, 2026-12-04). Not drawn; the toolbar lays out so that the link can join the row |
| 4.15 | Job card look and source tag | Today's card, not this page | n/a | n/a | n/a | closed (WP15): WP07's job card is in the integrated build. This page builds its own mini card and row from the source; the source line is the shared `SourceBadge`, whose look WP07 replaces with its `SourceTag`. closed (WP15): the board and list now use WP07's `SourceTag`; the label-in-name exemption is gone |

## 5. Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 5.1 | Page text `ink` (`text-text`), background `bg` | root `div` | default-390.png | default-1440.png | default-1440-dark.png | pass |
| 5.2 | Columns and the toggle group: `panel`; cards, rows, input, drag pill: `surface`; borders `line` (`border-border`) | `{{panel}}`, `{{surface}}`, `{{line}}` | default-390.png | default-1440.png | default-1440-dark.png | pass |
| 5.3 | Description, company, counts, inactive toggle: `muted`; chips: `chip` fill, `muted` text; drag tile pattern `patternLine` | `{{muted}}`, `{{chip}}`, `{{patternLine}}` | default-390.png | default-1440.png | default-1440-dark.png | pass (every colour is a `colors.css` variable; no literal) |
| 5.4 | Contrast of the text pairs this page draws (muted on chip, panel, surface and bg; text on surface and panel), both themes | WCAG 1.4.3 | n/a | n/a | n/a | pass (`applications-a11y.test.tsx`, real token values, >= 4.5:1) |
| 5.5 | Tokens the page needs and `colors.css` lacks | none | n/a | n/a | n/a | pass (none; no `open: token (WP10)`) |

## 6. States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 6.1 | `vBoard`: board columns on desktop, grouped sections on a phone | `sc-if vBoard` | default-390.png | default-1440.png | default-1440-dark.png, default-390-dark.png | pass |
| 6.2 | `vList`: grouped sections | `sc-if vList` | vList-390.png | vList-1440.png | vList-1440-dark.png, vList-390-dark.png | pass |
| 6.3 | Show closed ticked (the source's static `checked`): the Closed column (board) or group (list) shows its cards | `input#app-closed` `checked` | default-390.png | default-1440.png | default-1440-dark.png, default-390-dark.png | pass (the default; compared with the reference) |
| 6.3b | Show closed unticked: the board keeps an empty Closed column with the drag tile, the list drops the group | the same checkbox | closedHidden-390.png | closedHidden-1440.png | closedHidden-1440-dark.png | pass |
| 6.4 | Empty column: dotted tile with "Drag a job here" | Offer column, count 0 | n/a | default-1440.png (Closed) | default-1440-dark.png | pass |
| 6.5 | A search with no matches (not in the source) | built from the same tokens | noMatches-390.png | noMatches-1440.png | noMatches-1440-dark.png | pass (the page's existing empty state; native look) |
| 6.6 | The status menu open (not in the source) | built from the language menu's panel (radius 14, `line` border, 6 padding) | statusMenu-390.png | statusMenu-1440.png | statusMenu-1440-dark.png | pass |

## 7. Interactions

Each row has a step in `web/e2e/design/interactions/applications.spec.ts` (both widths unless the step says desktop only).

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 7.1 | `goList` / `goBoard`: the toggle switches the view; the pressed one is active | `onClick={{goList}}`, `{{goBoard}}`, `aria-pressed` | vList-390.png | vList-1440.png | vList-1440-dark.png | pass (the step checks `aria-selected` on both tabs) |
| 7.2 | The chosen view persists on the next visit | the page's existing behaviour (T085, `localStorage`) | n/a | n/a | n/a | pass (step "the chosen view is kept on the next visit") |
| 7.3 | Search filters by company or title | `input#app-search` | noMatches-390.png | noMatches-1440.png | noMatches-1440-dark.png | pass |
| 7.4 | Show closed reveals and hides the closed applications | `input#app-closed` | default-390.png, closedHidden-390.png | default-1440.png, closedHidden-1440.png | closedHidden-1440-dark.png | pass |
| 7.5 | Drag a job to another column | the description and the drag tile say "Drag a job..."; the source's state object has no drag handler | n/a | n/a | n/a | open: maintainer decision 2026-12-04, drag-and-drop in a follow-up; the menu moves cards and stays as the keyboard alternative. The text stays as the design has it. The step is `test.fixme` |
| 7.6 | Move a job to another status with the status menu (the product's control; the source's chip is a label) | built from the chip | statusMenu-390.png | statusMenu-1440.png | statusMenu-1440-dark.png | pass (steps: board, desktop only; grouped list, both widths) |
| 7.7 | A job's title opens its detail page | `a[href=JobDetail.dc.html]` | n/a | n/a | n/a | pass (step "a card's title opens the job's detail page") |
| 7.8 | Hover and focus styles | none declared in the source | n/a | n/a | n/a | pass (only the browser focus ring on the source's controls; ours is the `accent-text` ring the primitives use) |
| 7.9 | "+ Add a job from anywhere" opens AddJob | `a[href=AddJob.dc.html]` | n/a | n/a | n/a | open: decided, not a gap: the PRD wins and the link stays hidden until AddJob ships (maintainer decision for Today, 2026-12-04; see 4.14). The step is `test.fixme` |

## 8. Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 8.1 | Transitions and animation | none declared on this page | n/a | n/a | n/a | pass (none) |

## 9. Allowed differences

| # | Item | Reason | Result |
|---|------|--------|--------|
| 9.1 | Toggle buttons are 44 px high (design 36), so the group is 54 (design 46) | Maintainer rule: every button is at least 44 | allowed |
| 9.2 | "+ Add a job from anywhere" is not drawn | Maintainer decision (2026-12-04, for Today): the PRD wins, so the link stays hidden until AddJob ships; AddJob is out of scope for v0 and has no route (4.14) | decided |
| 9.3 | A source line (the shared `SourceBadge`: name link, attribution, last checked) on every card and row; the design draws none | Product rule: every job shown discloses its source (AGENTS.md; FR-035). FR-012: the look is kept, the line added. Open: the source-tag look lands at consolidate (WP07) | allowed |
| 9.4 | The status chip is a menu button with a chevron (design: a label); the board card gains a status chip next to "Score N" | The move control no render shows (T082; R8). Built from the design's chip, so it looks native. Its hit area is 44 px high through negative margins (design chip 23 to 26 high); the layout is the design's | allowed |
| 9.5 | The title link of a card and of a row is 44 px high through padding and negative margins; the checkbox label is 44 high (design 36) | Standing rule: design look wins, tap area as large as fits. Boxes measured: card title link 44 high, row text link 44 (layout 38), status menu 44 (chip 23 to 26), checkbox label 110 x 44. Real hit areas measured with `elementFromPoint` along the centre line in 1 px steps (interaction step "tap areas", every card and row): all 44 of 44 px hittable. Before the fix: card title link 37 of 44 (the company line painted over it), card status trigger 40 of 44 and row text link 40 of 44 (the source line covered them). Fix: `relative` on the card title link and on the row link so later siblings do not paint over them, and a 4 px (card) / 3 px (row) top margin on the source line so its own 44 px link and the 44 px trigger or link no longer overlap. Mutations that fail the step: no `relative` on the card title or the row link; no margin on the card or the row source line | allowed |
| 9.6 | A scope line under the search row ("Searches only the applications already loaded on this page.") | T084 step 2: the list is fetched at the API's 100-job ceiling, and a search over it must say so. Native look (13 px `muted`); wired to the input with `aria-describedby` | allowed |
| 9.7 | Scores read 0.44, 0.55... in the built mock; the design has 76, 82... | `api-mock/fixtures` gives fractions, but `analysis.v1.json` says an integer 0 to 100. The page prints the value as it receives it; a real API value (76) shows as "Score 76". The mock is not mine to edit | allowed (mock data) |
| 9.8 | The reference's fifth column is clipped at the right edge | The source says `flex: 1 1 200px` with a 1152 px row, which fits five columns (221 each); the reference capture has them 224 wide. The source wins | allowed |
| 9.9 | Counts are read as "Saved 1" (no word "applications") | The design shows the bare number; the heading's name is the status and the count | allowed |
| 9.10 | The page's own container (1200 px, 32 / 24 padding) is built in `ApplicationsView` | The shell's `<main>` has no container; every page draws its own | allowed |

## Backend and mock gaps (for the handover)

1. Row chip and board chip: application date and next-step date are not in `Job` or the status endpoints (4.13). The discard reason is (`Job.discard_reason`).
2. Fractional scores in the mock (9.7).

## v0-15 screenshot pass

Captures in `docs/design/screenshots/v0-15/<screen>/` (390 and 1440 px, light and dark). Applications: `default` (board with five columns, Closed holds Rejected and "Discarded: Salary too low"), `vList`, `closedHidden` (empty Closed column with the drag tile): pass. The board chip for a discarded job with a reason wraps to two lines in the narrow column: not settled by the source.

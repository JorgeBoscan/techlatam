# Quality `/{locale}/quality`

Source: none. No render draws this page (v1-35 spec C-005): it is built from the design system (`docs/design/design-system.md`) and from the pieces of the pages it borrows from: the `surface` card and the 44 px divided row of the Coverage page (`web/src/app/[locale]/(public)/coverage/coverage-card.tsx`, from `Country.dc.html` "Companies hiring the most"), and the title block of Sources (`Sources.dc.html`, via `PageTitleBlock`). Built route: `/en/quality` (also `/es/quality`, `/pt/quality`). Evidence: `web/e2e/design/out/quality/`. The row names `Sources.dc.html` / `Sources.png` only because the screenshot tool needs a file to hold it to (the nearest public aggregate page with a title block and `surface` cards, as `rows/root.ts` does with NotFound); nothing below is read from it. Coverage has no `.dc.html` of its own.

Evidence names: `d390`, `d1440`, `d390D`, `dDark` = `default-390.png`, `default-1440.png`, `default-390-dark.png`, `default-1440-dark.png`; `es…` and `pt…` the same with that state's prefix.

## 1. Shell

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 1 | Public header and footer as on every public page; the footer is unchanged (no Quality link in it: workspace decision 2026-12-18, the pt footer would gain a row at 390 px); the page is reached from the Coverage page | `Shell.md` footer | d390, pt390 | d1440 | d390D, dDark | pass (images 2026-12-18: footer as on every page, en, es, pt) |
| 2 | Breadcrumb "Home / Quality", `muted` 14 px, link underlined in the accent-text colour | `Country.dc.html` breadcrumb, `Breadcrumbs` | d390 | d1440 | d390D, dDark | pass (images 2026-12-18: default, es, pt) |

## 2. Layout

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 3 | Column max 1200, padding 24/16 (40/24 from 641 px), gap 24 between blocks | design system (page frame), `PageMain` | d390 | d1440 | d390D, dDark | pass (images 2026-12-18) |
| 4 | Order: title block, invented-jobs note card, four cards (Parser, Eligibility, Ranking, AI re-ranking vs rules), measured line, Releases, README link | spec FR-007, plan IC-02; v1-66 FR-004 (AI card after Ranking) | d390 | d1440 | d390D, dDark | pass (images 2026-12-25: in both states the order is Parser, Eligibility, Ranking, AI card, measured line, Releases, README link) |
| 5 | No horizontal page scroll from 360 px, in en, es and pt | responsive rule | d390, es390, pt390 | n/a | d390D | pass (images 2026-12-18; `e2e/specs/quality.spec.ts`) |
| 6 | From 641 px a card has a header row (Metric, Current, Change, History) over rows in four columns; at 390 px each row stacks: name and current value on the first line, change and history on the second | Coverage row pattern, phone stacking | d390 | d1440 | d390D, dDark | pass (images 2026-12-18; `interactions/quality.spec.ts`) |

## 3. Typography

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 7 | H1: display font 700, 30 px (40 from 641 px), 1.1, -0.02em; lead 17 px / 1.6 `muted`, max 820 wide | `Sources.dc.html` title block, `PageTitleBlock` | d390 | d1440 | d390D, dDark | pass (images 2026-12-18) |
| 8 | Card heading: display font 700, 18 px, 1.2, -0.01em; card note 14 px / 1.6 `muted`; rows 14 px; values 600 | design system, `CARD_HEADING_CLASS`, Coverage rows | d390 | d1440 | d390D, dDark | pass (images 2026-12-18) |

## 4. Components

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 9 | Cards: `surface` fill, 1 px `border`, radius 18, padding 16 (24 from 641 px), no shadow; the note is the same card | design system (cards), `CARD_CLASS` | d390 | d1440 | d390D, dDark | pass (images 2026-12-18) |
| 10 | Rows: at least 44 px high, 1 px `border` divider; "name · metric" with the metric in `muted` | Coverage `ROW_CLASS` | d390 | d1440 | d390D, dDark | pass (images 2026-12-18) |
| 11 | The change is an arrow, a signed one-decimal value in points and a word (Better, Worse); "No change" in `muted`; "—" with a hidden "No earlier release" when there is no earlier value. Color (accent-text, danger) only repeats it | accessibility rule (not by color alone) | d390 | d1440 | d390D, dDark | pass (images 2026-12-18; unit and `interactions/quality.spec.ts`) |
| 12 | Sparkline: inline SVG 96 x 28, `stroke="currentColor"` in accent-text, a dot on the newest value; `role="img"` with a text alternative listing the first value, each change and the last release | accessibility rule, colors rule | d390 | d1440 | d390D, dDark | pass (images 2026-12-18; unit and `interactions/quality.spec.ts`) |
| 13 | Releases: a wrapped list of chips, `chip` fill, 13 px `muted`; `make eval` in a `code` chip; the README link at least 44 px high, accent-text, underlined | design system (chips, targets) | d390 | d1440 | d390D, dDark | pass (images 2026-12-18; `e2e/specs/quality.spec.ts` touch targets) |

## 5. Tokens

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 14 | Only `colors.css` variables; both themes readable (text, muted, border, surface, accent-text, danger); no new variable | `web/AGENTS.md` colors rule, `npm run check:colors` | d390 | d1440 | d390D, dDark | pass (images 2026-12-18, light and dark) |

## 6. States

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 15 | `default` (en), `es`, `pt`: every metric of the newest release in all three languages, numbers formatted for the locale (`96,3 %` in es, `96,3%` in pt) | spec SC-003 | d390, es390, pt390 | d1440, es1440, pt1440 | d390D, dDark, es390D, pt390D | pass (images 2026-12-18) |
| 16 | A metric with no value (Red flags, unknown share) shows "—" and an empty history; a metric with no earlier release (Caribbean) shows "—" and a single dot | loader contract (missing field is null) | d390 | d1440 | d390D, dDark | pass (images 2026-12-18; unit) |
| 17 | No "coming soon" text (the "AI vs algorithm" block v1-35 left out is the AI card of section 10) | spec (v1-35 AC 4 delivered by v1-66) | d390 | d1440 | n/a | pass (images 2026-12-25: no "coming soon" text in either state) |

## 7. Interactions

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 18 | The Coverage page links to this page (right after its update line, a 44 px accent-text underlined link, in every language and in its empty state) | spec FR-008, `Coverage` header | n/a | n/a | n/a | `interactions/quality.spec.ts`, `coverage/page.test.tsx` |
| 19 | A sparkline's text alternative names its releases and values | accessibility rule | n/a | n/a | n/a | `interactions/quality.spec.ts` |
| 20 | The change reads as words and an arrow, not by color alone | accessibility rule | n/a | n/a | n/a | `interactions/quality.spec.ts` |
| 21 | The rows stack on a phone and sit in one line from 641 px | Coverage phone pattern | n/a | n/a | n/a | `interactions/quality.spec.ts` |

## 8. Motion

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 22 | none (no transitions, no animation) | n/a | n/a | n/a | n/a | pass |

## 10. AI card (v1-66)

Source for every row: no render draws it; it is built from this page's own `QualityCard` styles (`CARD_CLASS`, `CARD_HEADING_CLASS`, the header row, the 44 px divided row, `ChangeCell`) and the DECISIONS row of 2026-12-24 (v1-66, item 7). Two states, from the build's `evals/*.json`: empty (the newest release has no `ai_ranking`: a build before the recording) and filled (after the recording lands). Evidence names as above; take the set once per state.

| #   | Item | Source | 390 | 1440 | Dark | Result |
| --- | ---- | ------ | --- | ---- | ---- | ------ |
| 23 | One card right after Ranking, the same `surface` card, radius, padding and gap as the other cards; heading "AI re-ranking vs rules" (en) as an `h2` in the card heading style | `QualityCard`, `CARD_CLASS`, `CARD_HEADING_CLASS` | d390, es390, pt390 | d1440, es1440, pt1440 | d390D, dDark | pass (images 2026-12-25: same surface card, h2 heading, right after Ranking) |
| 24 | Empty state: the same card with the heading and the one line "No AI comparison recorded." in `muted` 14 px; no header row, rows, note or footer | spec FR-004, DECISIONS v1-66 item 7 | d390, es390, pt390 | d1440, es1440, pt1440 | d390D, dDark | pass (images 2026-12-24: empty state at 390 and 1440, light and dark) |
| 25 | Filled, from 641 px: note 14 px / 1.6 `muted`, a header row "Metric, Rules, AI, Difference" (13 px `muted`, hidden from assistive technology), then one 44 px divided row per persona and metric: name and metric, rules %, AI %, difference; values 600; percentages formatted for the locale as in the other cards | `QualityCard` header and rows | n/a | d1440, es1440, pt1440 | dDark | pass (images 2026-12-25, 1440: muted note, header row Metric, Rules, AI, Difference, one row per line, columns aligned) |
| 26 | Filled, phone (up to 640 px): each row stacks, name and difference on the first line, "Rules: x %" and "AI: y %" with muted, semibold labels on the second; no horizontal page scroll from 360 px in en, es and pt (long es and pt strings wrap) | `QualityCard` phone stacking, responsive rule | d390, es390, pt390 | n/a | d390D | pass (images 2026-12-25, es 390 dark: name and difference on the first line, "Reglas: x %" and "IA: y %" with muted, semibold labels on the second) |
| 27 | The difference is an arrow, a signed one-decimal value in points and a word (Better when the AI is above the rules, Worse when below); "No change" in `muted` when equal; the color only repeats it; each figure and the difference carry a screen-reader label (Rules, AI, Difference) | accessibility rule, `ChangeCell` | d390 | d1440 | d390D, dDark | pass (images 2026-12-25: green arrow, "+5,6 pts Mejor"; "No change" or "Sin cambio" when equal; unit tests) |
| 28 | Footer line (14 px, `text`): "US$0.0016 per ranking request, failed calls included · GPT Luna · recorded Dec 25, 2026" (es and pt: US$0,0016, and the same words in their language); "on the test set" after "per ranking request" when the cost is not from the real-size recording; a `muted` line "Recorded against earlier rules." only when the recording's pool is not today's | spec FR-004, DECISIONS v1-66 item 4 | d390, es390, pt390 | d1440, es1440, pt1440 | d390D, dDark | pass (images 2026-12-25: en one line at 1440; es wraps cleanly at 390) |
| 29 | Aggregates only: no job id, title, link or model reason in the card; no new color, font or component style (only `colors.css` variables) | spec C-004, `web/AGENTS.md` colors rule, `npm run check:colors` | d390 | d1440 | d390D, dDark | pass (images 2026-12-25: no job data, only existing tokens; unit test) |
| 30 | The card's heading is reachable and, when filled, its rows read as words and stack on a phone | accessibility rule | n/a | n/a | n/a | pass (`interactions/quality.spec.ts`, 2026-12-25: empty and filled, phone and desktop) |

## 9. Allowed differences

- No render exists: every row is judged against the design system and the Coverage and Sources pieces named above, not against `Sources.png`; the reference image is only compared for the page frame, header, card look and footer.
- Region names ("LATAM") and persona names are labels from the translation file, not copied from a render.

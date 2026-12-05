# FAQ and How it works (no design file)

`/faq` and `/how-it-works` have **no `.dc.html`** (FR-011). They are built from the design system so they look native: the shared shell, the page frame, the title block, the cards and the buttons of the designed pages. There is nothing to compare against, so this checklist records only what is shared. The design tool's guard wants a design file and a reference image on every row, so `rows/faq.ts` names `Sources.dc.html` and `Sources.png`, the designed page whose title block and cards these pages reuse; the images are evidence of the shared look only.

Built routes: `/en/faq` (default), `/en/how-it-works` (state `howItWorks`), `/es/faq` (`es`), `/pt/how-it-works` (`pt`). Evidence: `web/e2e/design/out/faq/`. Evidence names: `d390`, `d1440`, `d390D`, `dDark` for the default state; `h…`, `e…`, `p…` for `howItWorks`, `es`, `pt`.

The shell is WP02's and reaches this lane at consolidate (`closed (WP15): WP02's shell is in the integrated build`). Fonts fall back until v0-10 merges (`closed (WP15): fonts load, v0-10 merged`).

## Shell

| # | Item | Source (shared pattern) | 390 | 1440 | Dark | Result |
|---|------|-------------------------|-----|------|------|--------|
| 1 | Public header and footer as in NotFound.md rows 1 to 9b | `header`, `footer` | d390 | d1440 | d390D, dDark | closed (WP15): WP02's shell is in the integrated build |

## Layout

| # | Item | Source (shared pattern) | 390 | 1440 | Dark | Result |
|---|------|-------------------------|-----|------|------|--------|
| 2 | Page frame: max 1200, padding 40/24 (24/16 at 390), column gap 24 | `main.tl-main` of every designed page | d390 | d1440 | d390D, dDark | pass |
| 3 | Title block max 820, gap 10; How it works has the 12 px eyebrow (700, uppercase, .08em, `accentText`) above the h1 | Sources title block, Country stat eyebrow | h390 | h1440 | h390D, hDark | pass |
| 4 | How it works: five step cards in a `minmax(260px, 1fr)` grid, then two cards (`flex: 1 1 280px`), then the two buttons | Sources note cards | h390 | h1440 | h390D, hDark | pass |
| 5 | FAQ: eight disclosure cards in a column, max 820, gap 12 | Sources title block width | d390 | d1440 | d390D, dDark | pass |

## Typography and components

| # | Item | Source (shared pattern) | 390 | 1440 | Dark | Result |
|---|------|-------------------------|-----|------|------|--------|
| 6 | h1 40 px (30 at 390) Space Grotesk 700, 1.1, -0.02em; lead 17 px / 1.6 `muted` | Sources h1 and lead | d390 | d1440 | d390D, dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 7 | Card titles 18 px / 700 (h2); card text 15 px / 1.6 `muted` | Sources note cards | h390 | h1440 | h390D, hDark | pass |
| 8 | Cards: `surface`, 1 px `line`, radius 18, padding 24 (16 at 390) | `.tl-card` | h390 | h1440 | h390D, hDark | pass |
| 9 | FAQ question: 17 px / 600, a native `details` with a 44 px summary; the answer 15 px / 1.6 `muted`; **no native disclosure marker**, as every design file hides it (`details summary{list-style:none}`); the summary stays keyboard-focusable and toggles with Enter and Space (focus ring `accentText`) | landing FAQ pattern, `details summary{list-style:none}` | d390 | d1440 | d390D, dDark | pass: `interactions/faq.spec.ts` (list style none; Enter opens, Space closes) |
| 10 | Buttons "Continue with Google" (primary) and "Connect your AI assistant" (secondary): radius 12, padding 13/20, 15 / 600, min height 48 | Country CTA buttons | h390 | h1440 | h390D, hDark | pass |
| 11 | Links in "Keep reading": 15 px / 600, `accentText`, 44 px tall | link colour of the designs | h390 | h1440 | h390D, hDark | pass |

## Tokens

| # | Item | Source (shared pattern) | 390 | 1440 | Dark | Result |
|---|------|-------------------------|-----|------|------|--------|
| 12 | `bg`, `surface`, `ink`, `muted`, `line`, `accent`, `accentText` in light and dark | the designs' `renderVals` | d390 | d1440 | d390D, dDark | pass |

## States

| # | Item | Source (shared pattern) | 390 | 1440 | Dark | Result |
|---|------|-------------------------|-----|------|------|--------|
| 13 | Spanish and Portuguese: longer text, no overflow at 390 | `es`, `pt` states | e390, p390 | e1440, p1440 | e390D, pDark | pass |

## Interactions

| # | Item | Source (shared pattern) | 390 | 1440 | Dark | Result |
|---|------|-------------------------|-----|------|------|--------|
| 14 | A question opens and closes (native `details`; works with JavaScript off) | landing FAQ | n/a | n/a | n/a | pass: `interactions/faq.spec.ts` |
| 15 | "Questions and answers" goes to the FAQ; "Connect your AI assistant" goes to `/connect` (the old `/connect-ai` link had no page) | links and buttons | n/a | n/a | n/a | pass: `interactions/faq.spec.ts` |

## Motion

| # | Item | Source (shared pattern) | 390 | 1440 | Dark | Result |
|---|------|-------------------------|-----|------|------|--------|
| 16 | None | none in the designs outside the landing | n/a | n/a | n/a | pass |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | No design to compare against: the images are evidence of the shared look only | FR-011 | Edge case in the spec |
| A2 | Source fonts load from Google Fonts | FR-012 | Self-hosted by v0-10 |

# Sources

Source: `docs/design/pages/Sources.dc.html`. Built route: `/en/sources` (states `es` and `pt` for the longer text). Evidence: `web/e2e/design/out/sources/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Sources.png`; the built `default` images were compared with them side by side at 390 and 1440, light and dark.

Evidence names: `d390`, `d1440`, `d390D`, `dDark` = `default-390.png`, `default-1440.png`, `default-390-dark.png`, `default-1440-dark.png`; `e…` and `p…` for `es` and `pt`.

The shell is WP02's and reaches this lane at consolidate (`closed (WP15): WP02's shell is in the integrated build`). Fonts fall back until v0-10 merges (`closed (WP15): fonts load, v0-10 merged`).

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Public header and footer as in NotFound.md rows 1 to 9b | `header`, `footer` | d390 | d1440 | d390D, dDark | closed (WP15): WP02's shell is in the integrated build |
| 2 | `menuOpen` (phone drawer) | `sc-if {{menuOpen}}` | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build; covered by rows/shell.ts |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 3 | Main padding 40/24 (24/16 at 390); one column, gap 24 | `main.tl-main`, `div ... gap:24px` | d390 | d1440 | d390D, dDark | pass |
| 4 | Title block max 820, gap 10 | `div ... max-width:820px; gap:10px` | d390 | d1440 | d390D, dDark | pass |
| 5 | Table card full width; on a phone the table scrolls sideways **inside the card** and the page does not scroll | `div style="overflow-x:auto"` around the card | d390 | d1440 | d390D, dDark | pass (spec measures the scroll box); the design puts `overflow-x:auto` outside the card, which lets the table spill past the card border, so it is inside the card here (spec text: "scrolling sideways inside the card") |
| 6 | Three note cards in one `flex-wrap` row, gap 16, each `flex: 1 1 260px`: three across at 1440, stacked at 390 | `div style="display:flex; flex-wrap:wrap; gap:16px"` | d390 | d1440 | d390D, dDark | pass |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 7 | h1 "Where our jobs come from": Space Grotesk 700, 40 px (30 at 390), 1.1, -0.02em | `h1.tl-h1` | d390 | d1440 | d390D, dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 8 | Lead 17 px / 1.6 `muted`: "We only use sources whose terms allow it. Every job links to the page it came from, and we never republish full descriptions." | `p` | d390 | d1440 | d390D, dDark | pass (design wording used in en, translated in es and pt) |
| 9 | Table head 13 px `muted`, bold (th), padding 10/12, 1 px `line` bottom border | `tr style="font-size:13px; color:{{muted}}"`, `th` | d390 | d1440 | d390D, dDark | pass |
| 10 | Table rows: source name 600 weight, type pill, credit 14 px; cell padding 12; 1 px `line` bottom border | `td` | d390 | d1440 | d390D, dDark | pass |
| 11 | Type pill: inline-flex, radius 999, padding 4/10, 12 px / 500, `chip` fill, `muted` text; "Company job boards" or "Job board" | `span style="border-radius:999px; padding:4px 10px; background:{{chip}}"` | d390 | d1440 | d390D, dDark | pass |
| 12 | Note card titles 18 px / 700 Space Grotesk; bodies 14 px / 1.6 `muted` | `h2`, `p` | d390 | d1440 | d390D, dDark | pass; closed (WP15): fonts load, v0-10 merged |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 13 | Cards: `surface`, 1 px `line`, radius 18, padding 24 (16 at 390) | `.tl-card` | d390 | d1440 | d390D, dDark | pass |
| 14 | Columns: Source, Type, **Coverage ("[N] companies" / "[N] jobs")**, How we credit it | `thead` | d390 | d1440 | d390D, dDark | open: ships without it (maintainer decision 2026-12-04): a follow-up mission adds the counts; see Backend gaps. The built table has Source, Type and How we credit it |
| 15 | Credit column wording per source as the design: "Links to the employer's posting" for the company job boards; '"via Get on Board", apply there', '"via Himalayas", its apply link', "Link back to Remote OK", "Credit and link kept", "Link back to Arbeitnow" | `td` | d390 | d1440 | d390D, dDark | pass (unit test asserts it) |
| 16 | Three note cards: "Refreshed daily", "What we do not use", "Remove my company" with the design wording; no fourth card | the three cards | d390 | d1440 | d390D, dDark | pass. The old "The rules we apply to every job" card is not in the design and was removed (allowed difference A2) |
| 17 | "Request removal": secondary button, `surface`, `line` border, `ink`, radius 8, padding 9/14, 14 / 600; drawn 40 px, built 44 | `a` in the third card | d390 | d1440 | d390D, dDark | pass; allowed difference A3 |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 18 | `surface`, `line`, `chip`, `muted`, `ink` in light and dark | script `renderVals` | d390 | d1440 | d390D, dDark | pass |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 19 | Spanish and Portuguese: pills do not wrap, the table scrolls inside its card, no page scroll | `es`, `pt` states | e390, p390 | e1440, p1440 | e390D, pDark | pass |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 20 | "Request removal" behaves as the current code does: a `mailto:` link to the removal contact (the design links to the Legal "Remove my company" tab, which has no page) | `a href="Legal.dc.html"` | n/a | n/a | n/a | pass: `interactions/sources.spec.ts`. Decided 2026-12-04 (maintainer): it stays a `mailto:` link, no page is built |
| 21 | The table scrolls sideways inside its card on a phone | `overflow-x:auto` | n/a | n/a | n/a | pass: `interactions/sources.spec.ts` |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 22 | No transitions or animations declared | none in the source | n/a | n/a | n/a | pass |

## Backend gaps

- **Sources, "Coverage" column** (`[N] companies`, `[N] jobs`): there is no public per-source count (no API field, no fixture; `web/fixtures` has countries only). The column is not built and nothing is faked. **Decision 2026-12-04 (maintainer): Sources ships without the column; it stays open and a follow-up mission adds the counts.** To build it, the backend needs a public aggregate of companies or jobs per source (aggregates only, F19).

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | The table lists the 12 sources of PRD §8.1 (seven company job boards, five job boards), not the design's eight rows | Placeholder data / PRD §8.1 | The page follows the PRD list; no logos, no outbound links to the boards (`sources-data.ts`) |
| A2 | The rules card ("The rules we apply to every job") is gone | Design binding for content | The design has three note cards; its lead and credit column carry the same two rules (link to the source, no republished descriptions) |
| A3 | "Request removal" is built 44 px tall (drawn 40) | Maintainer decision 2026-12-04 (buttons at least 44 px) | Touch target; everything else matches |
| A4 | Source fonts load from Google Fonts | FR-012 | Self-hosted by v0-10 |

# Countries

Source: `docs/design/pages/Countries.dc.html`. Built route: `/en/countries` (states `es` and `pt` for the longer text). Evidence: `web/e2e/design/out/countries/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Countries.png` (row field `reference`); the built `default` images were compared with them side by side at 390 and 1440, light and dark.

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `d390D` = `default-390-dark.png`, `dDark` = `default-1440-dark.png`; `e…` and `p…` are the same for the `es` and `pt` states; `l…` and `n…` are the same for the `live` (`live-390.png`…) and `liveNoNumbers` states (v1-67).

The shell (header, footer) is WP02's and reaches this lane only at consolidate; the evidence shows the old shell. Shell rows are `closed (WP15): WP02's shell is in the integrated build`. Fonts fall back until v0-10 merges: typography rows are marked `closed (WP15): fonts load, v0-10 merged` where a size or line height depends on the face.

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Public header and footer as in NotFound.md rows 1 to 9b | `header`, `footer` | d390 | d1440 | d390D, dDark | closed (WP15): WP02's shell is in the integrated build |
| 2 | Active nav item "Countries" is 600 `ink` | `nav` | n/a | d1440 | dDark | closed (WP15): WP02's shell is in the integrated build |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 3 | Main: max 1200, centred, padding 40/24 (24/16 at 390): content starts x=144 at 1440, h1 top y=113 | `main.tl-main` | d390 | d1440 | d390D, dDark | pass |
| 4 | One column, gap 20: h1, lead, grid | `div style="display:flex; flex-direction:column; gap:20px"` | d390 | d1440 | d390D, dDark | pass |
| 5 | Tile grid: `repeat(auto-fill, minmax(240px, 1fr))`, gap 12: four across at 1440, one column at 390 | `div style="display:grid; ... minmax(240px,1fr); gap:12px"` | d390 | d1440 | d390D, dDark | pass (interaction spec measures the 12 px gap) |
| 6 | Tile order is the app's (eligible jobs descending), not the design's alphabetical placeholder list | `<a>` repeated | d390 | d1440 | d390D, dDark | allowed difference A1 |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 7 | h1 "Tech jobs by country": Space Grotesk 700, 40 px (30 at 390), line height 1.1, -0.02em | `h1.tl-h1` | d390 | d1440 | d390D, dDark | pass for size, weight, line height; closed (WP15): fonts load, v0-10 merged (Space Grotesk not loaded) |
| 8 | Lead: 16 px, line height 1.6, `muted` | `p` | d390 | d1440 | d390D, dDark | pass |
| 9 | Tile name: 16 px, bold (`strong`), `ink` | `strong style="font-size:16px"` | d390 | d1440 | d390D, dDark | pass |
| 10 | Tile stats line: 13 px, `muted`, "[N] eligible jobs · [N]% publish salary" with real numbers | `span style="font-size:13px"` | d390 | d1440 | d390D, dDark | pass; closed (WP15): fonts load, v0-10 merged (tile is 80 px tall against 76 in the reference: the fallback face has a taller normal line) |
| 11 | Line height is `normal` where the source sets none | no `line-height` on those elements | d390 | d1440 | d390D, dDark | pass (explicit `leading-[normal]` on the page frame, because the site's base is 1.5) |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 12 | Tile: 1 px `line` border, radius 12, padding 16, column gap 6, **no fill** (the page `bg` shows through; the reference agrees; the spec's "surface" is not what the source draws) | `a style="border:1px solid {{line}}; border-radius:12px; padding:16px; display:flex; flex-direction:column; gap:6px"` | d390 | d1440 | d390D, dDark | pass |
| 13 | Tile text colours: name `ink`, link has no underline, stats `muted` | `text-decoration:none; color:{{ink}}` | d390 | d1440 | d390D, dDark | pass |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 14 | `bg`, `ink`, `muted`, `line` in light and dark | script `renderVals` | d390 | d1440 | d390D, dDark | pass |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 15 | `menuOpen`, `langOpen`: the shell's drawer and language list | `sc-if {{menuOpen}}`, `{{langOpen}}` | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build; covered by rows/shell.ts and rows/not-found.ts |
| 16 | Spanish and Portuguese: longer names and stats lines wrap, no overflow, no page scroll | `es`, `pt` states | e390, p390 | e1440, p1440 | e390D, pDark | pass |
| 16a | `live`: a newer live answer redraws the same tile grid in place (Chile in, Brazil out, order by eligible jobs); a country this build has no page for is the same tile as plain text (no link, no tab stop), same border, radius, padding and colours; no spinner, banner or reserved height | `a style="border:1px solid {{line}}; ..."` repeated; the render has no live state, so tiles are the render's own | l390 | l1440 | l390D, lDark | pass (opened at 390 and 1440, light and dark; `live-lists.spec.ts` measures the text tile against a linked tile) |
| 16b | `liveNoNumbers`: an answer with no country figures swaps the tiles for the "No numbers yet" card, built from the same border, radius and type as a tile; the lead and the coverage link stay | the "No numbers yet" card (built-state card, no render of its own: DECISIONS 2026-12-05) | n390 | n1440 | n390D, nDark | pass (opened at 390 and 1440, light and dark; layout shift 0 measured) |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 17 | A tile opens its country page | `a href="Country.dc.html"` | n/a | n/a | n/a | pass: `interactions/countries.spec.ts` |
| 18 | Tile tap area: the whole tile is the link, 80 px tall | whole `a` | n/a | n/a | n/a | pass |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 19 | No transitions or animations declared | none in the source | n/a | n/a | n/a | pass |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | The tiles are the published countries of the fixture (four today), sorted by eligible jobs, with real numbers, and no "Updated" line (the old page had one; the source has none, so it was removed) | Placeholder data (`[N]`); design binding for content | The design lists 19 alphabetical placeholder tiles |
| A2 | Source fonts load from Google Fonts | FR-012 | The built page self-hosts them (v0-10); until then the fallback face is used |

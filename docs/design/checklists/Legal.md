# Legal (Privacy and Terms)

Source: `docs/design/pages/Legal.dc.html` (the Privacy policy tab is its state). Built routes: `/en/privacy` (default), `/en/terms` (state `terms`), `/es/privacy` (state `es`). Evidence: `web/e2e/design/out/legal/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Legal.png`; the built `default` images were compared with them side by side at 390 and 1440, light and dark.

Evidence names: `d390`, `d1440`, `d390D`, `dDark` = `default-390.png`, `default-1440.png`, `default-390-dark.png`, `default-1440-dark.png`; `t…` for `terms`, `e…` for `es`.

The shell is WP02's and reaches this lane at consolidate (`closed (WP15): WP02's shell is in the integrated build`). Fonts fall back until v0-10 merges (`closed (WP15): fonts load, v0-10 merged`). The design's section bodies are grey placeholders ("Policy text from web/content/legal/privacy.en.md"); the built page renders the real text from `web/content/legal/*.md`.

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Public header and footer as in NotFound.md rows 1 to 9b | `header`, `footer` | d390 | d1440 | d390D, dDark | closed (WP15): WP02's shell is in the integrated build |
| 2 | `menuOpen` (phone drawer) | `sc-if {{menuOpen}}` | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build; covered by rows/shell.ts |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 3 | Main padding 40/24 (24/16 at 390); one column, gap 20: the tab row, then the index and text | `main.tl-main`, `div ... gap:20px` | d390 | d1440 | d390D, dDark | pass |
| 4 | Index beside the text: wrap row, gap 32, top aligned; index `flex: 1 1 200px`, max 240; text `flex: 999 1 560px`, max 760, gap 20 | `div style="display:flex; flex-wrap:wrap; gap:32px; align-items:flex-start"` | d390 | d1440 | d390D, dDark | pass at 1440 (index 240 wide, text 760 wide) |
| 5 | On a phone the index stacks above the text | the 560 px basis wraps | d390 | n/a | d390D | pass (interaction spec measures it) |
| 6 | Each section: column, gap 8, between sections 20 | `section id="lN" style="display:flex; flex-direction:column; gap:8px"` | d390 | d1440 | d390D, dDark | pass (the document is grouped into one `section` per index entry) |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 7 | h1 = the page name ("Privacy policy", "Terms of use"): Space Grotesk 700, 36 px (30 at 390), 1.1, -0.02em | `h1.tl-h1` | d390 | d1440 | d390D, dDark | pass; closed (WP15): fonts load, v0-10 merged. The file's own "# techlatam privacy policy" is not repeated: the h1 is the document title |
| 8 | "Last updated: [date]": 13 px / 1.6 `muted` | `p style="font-size:13px"` | d390 | d1440 | d390D, dDark | pass for the line itself (13 px / 1.6 `muted`, the file's own "Last updated" and its placeholder date). The source continues " · English | Español | Português": built as row 8b |
| 8b | "· English | Español | Português" after the date: the three languages of the same document, plain links in the default link style (accent text, underlined), " · " and " | " as text, the current language marked `aria-current="page"`. Hrefs `/en|es|pt/privacy` or `/terms` to match the current document | `p` after the h1 | d390 | d1440 | d390D, dDark | pass: `legal-page.test.tsx` (hrefs, labels and the " · " separator: both documents in en, privacy in es, terms in pt; only the page's own language link carries `aria-current="page"`: en, es and pt each checked for both documents) and `interactions/legal.spec.ts` (built page, click goes to the Spanish document); the 2026-12-04 review found it missing, now built |
| 9 | Section h2: Space Grotesk 700, 20 px, 1.2, -0.01em; anchor offset 84 px under the sticky header | `h2`, `[id]{scroll-margin-top:84px}` | d390 | d1440 | d390D, dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 10 | Body 14 to 15 px (the spec's range; built 15 px / 1.6 `muted`), strong text in `ink` | spec "Body 14–15 px" | d390 | d1440 | d390D, dDark | pass |
| 11 | Index links: 14 px `muted`, no underline, padding 6/10, block | `nav aria-label="Sections" a` | d390 | d1440 | d390D, dDark | pass: 29 px tall, 46 px for the two-line "4. How the ranking works (profiling)" at 240 px wide (A3) |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 12 | Pill tabs: radius 999, padding 8/14, 16 px (`font: inherit`), min height 40; active = `ink` fill, `ink` border, `bg` text; others `surface` fill, `line` border, `ink` text; gap 8 | `role="tablist"` buttons | d390 | d1440 | d390D, dDark | pass; built 44 px tall (A1). At 390 the four pills wrap into two rows (A2) |
| 13 | Four tabs: Privacy policy, Terms of use, Remove my company, Support | tab labels | d390 | d1440 | d390D, dDark | pass for the labels. "Remove my company" and "Support" stay `mailto:` links (maintainer decision 2026-12-04; they have no page) |
| 14 | Tables in the text: radius 12, `line` border, `surface`, scroll inside their own box at 641 px and up (today's table, unchanged). At 640 px and below they are phone cards: see "Phone tables (v1-73)" | the real documents have tables the design does not show | d390 | d1440 | d390D, dDark | pass (native, FR-015); phone state: see rows P1 to P12 |
| 15 | Inline code and links in the text use `chip` and the link colour | native to the design system (FR-015) | d390 | d1440 | d390D, dDark | pass |

## Phone tables (v1-73)

No render shows this state: the Legal render has no table and `Privacy.dc.html`'s only table is the privacy-center consent history. The card copies the phone list card of `docs/design/pages/Applications.dc.html` (read as source, never rendered): `border: 1px solid {{line}}; border-radius: 12px; background: {{surface}}; padding: 12px 14px`, cards `gap: 8px`, title `<strong style="font-size: 15px">` in `ink`, secondary `font-size: 13px; color: {{muted}}`, with the same tokens. Applies to every table the shared renderer draws: the two on each privacy page (section 3 "Data we process", section 5 "Who we share data with"). Phone is 640 px and below, desktop 641 px and up (the repo's `max-[640px]:` / `min-[641px]:`; exactly 640 px matches neither, see DECISIONS 2026-12-25). Evidence: `web/e2e/design/out/legal/` (`default`, `es`, `pt`, full page, both tables).

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| P1 | Each row is a card: 1 px `line` border, radius 12, `surface` fill, padding 12 top and bottom, 14 left and right | Applications phone card `border: 1px solid {{line}}; border-radius: 12px; background: {{surface}}; padding: 12px 14px` | en, es, pt | n/a | dark | pass: measured 1px, 12px, 12px 14px |
| P2 | 8 px between cards | Applications phone card list `gap: 8px` | same | n/a | same | pass: measured 8px |
| P3 | Title = the first column's value: 15 px, semibold, `ink` | `<strong style="font-size: 15px">` | same | n/a | same | pass: measured 15px, 600, `ink` |
| P4 | Every other value: 13 px `muted`, under its column header as a 12 px `muted` label (medium weight) that is drawn but not read twice (CSS alt text) | secondary `font-size: 13px; color: {{muted}}` | same | n/a | same | pass: measured 13px and 12px / 500; `content` resolves to `"Why" / ""`; `interactions/legal.spec.ts` |
| P5 | Label text = that column's header text, in the page's language | the table's own header row | en, es, pt | n/a | n/a | pass: `legal-page.test.tsx` and `interactions/legal.spec.ts` in en, es and pt |
| P6 | No horizontal scroll and no cut text: the page and every table fit 390 px; long words and links wrap | responsive rule (web/AGENTS.md) | en, es, pt | n/a | n/a | pass: `interactions/legal.spec.ts`, with JavaScript off too |
| P7 | The header row is hidden on a phone but stays in the accessibility tree (not `display: none`) | one table, explicit roles | n/a | n/a | n/a | pass: `interactions/legal.spec.ts` |
| P8 | Still one table with explicit `table`, `rowgroup`, `row`, `columnheader`, `cell` roles | accessibility | n/a | n/a | n/a | pass: `legal-page.test.tsx` (attributes asserted, one mutation per role) |
| P9 | Desktop unchanged: visible header row, bordered rounded box, `min-width` 520, rows as table rows, no labels | today's table | n/a | 1440 | dark | pass: the 1440 shots are byte-identical to those taken before the change, light and dark |
| P10 | Light and dark tokens: `line`, `surface`, `ink`, `muted` | `renderVals` | light | n/a | dark | pass: contrast is that of the existing muted-on-surface text |
| P11 | The first column is the title in every table; a table with other column counts gets one label per other column | assumption of the spec | n/a | n/a | n/a | pass: labels come from the header row, any count |
| P12 | Out of scope: the `/sources` table and the privacy-center consent-history table | spec C-003 | n/a | n/a | n/a | reported only |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 16 | `ink`, `bg`, `surface`, `line`, `muted` in light and dark | script `renderVals` | d390 | d1440 | d390D, dDark | pass |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 17 | Terms of use as the active tab | `terms` state | t390 | t1440 | t390D, tDark | pass |
| 18 | Spanish document: longer headings and index labels wrap, no overflow | `es` state | e390 | e1440 | e390D, eDark | pass |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 19 | A tab navigates: Privacy policy and Terms of use go to their pages and the clicked one is active (`aria-current="page"`). The design switches panels; here they are separate pages and links | `role="tab"` | n/a | n/a | n/a | pass: `interactions/legal.spec.ts` |
| 20 | "Remove my company" and "Support" tabs: no route exists. They are `mailto:` links to the contact address, the same links the footer has. Nothing was invented | `role="tab"` | n/a | n/a | n/a | Decided 2026-12-04 (maintainer): they stay `mailto:` links; no page is built |
| 21 | An index link jumps to its section, which lands below the sticky header (84 px offset) | `a href="#lN"` | n/a | n/a | n/a | pass: `interactions/legal.spec.ts` |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 22 | No transitions or animations declared | none in the source | n/a | n/a | n/a | pass |
| 22a | v0-40: a fifth pill after Support, "Report a problem on GitHub Issues" (es "Reportar un problema en GitHub Issues", pt "Relatar um problema no GitHub Issues"), in the same idle pill style as Support (radius 999, padding 8 / 14, 16 px, 44 px high); the pill row wraps at 390. No render shows it; there is still no support page of its own | not in render (PRD F9) | default-390 | default-1440 | default-1440-dark | pass (images 2026-12-10: Issues pill beside Support in the pill row; interactions/legal.spec.ts passes) |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Tabs are built 44 px tall (drawn min 40) | Maintainer decision 2026-12-04 (buttons at least 44 px) | Touch target |
| A2 | The tab row wraps to a second row at 390; the design's row does not wrap and, at 390, squeezes the pills into tall circles (see the phone reference) and runs off the page | The responsive rule (no horizontal page scroll, web/AGENTS.md) | The design's row cannot fit four pills in 358 px |
| A3 | The index links are exactly the drawn box: `display:block`, padding 6/10, 14 px, no taller hit box. Measured on the built page at 390 and 1440 (`measure.log`, `elementFromPoint` over every link's whole box, 4 px grid, 20 460 points, 12 links): 29 px tall for one line, 46 px for the two-line "4. How the ranking works (profiling)", all 240 px wide, **0 points land on another link**. The previous build gave each link a 44 px box with -7.5 px margins, so the boxes overlapped by 15 px and the bottom rows of every link (12 of 102 points; 60 of 198 on the two-line one) opened the next section; that is gone. The links touch edge to edge, so no tap area can be larger than the drawn box without covering a neighbour: 29 px is "as large as fits" | Maintainer standing rule 2026-12-04 (look wins; tap area as large as fits) | `interactions/legal.spec.ts` samples every link's box with `elementFromPoint` (skipping the 1 px sub-pixel boundary shared with a neighbour) and fails on any miss; shown failing on the old code (420 of the samples missed on each link) |
| A4 | The sections show the real policy text and its tables; the design shows grey placeholders | Placeholder data | Text comes from `web/content/legal/*.md` |
| A5 | Source fonts load from Google Fonts | FR-012 | Self-hosted by v0-10 |

## Out-of-map edit: tight-spacing rule in the touch-target helper (for WP15 and DECISIONS)

Workspace decision 2026-12-04, option A. `web/e2e/helpers/touch.ts` and `web/e2e/specs/helpers.spec.ts` (plus five `web/e2e/fixtures/tight-spacing-*.html` fixtures) belong to WP15, not WP06. WP06 edited them because the Legal index links, now at their drawn 29 px boxes (A3), failed `expectTouchTargets` on `/privacy` and `/terms` ("a (240x29px)", 24 cases in `responsive.spec.ts`). WP15 applies this hunk verbatim (the commit that holds it is named in the WP06 report).

What changed: `expectTouchTargets` now exempts an element below 44 px only when, on each axis short of 44 px, another visible interactive element touches its box (gap 0 to 1 px; an overlap does not qualify) and shares some span with it on the other axis, and only when the element is at least 24 px on both axes (WCAG 2.2 SC 2.5.8). Why: it enforces the maintainer's standing rule (the design's spacing wins; each target is as large as fits without overlap) as a structural proof that a neighbour forces the shortfall, instead of weakening the 44 px check. The failure message names the rule: "below 44x44px and not exempt under the tight-spacing rule (needs a touching interactive neighbour on the short axis and at least 24px on both axes)".

Proof (`helpers.spec.ts`, `fixtures/tight-spacing-*.html`): 29 px links touching edge to edge pass; each of these fails: an isolated 29 px link, 23 px links between touching neighbours (below the floor), 29 px links with an 8 px gap, a 29 px link whose touching neighbours are plain text. Mutation check: `maintenance/page.tsx`'s two links shrunk to 28 px tall (with the page's 20 px gap) made `responsive.spec.ts` fail on all 12 phone-width cases with "a (44x28px), a (199x28px)" and the rule's wording; reverted.

Every element the exemption exempts, across the whole responsive suite (3 locales, 360 and 390 px, light and dark; measured with a temporary log, removed). Only the Legal index; nothing else on any page is newly exempted:

| Page | Element | Box | Pitch (top to top, to its touching neighbours) |
|------|---------|-----|-----------------------------------------------|
| `/{en,es,pt}/terms` | the 12 index links `nav[aria-label="Sections"] a` | 240 x 29 px | 29 px to the link above and below (the first and last have one neighbour) |
| `/{en,es,pt}/privacy` | the index links on one line (11 in English, 8 in Spanish, 7 in Portuguese, where more labels wrap to two lines and are 44 px or more) | 240 x 29 px | 29 px to the 29 px links around it; the link right after the two-line "How the ranking works (profiling)" link (46 px tall, so itself not undersized) has 46 px to it and 29 px to the next |

Two-line index links (46 px tall) are 44 px or more and need no exemption.

# ConnectAI (`/en/connect`)

Source: `docs/design/pages/ConnectAI.dc.html`. Built route: `/en/connect`. Evidence: `web/e2e/design/out/connect/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/ConnectAI.png`. The page has one state (the dialogs it opens are their own screens: TokenCreate, TokenShown, TokenRevoke, SetupSteps).

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `dDark` = `default-1440-dark.png`, `d390D` = `default-390-dark.png`. Measurements come from `web/e2e/design/interactions/connect.spec.ts` (run at both viewports) and from a one-off geometry probe of the built page.

Open-item vocabulary: `closed (WP15): WP02's shell is in the integrated build` (the site header, tab bar and footer are WP02's, merged at consolidate); `closed (WP15): the site line height is now `normal`, re-measured by the design suite` (the site sets a base line height of 1.5 where the design uses `normal`; WP15 moves it, so no page patches it).

## Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1 | Desktop header (sticky, logo, nav, language, account) | `header.tl-only-d` | n/a | d1440 | dDark | closed (WP15): WP02's shell is in the integrated build |
| 2 | Phone header and bottom tab bar | `header.tl-only-p`, tab bar | d390 | n/a | d390D | closed (WP15): WP02's shell is in the integrated build |
| 3 | Footer: "techlatam · Free · No trackers" and links | `footer`, `.tl-foot` | d390 | d1440 | dDark | closed (WP15): WP02's shell is in the integrated build |

## Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 4 | Main: max 1200, centred, padding 32/24 desktop, 24/16 phone (switch at 641 px) | `main.tl-main`, `@media (max-width:640px)` | d390 | d1440 | dDark | pass (padding 24/16 at 390, 32/24 at 1440; the 640/641 switch is pinned by `connect.spec.ts` "switches at 640 / 641" and fails if moved to `sm:`) |
| 5 | Row wraps with gap 32; docs nav `flex: 1 1 200px; max-width: 240px`; article `flex: 999 1 560px; min-width: 0` | `div[flex-wrap] > nav + article` | d390 | d1440 | dDark | pass (1440: nav beside the article at 200.4 px, article 919.6 px; 390: nav stacked above at 240 px, article 358 px) |
| 6 | Article is a column with gap 24 between sections | `article` | d390 | d1440 | dDark | pass |
| 7 | Quick start, Tools, Source sections gap 12 / 10 / 10; Limits gap 8 | `section#quick/#tools/#source/#limits` | d390 | d1440 | dDark | pass |
| 8 | "Your tokens" card: surface, 1 px border, radius 16, padding 20 20 8, gap 10 | `section#tokens` | d390 | d1440 | dDark | pass (radius 16, padding 20/20/8 measured) |
| 9 | Tokens header row: title left, "Setup steps" and "Create a token" right, wrapping, gap 12 / 8 | `div[flex-wrap]` in `#tokens` | d390 | d1440 | dDark | pass (buttons wrap under the title at 390) |
| 10 | Table sits in a horizontal scroller; no page scroll | `div[overflow-x:auto]` | d390 | d1440 | dDark | pass (`connect.spec.ts` "no horizontal page scroll" at both widths) |
| 11 | Anchors keep 84 px clear of the sticky header | `[id]{scroll-margin-top:84px}` | d390 | d1440 | dDark | pass (`scroll-mt-[84px]` on all five sections; "each link jumps to its own" measures the landing offset) |

## Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 12 | H1 "Connect your AI": Space Grotesk 700, 34 px (30 px phone), line height 1.1, tracking -0.02em | `h1.tl-h1` | d390 | d1440 | dDark | pass (37.4 px high at 34 px, 33 px at 30 px, tracking -0.68 / -0.6 px) |
| 13 | Intro: 15 px, line height 1.6, `muted` | first `p` | d390 | d1440 | dDark | pass (24 px lines) |
| 14 | H2s: Space Grotesk 700, 20 px, line height 1.2, tracking -0.01em | `h2` x5 | d390 | d1440 | dDark | pass (24 px high, -0.2 px) |
| 15 | Quick start list: 15 px, line height 1.7, 20 px indent | `ol` | d390 | d1440 | dDark | pass (25.5 px lines, 20 px padding) |
| 16 | Section paragraphs 14 px, line height 1.6, `muted` | `#source p`, `#limits p` | d390 | d1440 | dDark | pass (22.4 px lines) |
| 17 | Docs eyebrow "DOCS": 12 px / 700, tracking 0.08em, uppercase, `accent-text` | `nav span` | d390 | d1440 | dDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (box 18 px high, the design's `normal` is about 15 px; size, weight, tracking and colour pass) |
| 18 | Docs links: 14 px, padding 8/10, radius 6, 2 px gap, the same on phone (A8) | `nav a` | d390 | d1440 | dDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (link 37 px high, pitch 39 px; the design's `normal` line height gives about 33 and 35. Size, padding and radius pass) · closed (WP15): the touch helper now measures hit areas with `elementFromPoint`, so tiled `::after` areas count (A8) |
| 19 | Tokens table: 14 px; head `muted`, padding 8/12, bottom border; cells padding 10/12 | `table[font-size:14px]` | d390 | d1440 | dDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (head row 37.5 px, body row 64.5 px at 1440 with a 44 px Revoke button; line height 21 px where the design's is about 17) |
| 20 | Tools table: 11 px / 700 badge, mono 13 px name, 14 px `muted` description, cells 10/12 | `#tools td` | d390 | d1440 | dDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (row 44.5 px, badge 20 px high at line height 16.5) |
| 21 | Code block: `ink` background, `panel` text, 13 px mono, line height 1.5, radius 10, padding 16 | `pre` in `#source` | d390 | d1440 | dDark | pass (13 px / 19.5 px, radius 10, padding 16; contrast 16.05 light and 16.01 dark, asserted in both themes) |
| 22 | Mono font is `ui-monospace, SFMono-Regular, Menlo, monospace` | `pre`, tool names | d390 | d1440 | dDark | pass (the site's self-hosted JetBrains Mono replaces the system mono stack: allowed difference A3) |
| 22a | Limits: heading, 14 px `muted` paragraph; the built page adds a bordered `panel` box (radius 10, padding 16) with the no-admin statement | `#limits` | d390 | d1440 | dDark | pass (A7 for the copy) |
| 22b | v0-40: "Run your own agent" section after Limits (`#agent`, not in the side nav): a 20 px display heading, a 14 px `muted` intro, a bordered `panel` card (radius 10) with four bullets, the dark code block with the install line, and a secondary link button (44 px high, radius 8, `border`, `surface`) to the agent repository. Built from the page's own section, card and code-block styles; no render draws it. en / es / pt | not in render; built from Limits (card) and Source (code block) | agent-390 | agent-1440 | agent-1440-dark | pass (images 2026-12-10: connect agent 390/1440 light/dark; unit and interaction tests pass) |

## Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 23 | "Setup steps": secondary button, `surface` fill, 1 px `line`, radius 8, padding 9/14, 14 px / 600 | `a` to SetupSteps | d390 | d1440 | dDark | pass (drawn at 40 px, built at 44 px: allowed difference A1) |
| 24 | "Create a token": primary, `accent` fill, `on-accent` text, same box | `a` to TokenCreate | d390 | d1440 | dDark | pass (44 px, A1; contrast 5.48:1 both themes) |
| 25 | "Revoke" per row: secondary, same box, named "Revoke <token name>, created <date>" | `a` to TokenRevoke | d390 | d1440 | dDark | pass (44 px, A1; label-in-name asserted: the visible text "Revoke" starts the accessible name) |
| 26 | Docs link current item: `panel` fill, `ink` text; others `muted` on transparent | `nav a` | d390 | d1440 | dDark | pass (first link current on load; follows the hash: A4) |
| 27 | WRITE / READ badge: `panel` fill, 1 px `line`, radius 4, padding 2/6 | `#tools span` | d390 | d1440 | dDark | pass |
| 28 | Every button has a real tap area of at least 44 x 44 | WCAG 2.5.8 / AGENTS.md | d390 | d1440 | dDark | pass (measured with `elementFromPoint`, `connect.spec.ts`) |
| 29 | Docs links have no dead gaps between them (2 px gap belongs to a hit area) | `nav a` | d390 | d1440 | dDark | pass (`after:` pseudo-element extends each by 1 px; neighbours touch; elementFromPoint grid at 390 and 1440 in A8, no dead pixel) |

## Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 30 | Page `bg`, text `ink` (`--color-text`), muted `muted`, rules `line` (`--color-border`) | root div | d390 | d1440 | dDark | pass |
| 31 | Card `surface`; code block `ink` on `panel`; badges `panel`; current docs link `panel` | sections | d390 | d1440 | dDark | pass |
| 32 | `accent-text` for the eyebrow; `on-accent` on `accent` for the primary button | `{{accentText}}`, `{{onAccent}}` | d390 | d1440 | dDark | pass |
| 33 | Any token the design needs and `colors.css` lacks | n/a | n/a | n/a | n/a | pass (none for this page; `--color-scrim` and `--color-globe-land` were added for other screens, see allowed differences) |
| 34 | AA contrast of text in both themes | design tokens | d390 | d1440 | dDark | pass (axe in `connect.spec.ts` both themes; Lighthouse accessibility 100 mobile and desktop, run on the static export) |

## States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 35 | The page has one state (no `sc-if`); the token list shows one drawn row | `tbody` | d390 | d1440 | dDark | pass (two seeded mock tokens in the built page: allowed difference A5; loading, empty and error lines are covered by unit tests, not drawn) |

## Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 36 | Each docs link jumps to its section and updates the URL hash | `a[href="#..."]` | d390 | d1440 | dDark | pass (`connect.spec.ts` "lists the five sections and each link jumps") |
| 37 | "Setup steps" opens SetupSteps | `a[href=SetupSteps]` | d390 | d1440 | dDark | pass (`setup-steps.spec.ts`) |
| 38 | "Create a token" opens TokenCreate | `a[href=TokenCreate]` | d390 | d1440 | dDark | pass (`token-create.spec.ts`) |
| 39 | "Revoke" opens TokenRevoke for that row | `a[href=TokenRevoke]` | d390 | d1440 | dDark | pass (`token-revoke.spec.ts`) |
| 40 | Header theme, language and account menus | shell | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |

## Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 41 | None declared on this page | n/a | n/a | n/a | n/a | pass |

## Allowed differences

- **A1: buttons are 44 px high where the design draws 40 px** (maintainer, 2026-12-04: every button at least 44 px). Padding, radius and font are the design's.
- **A2: Tools section.** The built page lists 5 v0 tools (maintainer 2026-12-05) against the render's 10 tools and 2 prompts under "Tools and prompts": `set_profile` (WRITE), `get_profile`, `list_new_jobs`, `get_job` (READ) and `update_job_status` (WRITE), in the render's order and with the render's words (en); es and pt are translations. The five are the v0-01 MCP tools contract (`internal/mcpserver/server.go`); the page sits under "Tools" with a one-line note that more come later. Recorded for WP15's DECISIONS.md.
- **A3: mono font** is the self-hosted JetBrains Mono, not the system stack (no third-party or system-dependent fonts; v0-10).
- **A4: the current docs link follows the URL hash** (the design draws only "Quick start" current and has no scripting for it). A small client extension so the nav does not lie after a jump; the drawn state is the default.
- **A5: placeholders.** `[date]` and `[time]` are real mock dates; the mock API seeds two tokens ("Laptop (never used)", "CI pipeline"). `Claude Desktop (laptop)` is placeholder data.
- **A7: Limits copy.** The design shows "[N] calls per hour and [N] jobs per day per token. Tokens can be revoked at any time." The figures are service configuration with no fixed value, so the built section says that in words, keeps the "a personal token never grants admin access" box (a product guardrail, asserted by the existing `limits-no-admin` test) and the revocation line. The section structure, heading and text sizes are the design's.
- **A8: docs link size on a phone.** The five docs links keep the design's size on a phone too (padding 8/10, 14 px text, a 2 px gap), under 44 px, with an invisible `::after` (1 px above and below) that tiles the column: the maintainer's standing rule, the design's look wins and the tap area is as large as fits. Measured with an `elementFromPoint` grid, every half pixel from the first link's top to the last one's bottom at three x positions, at 390 and at 1440 px: no dead pixel, and each link owns 37.5, 39, 39, 39 and 38.5 px of height (boxes 37 px; the first and last lack their outer 1 px only because the grid starts and ends at the box). The pitch is 39 px where the design's `normal` line height gives 35 (open: site line height, row 18). `closed (WP15): the touch helper now measures hit areas with `elementFromPoint`, so tiled `::after` areas count`: the box-measuring `expectTouchTargets` (`web/e2e/helpers/touch.ts`, not this WP's file) reads these five links as 240x37 px on a phone and flags them in exactly 12 cases of `web/e2e/specs/responsive.spec.ts`, `/connect (<en|es|pt>, <360x800|390x844>, <light|dark>)` (the 1440 cases skip the check); the same conflict as WP06 (workspace decision 2026-12-04, option A).
- **A9: heading and nav labels** read "Tools" where the design reads "Tools and prompts" (same decision as A2: the built list has tools only).
- **A6: the tools table has a screen-reader-only header row** (Type, Tool, What it does), not drawn; Lighthouse `td-has-header` required it.
- **Out-of-map edits by this WP:** `web/src/components/ui/dialog.tsx` (scrim token); `web/src/styles/colors.generated.ts` regenerated by `npm run gen:colors`.
- **Tokens added to `colors.css`:** `--color-scrim` (light `rgb(20 22 26 / 45%)`, dark `rgb(0 0 0 / 60%)`) and `--color-globe-land` (light `#8f8878`, dark `#46505f`). They were asked for in the WP brief for other screens (the dialog overlay and the globe's land colour); the checklists of Landing, Today and Applications raised no further `open: token (WP10)` item. Follow-ups for other WPs: WP02's drawer overlay may use `bg-(--color-scrim)`; WP04's `globe-palette.ts` may read `--color-globe-land` instead of `--color-muted`.

## v0-33 deviation

- The tools table lists all 10 MCP tools (the render's order and en wording) and then the server's registered prompts, `profile_from_cv` (the render's text) and `draft_application`, with the PROMPT badge, under the heading and nav label "Tools and prompts" (maintainer Q9). This supersedes A2 and A9 above.
- The render's `tailor_cv` row is not built: it does not exist on the server, and CV tailoring is website-only (F22). A web test pins the rows to `schemas/mcp` and `internal/mcpserver/prompts.go`.

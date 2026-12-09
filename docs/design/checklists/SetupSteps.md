# SetupSteps (set-up-your-assistant dialog)

Source: `docs/design/pages/SetupSteps.dc.html`. Built route: `/en/connect`, dialog opened with "Setup steps". Evidence: `web/e2e/design/out/setup-steps/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/SetupSteps.png`. The design draws the dialog on its own page; `fitDialog` frames the capture the same way.

States (the design's `sc-if` names): `cDesktop` (default), `cCode`, `cCodex`, `cCursor`, `cOther`. Evidence names: `s390` = `<state>-390.png`, `s1440` = `<state>-1440.png`, `sDark` = `<state>-1440-dark.png`, `s390D` = `<state>-390-dark.png`. Behaviour comes from `web/e2e/design/interactions/setup-steps.spec.ts`.

Without a token the code shows `YOUR_TOKEN`, as the design does. `closed (WP15): the site line height is now `normal`, re-measured by the design suite`: site line height 1.5 versus the design's `normal`.

## Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1 | No header or footer is drawn | `.tl-dlg-wrap` | n/a | n/a | n/a | pass |

## Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 2 | Scrim, dialog 72 px from the top, centred, 24 px side padding | `.tl-dlg-wrap` | s390 | s1440 | sDark | pass |
| 3 | Dialog: `surface`, 1 px `line`, radius 18, shadow, max-width 720, padding 28, gap 18 | `.tl-dlg` | s390 | s1440 | sDark | pass (720 wide, padding 28, radius 18 measured) |
| 4 | Phone: full screen, no border, radius or shadow, padding 16; panel again from 641 px | `@media (max-width:640px)` | s390 | s1440 | s390D | pass (switch pinned) |
| 5 | Header: title left, 44 px close right | first child | s390 | s1440 | sDark | pass |
| 6 | Tab list, panel, then the "ask" line; 18 px rhythm | children | s390 | s1440 | sDark | pass |
| 7 | Footer: "Create a token" and "Close" right-aligned, wrap, gap 12 | last child | s390 | s1440 | sDark | pass |

## Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 8 | Title "Set up your assistant": Space Grotesk 24 px, tracking -0.01em | `h2#dlg-title` | s390 | s1440 | sDark | pass |
| 9 | Intro 15 px, line height 1.6, `muted` | first `p` | s390 | s1440 | sDark | pass |
| 10 | Tab labels 13 px / 600 | `role=tab` | s390 | s1440 | sDark | pass |
| 11 | Panel intro 14 px, line height 1.6, `muted` | `p` | s390 | s1440 | sDark | pass |
| 12 | Code: mono 13 px, line height 1.5 | `pre` | s390 | s1440 | sDark | pass |
| 13 | Footer buttons 15 px / 600 | footer | s390 | s1440 | sDark | pass |

## Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 14 | Close button 44 x 44, `line`, radius 10 | `button[aria-label=Close]` | s390 | s1440 | sDark | pass |
| 15 | Tab list: wrap, gap 4, padding 4, radius 12, `panel`, 1 px `line`; tab min-height 40, radius 8, `flex: 1 1 auto`; selected `surface` + `ink` + shadow | `div[role=tablist]` | s390 | s1440 | sDark | pass (`segmentedFill`; tabs 44 px: allowed difference A1) |
| 16 | Code block: `ink` background, `panel` text, radius 10, padding 16, scrolls sideways | `pre` | s390 | s1440 | sDark | pass (contrast 16.05 / 16.01) |
| 17 | "Create a token": secondary, radius 12, padding 13/20, min-height 48 | `a` | s390 | s1440 | sDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (50.5 px, drawn 48) |
| 18 | "Close": primary, `accent`, same box | `a`/`button` | s390 | s1440 | sDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (50.5 px) |
| 19 | The ChatGPT/Codex panel adds the note about ChatGPT on the web | `sc-if cCodex` | s390 | s1440 | sDark | pass |
| 20 | Other panel shows the URL, the Authorization header and the environment variable | `sc-if cOther` | s390 | s1440 | sDark | pass |

## Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 21 | `scrim`, `surface`, `panel`, `line`, `ink`, `muted`, `accent`, `on-accent` | `{{...}}` | s390 | s1440 | sDark | pass |
| 22 | Token the design needs and `colors.css` lacks | n/a | n/a | n/a | n/a | pass (`--color-scrim` added) |
| 23 | AA contrast and no accessibility violations on any tab in either theme | n/a | s390 | s1440 | sDark | pass (axe in `setup-steps.spec.ts`) |

## States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 24 | `cDesktop`: Claude Desktop JSON | `sc-if cDesktop` | s390 | s1440 | sDark | pass (`cDesktop-*.png`) |
| 25 | `cCode`: Claude Code command | `sc-if cCode` | s390 | s1440 | sDark | pass (`cCode-*.png`) |
| 26 | `cCodex`: ChatGPT / Codex command and note | `sc-if cCodex` | s390 | s1440 | sDark | pass (`cCodex-*.png`) |
| 27 | `cCursor`: Cursor JSON | `sc-if cCursor` | s390 | s1440 | sDark | pass (`cCursor-*.png`) |
| 28 | `cOther`: URL, header and environment variable | `sc-if cOther` | s390 | s1440 | sDark | pass (`cOther-*.png`) |

## Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 29 | Each tab shows its code; the arrow keys move between tabs | `gocDesktop`...`gocOther` | n/a | n/a | n/a | pass |
| 30 | "Create a token" closes this dialog and opens TokenCreate | `a href=TokenCreate` | n/a | n/a | n/a | pass |
| 31 | "Close", the X and Escape close it and return the focus to "Setup steps" | `a href=ConnectAI` | n/a | n/a | n/a | pass |
| 32 | Focus stays inside: Tab and Shift+Tab wrap | modal | n/a | n/a | n/a | pass |
| 33 | An outside click closes it | scrim | n/a | n/a | n/a | pass |

## Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 34 | None declared | n/a | n/a | n/a | n/a | pass |

## Allowed differences

- **A1: tabs are 44 px high** where the design draws min-height 40 (every button at least 44 px, maintainer 2026-12-04).
- **A2: buttons** measure 50.5 px until WP15 (items 17, 18).
- **A3: no per-block Copy button.** The design draws none in this dialog; the token copy lives in TokenShown.
- **A4: the setup code is built from the MCP URL setting** (`NEXT_PUBLIC_MCP_URL`, ending in `/mcp`).
- **A5: Claude Desktop steps (v0-29).** Both modes say "Open claude.ai/customize/connectors (or, in Claude Desktop, Plugins in the left sidebar; Customize in some versions) → + Add → Add custom connector", with the address as a link in the design's inline link style (`accent-text`, underlined), en/es/pt. The menu name varies by app version, so the web address leads. Checked against claude.com/docs/connectors/custom/add-unlisted on 2026-12-09.

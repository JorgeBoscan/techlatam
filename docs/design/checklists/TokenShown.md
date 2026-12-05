# TokenShown (copy-your-token dialog)

Source: `docs/design/pages/TokenShown.dc.html`. Built route: `/en/connect`, reached by creating a token (name "Claude Desktop on my laptop") in the dialog. Evidence: `web/e2e/design/out/token-shown/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/TokenShown.png`. The design draws the dialog on its own page; `fitDialog` frames the capture the same way.

States (the design's `sc-if` names): `notCopied` (default), `copied`, and the five assistant tabs `cDesktop`, `cCode`, `cCodex`, `cCursor`, `cOther`. Evidence names: `s390` = `<state>-390.png`, `s1440` = `<state>-1440.png`, `sDark` = `<state>-1440-dark.png`, `s390D` = `<state>-390-dark.png` (for example `notCopied-1440.png`). Behaviour comes from `web/e2e/design/interactions/token-shown.spec.ts`.

`closed (WP15): the site line height is now `normal`, re-measured by the design suite`: site line height 1.5 versus the design's `normal`.

**Security properties of this screen (asserted in a real browser and in unit tests, mutation-proven):** the token appears once, in this dialog; it is never written to `localStorage`, `sessionStorage`, the URL, cookies, the query cache after close, or the console; there is no close button, and Escape and an outside click leave the dialog open, so the only way out is "Done, I copied it"; closing drops the token everywhere and opening "Create a token" again starts a new creation.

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
| 5 | Header row holds the title only (no close button) | first child | s390 | s1440 | sDark | pass |
| 6 | Token row: code box `flex: 1 1 260px`, copy button beside it, wrapping, gap 10 | `div[flex-wrap]` | s390 | s1440 | sDark | pass (button wraps under the box at 390) |
| 7 | Setup block: border-top 1 px `line`, top padding 4, gap 12, heading block padding-top 14 | `div[border-top]` | s390 | s1440 | sDark | pass |
| 8 | Footer: "Done, I copied it" right-aligned | last child | s390 | s1440 | sDark | pass |

## Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 9 | Title "Copy your token": Space Grotesk 24 px, tracking -0.01em | `h2#dlg-title` | s390 | s1440 | sDark | pass |
| 10 | Callout: 14 px, line height 1.5, "Copy it now." bold | `div[role=note]` | s390 | s1440 | sDark | pass |
| 11 | Token caption "Your new token: <name>": 13 px / 600 | `span` | s390 | s1440 | sDark | pass |
| 12 | Token code: mono 14 px, `break-all` | `code` | s390 | s1440 | sDark | pass (a 14 px mono stack; the font is the self-hosted JetBrains Mono: allowed difference A3) |
| 13 | Copy button 14 px / 600 | `button` | s390 | s1440 | sDark | pass |
| 14 | "Set up your assistant": Space Grotesk 700, 18 px, line height 1.2, tracking -0.01em | `h2` | s390 | s1440 | sDark | pass (built as an `h3` under the dialog's `h2`: allowed difference A4) |
| 15 | Setup intro 14 px, line height 1.6, `muted` | `p` | s390 | s1440 | sDark | pass |
| 16 | Tab labels 13 px / 600 | `role=tab` | s390 | s1440 | sDark | pass |
| 17 | Code block: `ink` background, `panel` text, mono 13 px, radius 10, padding 16 | `pre` | s390 | s1440 | sDark | pass (contrast 16.05 light, 16.01 dark, asserted) |
| 18 | Footer button 15 px / 600 | footer | s390 | s1440 | sDark | pass |

## Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 19 | Callout: `warning-soft` fill, `ink` text, radius 10, padding 12/14, gap 10 | `div[role=note]` | s390 | s1440 | sDark | pass (contrast 15.96 light, 12.69 dark) |
| 20 | Token box: 1 px `line`, `panel`, radius 10, padding 12/14 | `code` | s390 | s1440 | sDark | pass (contrast 16 light and dark) |
| 21 | Copy button: 46 px high, padding 0/16, `accent` fill, `on-accent`, radius 10, copy icon | `button[onClick=doCopy]` | s390 | s1440 | sDark | pass (46 px measured) |
| 22 | Copied: same slot, 46 px, 1 px `line`, `accent-text` text, check icon, `role=status` | `span[role=status]` | s390 | s1440 | sDark | pass (`copied-*.png`; contrast 5.48 light / 8.7 dark; built as the same button restyled so the keyboard focus is kept: allowed difference A5) |
| 23 | Tab list: flex wrap, gap 4, padding 4, radius 12, `panel`, 1 px `line`; each tab min-height 40, radius 8, `flex: 1 1 auto`; selected `surface` + `ink` + shadow | `div[role=tablist]` | s390 | s1440 | sDark | pass (WP03's `segmentedFill` tabs; tabs measure 44 px high: allowed difference A1) |
| 24 | "Done, I copied it": primary, `accent`, radius 12, padding 13/20, min-height 48 | `a`/`button` | s390 | s1440 | sDark | closed (WP15): the site line height is now `normal`, re-measured by the design suite (50.5 px high, drawn 48) |
| 25 | Setup code is the token already filled in, with the design's quoting | `pre` | s390 | s1440 | sDark | pass (unit tests: Claude Desktop JSON, `claude mcp add`, `codex mcp add`, Cursor JSON with `${env:TECHLATAM_TOKEN}`, other: URL, header, env) |

## Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 26 | `scrim`, `surface`, `panel`, `line`, `ink`, `muted`, `accent`, `accent-text`, `on-accent`, `warning-soft` | `{{...}}` | s390 | s1440 | sDark | pass |
| 27 | Token the design needs and `colors.css` lacks | n/a | n/a | n/a | n/a | pass (`--color-scrim` added) |
| 28 | AA contrast of the callout, token, Copy, Copied, tabs and code in both themes | n/a | s390 | s1440 | sDark | pass (computed from the rendered colours; no axe violations on any tab in either theme) |

## States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 29 | `notCopied`: the accent Copy button | `sc-if notCopied` | s390 | s1440 | sDark | pass (`notCopied-*.png`) |
| 30 | `copied`: the bordered "Copied" | `sc-if copied` | s390 | s1440 | sDark | pass (`copied-*.png`) |
| 31 | `cDesktop`: Claude Desktop JSON | `sc-if cDesktop` | s390 | s1440 | sDark | pass (`cDesktop-*.png`) |
| 32 | `cCode`: Claude Code command | `sc-if cCode` | s390 | s1440 | sDark | pass (`cCode-*.png`) |
| 33 | `cCodex`: ChatGPT / Codex command and the ChatGPT-on-the-web note | `sc-if cCodex` | s390 | s1440 | sDark | pass (`cCodex-*.png`) |
| 34 | `cCursor`: Cursor JSON | `sc-if cCursor` | s390 | s1440 | sDark | pass (`cCursor-*.png`) |
| 35 | `cOther`: URL, header and environment variable | `sc-if cOther` | s390 | s1440 | sDark | pass (`cOther-*.png`) |
| 36 | Copy refused by the browser: the token is selected and a line says to copy it by hand | not drawn | n/a | n/a | n/a | pass (built from `danger`-free `muted` text; asserted with a refusing clipboard) |

## Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 37 | Copy token puts exactly the token on the clipboard, shows Copied, keeps the keyboard focus | `doCopy` | n/a | n/a | n/a | pass (clipboard stub reads back the token; `toBeFocused` on the same button) |
| 38 | Tabs switch the code (click and arrow keys) | `gocDesktop`...`gocOther` | n/a | n/a | n/a | pass |
| 39 | Escape leaves the dialog open and the focus inside | design has no Escape handler | n/a | n/a | n/a | pass (a deliberate change: Escape no longer closes this dialog, so a reflex cannot lose the token) |
| 40 | An outside click leaves it open | scrim | n/a | n/a | n/a | pass (desktop; the phone dialog has no outside) |
| 41 | "Done, I copied it" closes it, drops the token everywhere and returns the focus to "Create a token" | `a href=ConnectAI` | n/a | n/a | n/a | pass |
| 42 | The token leaks nowhere: DOM after close, `localStorage`, `sessionStorage`, URL, cookies, console, network requests (URL, headers, body) | privacy | n/a | n/a | n/a | pass (`leaksOf` e2e over every request from page load through Done and reopen, and a unit test; mutation-proven: a `fetch` with the token in the URL, in a header and in a POST body each fail it) |
| 43 | Focus starts on Copy token, stays inside, "Done" is the last stop and Tab wraps | modal | n/a | n/a | n/a | pass |

## Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 44 | None declared | n/a | n/a | n/a | n/a | pass |

## Allowed differences

- **A1: tabs are 44 px high** where the design draws min-height 40 (every button at least 44 px, maintainer 2026-12-04).
- **A2: buttons** measure 50.5 px until WP15 (item 24).
- **A3: mono font** is the self-hosted JetBrains Mono, not the system stack.
- **A4: "Set up your assistant" is an `h3`**, so the dialog keeps one `h2` in the right order; the look is the design's.
- **A5: Copied is the same button restyled**, announced through a `role=status` region. The design swaps in a non-focusable `span`, which would drop a keyboard user's focus to the page.
- **A6: the token** is `tl_mock_...` in the mock API; the real API issues `tl_pat_` followed by 40 characters. The design's `[40 random characters]` is placeholder data.
- **A7: the MCP URL** shown in the setup code comes from `NEXT_PUBLIC_MCP_URL` and ends in `/mcp`.
- **A8: Escape and the outside click no longer close the dialog**, deliberately (see item 39).

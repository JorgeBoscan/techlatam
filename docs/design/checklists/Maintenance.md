# Maintenance

Source: `docs/design/pages/Maintenance.dc.html`. Built route: `/en/maintenance`; state `acctOpen`. Evidence: `web/e2e/design/out/maintenance/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Maintenance.png`; the built `default` images were compared with them side by side at 390 and 1440, light and dark.

Evidence names: `d390`, `d1440`, `d390D`, `dDark` = `default-390.png`, `default-1440.png`, `default-390-dark.png`, `default-1440-dark.png`; `a…` for `acctOpen`.

**The header is WP02's.** The design's header is `MinimalHeader` (logo and avatar menu, no nav, no language or theme control). WP02 builds it in its own lane; it reaches this lane at consolidate. Until then the page keeps its interim inline header (logo, "Sign in", "Settings and your data"), and the `acctOpen` state is skipped by the tool (not faked). Wiring left as `closed (WP15): WP02's MinimalHeader is in the integrated build`: **`web/src/app/[locale]/maintenance/page.tsx` needs it**; at consolidate its inline `<header>` is replaced by `<MinimalHeader locale={locale} />`, and `maintenance/page.test.tsx` (it counts two header links) changes with it. No other page here uses the minimal header.

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Minimal header: sticky, `bg`, bottom border `line`; inner max 1200, padding 12/24; logo left, 44 px round avatar (`accentSoft`, `accentText`, 14 / 700) right; no nav | `header` | d390 | d1440 | d390D, dDark | closed (WP15): WP02's MinimalHeader is in the integrated build |
| 2 | No footer | the source has none | d390 | d1440 | d390D, dDark | pass |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 3 | Content fills the rest of the screen: `flex: 1 1 auto`, min height 640, column, centred both ways, gap 16, padding 48/24, centred text, no cards | `div style="flex:1 1 auto; min-height:640px; ... gap:16px; padding:48px 24px"` | d390 | d1440 | d390D, dDark | pass (block centred at y=425 to 565 at 1440, as the reference) |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 4 | h1 "We will be back soon": Space Grotesk 700, 36 px (30 at 390), 1.1, -0.02em | `h1.tl-h1` | d390 | d1440 | d390D, dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 5 | "techlatam is paused for a while. Your data is safe, and nothing is lost.": 16 px / 1.6 `muted` | first `p` | d390 | d1440 | d390D, dDark | pass |
| 6 | "You can still manage your account from your account menu: settings, downloading your data or deleting your account.": 15 px / 1.6 `muted` | second `p` | d390 | d1440 | d390D, dDark | pass (the old "Your rights do not pause. You can still sign in..." wording is replaced by the design's; es and pt translated the same way) |
| 7 | "Questions: hola@techlatam.dev": 14 px / 1.6 `muted`, the address included as plain `muted` text (not a link, as drawn) | third `p` | d390 | d1440 | d390D, dDark | pass: `interactions/maintenance.spec.ts` (no link inside the line) |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 8 | `bg`, `ink`, `muted`, `line`, `accentSoft`, `accentText` in light and dark | script `renderVals` | d390 | d1440 | d390D, dDark | pass |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 9 | `acctOpen`: account menu 260 px wide under the avatar, `surface`, border, radius 14, menu shadow; rows Settings, Privacy center, Sign out in `danger` | `sc-if {{acctOpen}}`, `role="menu"` | a390 | a1440 | a390D, aDark | closed (WP15): WP02's MinimalHeader is in the integrated build; the state is skipped until then |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 10 | The avatar toggles the account menu | `toggleAcct` | n/a | n/a | n/a | closed (WP15): WP02's MinimalHeader is in the integrated build; `interactions/maintenance.spec.ts` skips it until then and runs it after consolidate |
| 11 | No navigation that does nothing while paused; no footer | the source's header has only the logo and avatar | n/a | n/a | n/a | pass: `interactions/maintenance.spec.ts` |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 12 | Only the menu shadow on open | none declared | n/a | n/a | n/a | pass |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Source fonts load from Google Fonts | FR-012 | Self-hosted by v0-10 |

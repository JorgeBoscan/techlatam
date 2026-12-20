# Maintenance

Source: `docs/design/pages/Maintenance.dc.html`. Built route: `/en/maintenance`; states `default` (signed out), `signedIn`, `admin`, `acctOpen`. Evidence: `web/e2e/design/out/maintenance/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Maintenance.png`; the built `default` images were compared with them side by side at 390 and 1440, light and dark.

Evidence names: `d390`, `d1440`, `d390D`, `dDark` = `default-390.png`, `default-1440.png`, `default-390-dark.png`, `default-1440-dark.png`; `s…` for `signedIn`, `m…` for `admin`, `a…` for `acctOpen` (each with 390, 1440, 390D, dDark as above).

**The header is built (v1-44, release 1.16.4; approved 2026-12-19).** The page renders `MinimalHeader` (logo and avatar menu, no nav, no language or theme control). Its state comes from what the browser saved at its last sign-in, the stored session and the display hint, and never from the API (DECISIONS 2026-12-20): signed in shows the 44 px avatar with the hint's letter, a browser without both shows "Sign in". Approved departures from the render: the menu has no name or email line and no separator above the first row, so no gap is left where it was (maintainer, 2026-12-19); the Admin row is added for an admin (the kill switch's allowlist keeps the admin routes open while paused). The render's avatar reads "JB" and ours one letter ("J"): data stand-in, not a difference. The `signedIn` image was compared with `docs/design/screenshots/{desktop,phone}-{light,dark}/Maintenance.png`.

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Minimal header: sticky, `bg`, bottom border `line`; inner max 1200, padding 12/24; logo left, 44 px round avatar (`accentSoft`, `accentText`, 14 / 700) right; no nav | `header` | d390 | d1440 | d390D, dDark | pass: `s390`, `s1440`, `s390D`, `sDark` (bar 69 px = 12 + 44 + 12 + 1 border, avatar 44 × 44, same tokens in light and dark) |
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
| 9 | `acctOpen`: account menu 260 px wide under the avatar, `surface`, border, radius 14, menu shadow; rows Settings, Privacy center, Sign out in `danger` | `sc-if {{acctOpen}}`, `role="menu"` | a390 | a1440 | a390D, aDark | pass: menu 260 px, top 54 under the avatar, `surface`, 1 px `line`, radius 14, menu shadow, padding 6; rows 44 px, radius 10, 15 / 500; separator 1 px with margin 6/4; Sign out in `danger`. Departures: no name or email block and no separator above the first row (see row 14); an Admin row for an admin (row 15) |

| 13 | Signed out (the render draws only the signed-in header): "Sign in" link to `/{locale}/sign-in` in place of the avatar, 15 / 500 `muted`, 44 px target, bar the same height | none in the source; the interim header's link style (DECISIONS 2026-12-02) | d390 | d1440 | d390D, dDark | pass: `default` images; `interactions/maintenance.spec.ts` (link, no avatar); `public-header-boxes.spec.ts` (a stored session without a hint shows Sign in from the first frame, never the avatar; with a hint the avatar from the first frame, at 390 and 1440) |
| 14 | No name or email block and no separator above the first row: the first row sits 6 px under the menu's border, no gap | the render's identity block, removed (maintainer, 2026-12-19) | a390 | a1440 | a390D, aDark | pass: first row at 73 px, menu top at 66 px (1 px border + 6 px padding); `account-menu.test.tsx`, `minimal-header.test.tsx` |
| 15 | An admin's menu adds "Admin (admins only)" after Privacy center | none in the source; role from the hint (DECISIONS 2026-12-20) | m390 | m1440 | m390D, mDark | pass: `admin` images show the avatar; rows asserted by `minimal-header.test.tsx` |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 10 | The avatar toggles the account menu | `toggleAcct` | n/a | n/a | n/a | pass: `interactions/maintenance.spec.ts` (click opens, Escape closes, a second click closes; the rows are Settings, Privacy center, Sign out) |
| 11 | No navigation that does nothing while paused; no footer | the source's header has only the logo and avatar | n/a | n/a | n/a | pass: `interactions/maintenance.spec.ts` |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 12 | Only the menu shadow on open | none declared | n/a | n/a | n/a | pass |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Source fonts load from Google Fonts | FR-012 | Self-hosted by v0-10 |

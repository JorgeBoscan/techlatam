# NotFound (404)

Source: `docs/design/pages/NotFound.dc.html`. Built route: `/en/this-page-does-not-exist`. Evidence: `web/e2e/design/out/not-found/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/NotFound.png` (row field `reference`); the built `default` images were compared with them side by side at 390 and 1440, light and dark. Judged against the built page as of the WP01 sample run (before the restyle); every `fail` is for the work package named in the row, or WP06 when none is named.

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `dDark` = `default-1440-dark.png`, `d390D` = `default-390-dark.png`, `l390` / `l1440` / `lDark` / `l390D` = `langOpen-390.png` / `langOpen-1440.png` / `langOpen-1440-dark.png` / `langOpen-390-dark.png`; `m390` / `m390D` = `menuOpen-390.png` / `menuOpen-390-dark.png`.

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Desktop header: sticky, bottom border `line`, bg `bg`; inner max 1200, padding 14/24, logo left, nav centre, actions right | `header.tl-only-d`, `border-bottom:1px solid {{line}}` | n/a | d1440 | dDark | fail (for WP02): the inner div has no `box-sizing`, so it is content-box: 1200 + 48 padding = 1248 wide, left edge x=96, logo at x=120 (the reference agrees); the built logo is at x=144 |
| 2 | Desktop nav: How it works, Countries, Connect your AI, FAQ; 15 px / 500 / `muted`, gap 24 | `nav aria-label="Main"` | n/a | d1440 | dDark | pass |
| 3 | Language control is a 44 px bordered button (radius 10, `surface` bg, chevron) showing the language | `button aria-label="Language"`, `height:44px; border:1px solid {{line}}; border-radius:10px` | n/a | d1440 | dDark | fail: plain "English" text, no box, no chevron (reference: 44 px bordered button with chevron) |
| 4 | Theme control is a one-click light/dark toggle: a 44x44 bordered icon button (moon), starting from the system setting | `button aria-label="Switch light or dark theme"` | d390 | d1440 | d390D, dDark | fail (for WP02): shows the word "System" as text, opens a menu; the maintainer's answer is a one-click toggle as designed |
| 5 | Sign in: accent button, radius 8, 40 px min height, 14 / 600 | `a href=SignIn` in header | d390 | d1440 | d390D, dDark | allowed difference A2: built button is 44 px tall; the source says 40 (maintainer decision 2026-12-04, buttons ≥ 44 px) |
| 6 | Phone header: ONE row: logo, theme button, Sign in, menu button (44x44); padding 12/16; bottom border | `header.tl-only-p`, `display:flex; justify-content:space-between` | d390 | n/a | n/a | fail: logo on its own row, controls wrap to a second row (reference: one row) |
| 7 | Phone menu button: 44x44, bordered, three-line icon | `button aria-label="Open menu"` | d390 | n/a | n/a | pass |
| 8 | Footer: top border, text `techlatam · Free · No trackers` on the left, links Sources, Privacy, Terms, Remove my company, Support on the right (14 px, `muted`) | `footer`, `.tl-foot`, `.tl-foot-links` | d390 | d1440 | d390D, dDark | fail: text lacks "techlatam ·"; built adds a Countries link and says "Privacy policy" |
| 9 | Footer on phone: stacked, centred text and links | `.tl-foot{flex-direction:column; align-items:center; text-align:center}` | d390 | n/a | n/a | fail: left-aligned, not centred |
| 9a | Footer padding 28/24, so the bar is about 74 px tall at 1440 | `.tl-foot` `padding:28px 24px` | d390 | d1440 | d390D, dDark | fail: built footer is about 100 px tall (border at y=799, reference y=826) |
| 9b | Footer inner is content-box too: `.tl-foot` max 1200 + padding 24 gives content x=120…1320 at 1440 | `.tl-foot` `max-width:1200px; margin:0 auto; padding:28px 24px`, no `box-sizing` | n/a | d1440 | dDark | fail (for WP02): built footer content runs x=144…1296 |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 10 | Main: max 1200, centred, padding 40/24 (24/16 at 390) | `main.tl-main`, `.tl-main{padding:24px 16px}` | d390 | d1440 | d390D, dDark | fail: no 40 px main padding; the content block starts about 38 px higher than the reference (eyebrow at y=162, reference y=200 at 1440) |
| 11 | Content: one centred column, gap 16, padding 80 0, centred text | `div style="display:flex; flex-direction:column; align-items:center; gap:16px; padding:80px 0"` | d390 | d1440 | d390D, dDark | fail: built column is max 620 wide with its own padding but no main wrapper padding; spacing between eyebrow, heading, body and button differs from the reference (reference: gap 16, body-to-buttons tighter) |
| 12 | Footer sits at the bottom of the viewport (page min-height 100vh, `margin-top:auto`) | root `min-height:100vh`, `footer margin-top:auto` | d390 | d1440 | d390D, dDark | pass |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 13 | Eyebrow "ERROR 404": 12 px, 700, letter-spacing .08em, uppercase, `accentText` | `span` first in content | d390 | d1440 | d390D, dDark | fail: 13 px (width 84 against 76 in the reference), source says 12 |
| 14 | Heading: Space Grotesk 700, 36 px (30 px at 390), line height 1.1, letter-spacing -0.02em | `h1.tl-h1` | d390 | d1440 | d390D, dDark | fail: 42 px at 1440 (reference heading is about 12% narrower), line height 1.5 (computed 63 px); Space Grotesk is named in font-family but no face loads, so it falls back (document.fonts has no loaded face); font files belong to v0-10 |
| 15a | Body copy is the source wording: "The link may be old, or the job may have closed." | `p` text | d390 | d1440 | d390D, dDark | fail (for WP06): built says "The link may be old, or the page may have moved. Here is the way back." |
| 15 | Body: 16 px, line height 1.6, `muted` | `p` | d390 | d1440 | d390D, dDark | fail: built is 17 px, line height 1.625; source says 16 px / 1.6 |
| 16 | Wordmark: Space Grotesk 700, 22 px, "Latam" in `accentText` | header `a > span` | d390 | d1440 | d390D, dDark | fail: size 22 px is right, but Space Grotesk is not loaded (same cause as row 14) |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 17 | "Go home": accent fill, `onAccent` text, radius 12, padding 13/20, 15 / 600, min height 48 | `a href=Main` | d390 | d1440 | d390D, dDark | fail: built button is 52 px tall (source and reference 48: `min-height:48px`, padding 13/20) and its text is heavier than 15 / 600 |
| 18 | "Jobs by country": second button next to "Go home": `surface` fill, `line` border, `ink` text, same size, gap 12, wraps on phone | `a href=Countries` | d390 | d1440 | d390D, dDark | fail: link missing |
| 19 | No extra links row under the buttons | the source has none | d390 | d1440 | d390D, dDark | fail: built has a Sources / How it works / FAQ row |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 20 | Page bg `bg`, text `ink`; light #FBFAF7 / #14161A, dark #0E1116 / #F3F4F6 | root div, script `renderVals` | d390 | d1440 | d390D, dDark | pass |
| 21 | Muted text, borders and surfaces use `muted`, `line`, `surface` in both themes | script `renderVals` | d390 | d1440 | d390D, dDark | pass |
| 22 | Eyebrow and "Latam" use `accentText` (light #047857, dark #34D399) | script | d390 | d1440 | d390D, dDark | pass |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 23 | `langOpen`: listbox 200 px wide under the language button, right-aligned, `surface` bg, border, radius 14, shadow, padding 6; one 44 px row per language, check on the selected one | `sc-if {{langOpen}}`, `role="listbox"` | l390 | l1440 | l390D, lDark | fail: no check mark on the selected language; rows read "Switch to ...", not the language name |
| 24 | `menuOpen` (phone): right drawer, 86% wide, max 340, full height, `surface` bg, left border, over a scrim; header row with logo and close button; links How it works, Countries, Connect your AI, FAQ, Sources; language select and theme button; full Sign in button | `sc-if {{menuOpen}}`, `role="dialog"` | m390 | n/a | m390D | fail: built is an inline list under the header, no drawer, no scrim, no Sources, language or Sign in in it |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 25 | "Go home" goes to the home page | `a href="Main.dc.html"` | n/a | n/a | n/a | pass: `interactions/not-found.spec.ts` |
| 26 | "Jobs by country" goes to the countries page | `a href="Countries.dc.html"` | n/a | n/a | n/a | fail: link missing (spec marked `test.fail` until WP06) |
| 27 | Language button toggles the list; choosing a language closes it | `toggleLang`, `pick` | l390 | l1440 | l390D, lDark | pass: opens and Escape closes (spec); choice navigates to the other locale |
| 28 | Menu button toggles the drawer; scrim and close button close it | `toggleMenu`, `closeMenus` | m390 | n/a | m390D | open: opens and closes (spec); scrim close not built |
| 29 | Theme button toggles light and dark | `toggleTheme` | d390 | d1440 | d390D, dDark | fail (for WP02): built uses a three-way menu (System / Light / Dark); the design is a one-click toggle |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 30 | No transitions or animations are declared | no `transition` or `@keyframes` in the source | n/a | n/a | n/a | pass |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Source fonts load from Google Fonts | FR-012 (a rule forbids the third-party asset) | The built page self-hosts the fonts; the look must still match |
| A2 | A button drawn under 44 px is built at 44 px (Sign in: source 40 px, built 44). A button drawn at 44 px or taller matches exactly (Go home: 48, see row 17) | Maintainer decision 2026-12-04: a site-wide minimum of 44 px for buttons (buttons ≥ 44 px) | Touch-target size; everything else about the button must still match |

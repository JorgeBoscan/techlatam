# SignIn

Source: `docs/design/pages/SignIn.dc.html`. Built route: `/en/sign-in`. Evidence: `web/e2e/design/out/sign-in/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/SignIn.png`; the built `signedOut` images were compared with them side by side at 390 and 1440, light and dark. Fonts are the self-hosted ones from v0-10 (loaded, checked with `document.fonts`), so typography is measured, not marked `closed (WP15): fonts load, v0-10 merged`. The built `default` images also show the product's own session note (A5).

Evidence names: `s390` = `signedOut-390.png`, `s1440` = `signedOut-1440.png`, `s390D` = `signedOut-390-dark.png`, `sDark` = `signedOut-1440-dark.png`; `d390`, `d1440`, `d390D`, `dDark` = the same for `default-*`; `l1440` / `lDark` = `langOpen-1440.png` / `langOpen-1440-dark.png`; `m390` / `m390D` = `menuOpen-390.png` / `menuOpen-390-dark.png`.

**Two captures of the card.** The e2e build uses the in-memory stand-in API, which always has a signed-in person, so `default` shows the product's "already signed in" note above the button (note A5). `signedOut` is the card the design draws: with the page's scripts blocked, the browser keeps the static HTML the build prerenders, which is the card without a session note (what a visitor sees before the scripts run, and what a signed-out visitor sees once they have). Its header is the prerendered one (language links instead of the button), which is the shell's, not this page's. Every card measurement below was taken on `signedOut`, and on the hydrated page with the note removed (same numbers).

## Shell

WP02's shell (5047f70a) is already in this lane (it came in with the dependency-lane merges), so the images show the rebuilt shell; the shell is judged item by item in `Shell.md`. Rows below say only what this page shows.

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Desktop header: sticky, bottom border `line`, bg `bg`, inner max 1200, padding 14/24; logo, nav (How it works, Countries, Connect your AI, FAQ), language button, theme button, Sign in | `header.tl-only-d` | n/a | d1440 | dDark | pass: 73 px tall (14 + 44 + 14 + 1); logo at x=120, language button and Sign in at the right edge of the 1200 box, as in the reference. See `Shell.md` for the rest |
| 2 | Phone header: one row, logo, theme button, Sign in, menu button (44x44), padding 12/16 | `header.tl-only-p` | d390 | n/a | d390D | pass: one row, 69 px tall (12 + 44 + 12 + 1). At 360 px in Spanish it overflows the page by 0.9 px (a failing `responsive.spec.ts` case outside this package; see the handover) |
| 3 | Phone menu drawer: 86% wide, max 340, scrim, links, language select, theme button, full Sign in button | `sc-if {{menuOpen}}`, `role="dialog"` | m390 | n/a | m390D | pass: drawer, scrim, five links, language select, theme button and Sign in as in the source (judged in `Shell.md`) |
| 4 | Language list under the language button: 200 wide, radius 14, 44 px rows, check on the selected one | `sc-if {{langOpen}}`, `role="listbox"` | n/a | l1440 | lDark | pass: list opens under the button with a check on English (judged in `Shell.md`) |
| 5 | Footer: top border, `techlatam · Free · No trackers` left, five links right (14 px, `muted`); stacked and centred on phone | `footer`, `.tl-foot` | s390 | s1440 | s390D, sDark | closed (WP15): the footer's `leading-[normal]` makes it 74 px (was 77 where the source gives about 74) (1 + 28 + 28 + a `normal` 14 px line); the built text pins a 20 px line (`text-sm`), the references put the footer border at y=826 and the built page at 823. Shell, `Shell.md` / WP02 (the links keep the browser underline the source does not remove) |
| 6 | Header Sign in button is 40 px tall in the source | `a href=SignIn` in header | s390 | s1440 | s390D, sDark | allowed difference A2 (built 44, measured 44) |

## Layout

Measured with `getBoundingClientRect` on the built page (`signedOut`); the source value is the one in the first line of each row.

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 7 | Main is max 1200, centred, padding 40/24 (24/16 at 390); the wrapper adds 40 above and below, so the card starts 80 px under the header (64 at 390) | `main.tl-main`, `div style="padding:40px 0"` | s390 | s1440 | s390D, sDark | pass: card top 133 under a 69 px header (64) at 390; 153 under 73 (80) at 1440; page padding 24 / 16 and 40 / 24, wrapper 40 |
| 8 | Card is centred, max 440, full width up to that; at 390 the gutter is 16 | `.tl-card`, `max-width:440px; width:100%` | s390 | s1440 | s390D, sDark | pass: 358 wide at x=16 at 390; 440 wide at x=500 at 1440 (same as the reference). The page pads 24 / 16 px (40 / 24 at 1440) and the wrapper 40 px, asserted on those elements by `e2e/specs/sign-in.spec.ts`; the 8 px wider box that made up for a 20 px gutter is gone |
| 9 | Card padding 32 (16 at 390), radius 18, 1 px `line` border, `surface` bg, no shadow | `.tl-card` `padding:32px; border-radius:18px` | s390 | s1440 | s390D, sDark | pass: padding 16 / 32, radius 18, `box-shadow: none` |
| 10 | Card content: one column, gap 16, items stretched, text centred | `div style="display:flex; flex-direction:column; gap:16px; align-items:stretch; text-align:center"` | s390 | s1440 | s390D, sDark | pass: heading y=150 (card 133 + 1 + 16), subtitle +16 below it, button +16, consent +16 |
| 11 | Card height | sum of the rows above | s390 | s1440 | s390D, sDark | pass: 244 at 390 (design sum 244), 256.8 at 1440 (design sum 256.8; the reference's card spans y=153 to 409) |
| 12 | No horizontal page scroll; footer at the bottom of the viewport | root `min-height:100vh`, `footer margin-top:auto` | s390 | s1440 | s390D, sDark | pass: `scrollWidth` 390 and 1440; the footer ends at the viewport's bottom edge (footer height: row 5) |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 13 | Heading "Sign in to techlatam": Space Grotesk 700, 28 px (the `tl-h1` class is empty, so 28 at both widths), line height 1.1, letter spacing -0.02em | `h1` | s390 | s1440 | s390D, sDark | pass: 28 / 700 / 30.8 px / -0.56 px; the face is loaded (`document.fonts` has Space Grotesk, `loaded`) |
| 14 | Subtitle: Inter 14, line height 1.6, `muted` | `p` | s390 | s1440 | s390D, sDark | pass (v1-70, 2026-12-25, reverses the 2026-12-17 "email only" wording): the text is the source's "Free. We only use your Google name and email for your account." (es, pt equivalents), 14 px, `muted`; wraps to two lines at 390 and 1440, the card spans y=153 to 409 at 1440 as in the reference. Evidence `web/e2e/design/out/menu-display-name/sign-in-{390,1440}[-dark].png`, spec `account-menu-display-name.real.spec.ts` |
| 15 | Button label: inherits 16, weight 600, `ink` | `button` `font: inherit; font-weight:600` | s390 | s1440 | s390D, sDark | pass: 16 / 600; the label keeps a 22 px line box inside a button whose height is set by `min-height:48` |
| 16 | Consent text: 12, line height 1.6, `muted` | `p` | s390 | s1440 | s390D, sDark | pass: 12 / 19.2 px / rgb(82, 88, 102); wraps to two lines at 390 exactly where the reference does ("privacy" / "policy.") |
| 17 | Links in the consent text: `accentText` (`a{color:var(--tl-link)}`), default underline | `a href=Legal` | s390 | s1440 | s390D, sDark | pass: rgb(4, 120, 87) light, underline. The source declares no `text-decoration`, so the browser's underline applies (the references show none; the source wins, and WCAG 1.4.1 asks for a cue besides colour) |
| 18 | Base line height | globals.css | s390 | s1440 | s390D, sDark | pass: no sign-in element is taller than the design because of the base 1.5 (every text role above sets its own line height) |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 19 | "Continue with Google": flex, gap 10, centred, `line` border, `surface` bg, radius 8, padding 12/16, min height 48, full width | `button style="..."` | s390 | s1440 | s390D, sDark | pass: gap 10, radius 8, padding 12 16, 1 px border, bg `surface`, 324 / 374 wide x 48 tall |
| 20 | The button's icon: 18 px, left of the label | `svg width=18` (a circle with a line: the design's stand-in for the mark) | s390 | s1440 | s390D, sDark | allowed difference A3 (Google's official "G" at 18 px) |
| 21 | Button is a 48 px target (at or above the 44 px floor), so it matches exactly | `min-height:48px` | s390 | s1440 | s390D, sDark | pass: height 48; `elementFromPoint` at the centre and the four corners (10 px in) returns the button |
| 22 | Terms and privacy links: inline in a sentence | `a href=Legal` | s390 | s1440 | s390D, sDark | pass: inline text links (the WCAG 2.5.8 inline exception, 15 px tall on one line); targets `/en/terms`, `/en/privacy` |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 23 | Page `bg`, text `ink`; card `surface`, border `line`; muted text `muted`; links `accentText` | root div, `renderVals()` | s390 | s1440 | s390D, sDark | pass: light #FBFAF7 / #14161A, card #FFFFFF, border #E2DED5, muted #525866, link #047857 |
| 24 | Dark values: bg #0E1116, surface #181E28, ink #F3F4F6, muted #A7AFBC, line #2A3241, accentText #34D399 | `renderVals()` dark branch | n/a | n/a | s390D, sDark | pass: card is rgb(24, 30, 40) and body rgb(14, 17, 22), asserted by `e2e/specs/sign-in.spec.ts` |
| 25 | Text contrast AA in both themes | tokens | s390 | s1440 | s390D, sDark | pass: lowest text contrast measured over `main` is at least 4.5:1 in light and dark, at both widths (`e2e/specs/sign-in.spec.ts`); Lighthouse accessibility 100 on mobile and desktop, light and dark |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 26 | `langOpen` | `sc-if {{langOpen}}` | n/a | l1440 | lDark | pass (row 4) |
| 27 | `menuOpen` | `sc-if {{menuOpen}}` | m390 | n/a | m390D | pass (row 3) |
| 28 | The card the design draws (signed out) | the page's one content state | s390 | s1440 | s390D, sDark | pass (rows 7 to 25) |
| 29 | Already signed in: the design has no render for it | none in the source | d390 | d1440 | d390D, dDark | allowed difference A5 |
| 30 | Sign-in unavailable / sign-in failed (real mode only): no render in the design | none in the source | n/a | n/a | n/a | not reachable in the e2e build (stand-in API); drawn with the warning and danger state colours, covered by the unit tests in `sign-in-card.test.tsx` and by `e2e/specs/sign-in.real.spec.ts`. Only read, not captured |

## Interactions

Exercised by `web/e2e/design/interactions/sign-in.spec.ts` at both widths.

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 31 | "Continue with Google" starts sign-in | `button` | s390 | s1440 | n/a | pass: in the stand-in build it goes to `/en/today`; starting the hosted sign-in (redirect with PKCE) is `e2e/specs/sign-in.real.spec.ts` and the unit tests in `src/lib/auth`, which stub the sign-in host |
| 32 | The terms link goes to the legal page, the privacy link too | `a href="Legal.dc.html"` | s390 | s1440 | n/a | pass: `/en/terms` and `/en/privacy` |
| 33 | Language button: toggle list, pick a language | `toggleLang`, `pick` | n/a | l1440 | lDark | pass (shell, behaviour only): choosing Español goes to `/es/sign-in` with the Spanish heading; at 390 the select in the drawer does the same |
| 34 | Menu button toggles the drawer; close closes it | `toggleMenu`, `closeMenus` | m390 | n/a | m390D | pass (behaviour only, drawer look is row 3): opens, shows the Sign in link, closes |
| 35 | Theme button toggles light and dark | `toggleTheme` | s390 | s1440 | s390D, sDark | pass: the card turns rgb(24, 30, 40) |
| 36 | Keyboard focus is visible on the button and both links | no `:focus` style in the source | n/a | n/a | n/a | pass: the browser focus ring (outline `auto`, 1 px) on each, tested by `e2e/specs/sign-in.spec.ts` |
| 37 | Hover styles | none in the source | n/a | n/a | n/a | pass: none declared, none built |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 38 | No transitions or animations | no `transition` or `@keyframes` in the source | n/a | n/a | n/a | pass |

## Privacy and public-page rules

| # | Item | Source | Result |
|---|------|--------|--------|
| 39 | The public page shows no job title, company, score, description or job link (F19) | the source shows none | pass: asserted on the built page (no `a[href*="/jobs/"]`, no job-posting data, no job words) |
| 40 | No contact detail is stored or logged by the page: no `@` in local or session storage, cookies or the console | not in the source | pass: asserted by `e2e/specs/sign-in.spec.ts`; no auth code was changed in this package |

## Open items

| # | Item | Reason |
|---|------|--------|
| O1 | The footer is about 3 px taller than the source (row 5) | Shell file (WP02); `text-sm` pins a 20 px line where the source's `normal` gives about 17 px |
| O2 | A signed-out capture needs scripts blocked | The stand-in API has no signed-out answer for `GET /v1/me` (`src/lib/api-mock`, v0-10's file). Decision 2026-12-04 (coordinator): keep the no-script `signedOut` capture, which is the real prerendered output; a mock switch like `tl.e2eWaitlisted` belongs to `lib/api-mock` and WP15 may add it after consolidate |
| (closed) | The 20 px page gutter and the 8 px wider card | Fixed in this package: `page.tsx` pads 24 / 16 (40 / 24), the card box is no longer widened; test written first (it failed at 390) |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Source fonts load from Google Fonts | FR-012 | The built page self-hosts the fonts (v0-10); the look matches |
| A2 | The header Sign in button is 44 px where the source says 40 | Maintainer decision 2026-12-04: a site-wide minimum of 44 px for buttons | Touch-target size; the Google button (48) matches exactly |
| A3 | The icon on the Google button is Google's official "G" in its own colours, on a small fixed-light square (22 px, radius 4) | FR-012, web/AGENTS.md "Third-party logos" | Google's branding rules forbid recolouring; the square keeps the mark legible on the dark surface. The source's circle icon is a placeholder |
| A4 | In the dark theme the button label is `ink` (near-white); the source sets no colour on the button, so it would be the browser's black on a dark surface (the dark reference shows it almost invisible) | AA contrast (NFR-003); "text with no inherited colour uses the ink token" (maintainer rule) | Black on #181E28 fails contrast |
| A5 | When a session exists, a green note above the button says "You're already signed in — taking you to Today" and the button goes to the return page | v0-10 (T058 edge case); FR-015 (a state no render shows, built from the state colours: `accent-soft` / `accent-text`) | The stand-in API always has a session, so `default` shows it; a signed-out visitor never sees it |

# Waitlist

Source: `docs/design/pages/Waitlist.dc.html`. The waitlist is not a route of its own: the session provider shows it in place of any app page (and inside the sign-in page) for an account whose status is `waitlist`; it is built in `web/src/components/providers/waitlist-notice.tsx` (v0-10). The row drives `/en/today` with `localStorage.tl.e2eWaitlisted = "1"`, which makes the stand-in API answer `GET /v1/me` as a waitlisted account. Evidence: `web/e2e/design/out/waitlist/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Waitlist.png`, compared side by side at 390 and 1440, light and dark. Fonts are the self-hosted ones from v0-10 (loaded), so typography is measured.

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `d390D` = `default-390-dark.png`, `dDark` = `default-1440-dark.png`; `l1440` / `lDark` = `langOpen-1440.png` / `langOpen-1440-dark.png`; `m390` / `m390D` = `menuOpen-390.png` / `menuOpen-390-dark.png`.

**Files.** `waitlist-notice.tsx` was v0-10's file; it joined WP13's `owned_files` by amendment (mission branch 3c4c204d, 2026-12-04) and two things changed in it: the `-mx-1` and its comment went (the sign-in page now pads like the design), and the badge got `leading-[normal]`.

## WP15 note

The position block (row 18, "Your place #N") is built after WP16's contract field `waitlist_position` (`GET /v1/me`, present only while waitlisted) joined the lane: `waitlist-notice.tsx` shows it from the session, and the card shows nothing if the field is absent. The `test.fail` step in `interactions/waitlist.spec.ts` is now a measured test (label 12 px / 700 / uppercase / 0.96 px tracking, number 40 px display 700, gap 6) and `e2e/specs/waitlist.spec.ts` asserts the number is the only digit on the card. Screenshots opened at 390 and 1440, light and dark.

## Shell

WP02's shell (5047f70a) is already in this lane (it came in with the dependency-lane merges), so the images show the rebuilt shell, judged item by item in `Shell.md`.

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Desktop and phone header, phone drawer, language list, footer: the same shell as every public page | `header.tl-only-d`, `header.tl-only-p`, `sc-if {{menuOpen}}`, `sc-if {{langOpen}}`, `footer` | d390 | d1440 | d390D, dDark | pass for the header (69 / 73 px), drawer and language list as on the sign-in page; the footer is about 3 px taller than the source (`text-sm` pins a 20 px line), see SignIn.md row 5 and `Shell.md` |
| 2 | Header Sign in button 40 px in the source | `a href=SignIn` | d390 | d1440 | d390D, dDark | allowed difference A2 (built 44) |

## Layout

Measured with `getBoundingClientRect` on the built page.

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 3 | Main padding 40/24 (24/16 at 390) plus a 40 px wrapper: the card starts 80 px under the header (64 at 390) | `main.tl-main`, `div style="padding:40px 0"` | d390 | d1440 | d390D, dDark | pass: card top 133 under a 69 px header at 390; 153 under 73 at 1440 |
| 4 | Card is centred, max 520, gutter 16 at 390 | `.tl-card`, `max-width:520px; width:100%` | d390 | d1440 | d390D, dDark | pass: 358 wide at x=16 at 390; 520 wide at x=460 at 1440 (same as the reference). Inside the sign-in page the card is 358 / 520 too (asserted in `e2e/specs/sign-in.spec.ts`) |
| 5 | Padding 32 (16 at 390), radius 18, 1 px `line` border, `surface` bg, no shadow | `.tl-card` | d390 | d1440 | d390D, dDark | pass |
| 6 | Content: one column, gap 16, text centred, items stretched | `div style="display:flex; flex-direction:column; gap:16px; text-align:center"` | d390 | d1440 | d390D, dDark | pass: badge y=186, heading 226 (+16 under the badge), body 275, "Meanwhile" 363 at 1440 |
| 7 | Order: badge, heading, body, "Your place" block, "Meanwhile" text, two buttons | the source | d390 | d1440 | d390D, dDark | closed (WP15): the "Your place" block is built (row 18). The built card adds a Sign out button after the buttons (A4) |
| 8 | No horizontal page scroll | n/a | d390 | d1440 | d390D, dDark | pass: `scrollWidth` 390 and 1440 |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 9 | Heading "Thanks for signing up": Space Grotesk 700, 30 px, line height 1.1, letter spacing -0.02em (`tl-h1` is empty, so 30 at both widths) | `h1` | d390 | d1440 | d390D, dDark | pass: 30 / 700 / 33 px / -0.6 px, face loaded |
| 10 | Body: 15 px, line height 1.6, `muted`; the source says "We will email you at [email]"; that sentence is superseded (DECISIONS 2026-12-16), the built body reads "When your spot opens, you’ll have full access the next time you sign in with [email]" | `p` | d390 | d1440 | d390D, dDark | pass: 15 / 24 px / rgb(82, 88, 102); `[email]` is the person's own address (a placeholder for data), so the real text wraps to 3 lines at 1440 where the placeholder wraps to 2 |
| 11 | "Meanwhile you can browse the jobs by country or read how the service works.": 14, line height 1.6, `muted` | `p` | d390 | d1440 | d390D, dDark | pass: 14 / 22.4 px; two lines at both widths as in the reference |
| 12 | Badge text: 12 px, weight 600, padding 4/10, gap 6, radius 999, line height `normal` | `span` | d390 | d1440 | d390D, dDark | pass: `leading-[normal]` (Tailwind's `text-xs` had pinned a 16 px line, 24 px tall); the badge is now 23 px tall, as in the reference. Test written first, asserts `normal` and a height of 23 or less |
| 13 | Base line height | globals.css | d390 | d1440 | d390D, dDark | pass: nothing else on the card is taller than the design because of the base 1.5 (each text role sets its own line height) |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 14 | Badge "You are on the waitlist": full width of the card (a flex item stretches), text at the left, `accentSoft` bg, `accentText` text, no icon | `span style="display:inline-flex; ... background:{{accentSoft}}; color:{{accentText}}"` | d390 | d1440 | d390D, dDark | allowed difference A1 (warning colours and a clock icon; the badge is also full width, as in the source) |
| 15 | "Jobs by country" and "Sources": `surface` bg, `line` border, `ink` text, radius 8, 14 / 600, padding 9/14, min height 40, gap 12 between them, centred, wrap | `a href=Country`, `a href=Sources` | d390 | d1440 | d390D, dDark | allowed difference A2 for the height (built 44, source 40); width 139.6 and 85.6 (same as the reference), gap 12, radius 8, border, 14 / 600 all pass |
| 16 | Both buttons are tap areas of 44 or more with nothing over them | n/a | d390 | d1440 | n/a | pass: 44 px tall; `elementFromPoint` at the centre and the four corners (10 px in) returns the element |
| 17 | The source has no sign-out control | none | d390 | d1440 | d390D, dDark | allowed difference A4 |

## Missing block

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 18 | "Your place" label (12 px, 700, letter spacing .08em, uppercase, `accentText`) over "#[N]" (Space Grotesk 700, 40 px), gap 6 | `div` with two `span`s between the body and the "Meanwhile" text | d390 | d1440 | d390D, dDark | closed (WP15): built from `waitlist_position` (WP16's contract field); label and number measured in `interactions/waitlist.spec.ts` (12 px / 700 / uppercase / 0.96 px tracking in `accentText`; number 40 px, display face 700; gap 6). The block is left out when the API gives no position |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 19 | Page `bg`, text `ink`, card `surface`, border `line`, muted text `muted`, label `accentText` | `renderVals()` | d390 | d1440 | d390D, dDark | pass: same tokens as the sign-in card, asserted in `e2e/specs/sign-in.spec.ts` |
| 20 | Text contrast AA in both themes | tokens | d390 | d1440 | d390D, dDark | pass: lowest contrast in the card at least 4.5:1, light and dark (`e2e/specs/waitlist.spec.ts`); Lighthouse accessibility 100 on mobile and desktop, light and dark |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 21 | `langOpen`, `menuOpen` | `sc-if {{langOpen}}`, `sc-if {{menuOpen}}` | m390 | l1440 | m390D, lDark | pass (row 1) |
| 22 | The waitlist card | the page's one content state | d390 | d1440 | d390D, dDark | pass except rows 14 (A1), 15 (A2), 17 (A4) and 18 (open) |

## Interactions

Exercised by `web/e2e/design/interactions/waitlist.spec.ts` at both widths.

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 23 | "Jobs by country" goes to the country list | `a href="Country.dc.html"` | d390 | d1440 | n/a | pass: `/en/countries` |
| 24 | "Sources" goes to the sources page | `a href="Sources.dc.html"` | d390 | d1440 | n/a | pass: `/en/sources` |
| 25 | Language, menu and theme controls | `toggleLang`, `toggleMenu`, `toggleTheme` | m390 | l1440 | m390D, lDark | pass (behaviour only): Español shows "Gracias por registrarte"; the drawer opens and closes; the theme turns the card rgb(24, 30, 40) |
| 26 | Sign out leaves the waitlist for the landing page | not in the source | d390 | d1440 | n/a | pass: goes to `/en` |
| 27 | Keyboard focus is visible, in reading order | no `:focus` style in the source | n/a | n/a | n/a | pass: the browser focus ring on both links and the button |
| 28 | Hover styles | none in the source | n/a | n/a | n/a | pass: none declared, none built |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 29 | No transitions or animations | none in the source | n/a | n/a | n/a | pass |

## Privacy and public-page rules

| # | Item | Source | Result |
|---|------|--------|--------|
| 30 | The person's email is shown in their own browser and nowhere else: not in storage, cookies, the title, the address, the console or any request | the source shows `[email]` | pass: asserted by `e2e/specs/waitlist.spec.ts` on `/en/today` and `/en/sign-in` |
| 31 | No job title, company, score, description or job link on the card (F19) | the source shows none | pass: asserted on the built page |

## Open items

| # | Item | Reason |
|---|------|--------|
| O1 | Row 18, "Your place #N" | closed (WP15): built; the `test.fail` step is now a measured test |
| (closed) | Badge line height, the `-mx-1` and the sign-in page's 20 px gutter | Fixed (rows 4 and 12); tests written first, red at 390 and for the badge |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | The badge uses the warning colours (`warning-soft` / `warning`) and a clock icon, not `accentSoft` / `accentText` with no icon | Maintainer rule 2026-12-04: waiting-state badges use the warning colours plus an icon | A waiting state is not a success; the words carry the meaning and the icon backs the colour (AA contrast kept in both themes) |
| A2 | Buttons are 44 px tall where the source says 40 | Maintainer decision 2026-12-04: buttons have a site-wide minimum of 44 px | Touch-target size; widths, radius, border, type and gap match |
| A3 | Source fonts load from Google Fonts | FR-012 | Self-hosted fonts (v0-10) |
| A4 | A "Sign out" button after the two buttons | FR-015 (a control no render shows, built from the same button style) | A waitlisted person is signed in and the server refuses every other route; without it they have no way out |

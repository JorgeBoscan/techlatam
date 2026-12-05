# Shell (public header and footer, landing header, app header, account menu, drawers, tab bar, minimal header)

Sources: `docs/design/pages/NotFound.dc.html` (public header `header.tl-only-d` / `header.tl-only-p`, the `menuOpen` drawer, the language list, `<footer>`), `Main.dc.html` (the landing's own header, its 820 px menu and its footer), `Today.dc.html` (app header, account menu, phone drawer, bottom tab bar, `<footer>`) and `Maintenance.dc.html` (the minimal header). The other pages repeat these blocks (checked: Countries, Sources, Legal, SignIn, Waitlist for the public header; Applications, Settings, Profile, ConnectAI, JobDetail, Privacy, Admin for the app header). Built routes: `/en/sources` (public), `/en` (landing), `/en/today` (app); the row is `web/e2e/design/rows/shell.ts`, evidence `web/e2e/design/out/shell/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Sources.png` (public), `Main.png` and `Today.png`; the built `default`, `landingDefault` and `appDefault` images were compared with them side by side at 390 and 1440, light and dark. Fonts are the fallback until v0-10's self-hosted fonts merge: typography items that depend on the face are `closed (WP15): fonts load, v0-10 merged` (re-checked in WP15), and no size was changed to compensate.

Evidence names (all in `out/shell/`, 390 = `-390.png`, 1440 = `-1440.png`, dark = `-dark.png` added): `d` = `default` (public, `/en/sources`), `m` = `menuOpen` (phone drawer), `l` = `langOpen` (language list, desktop), `ld` = `landingDefault`, `lm` = `landingMenuOpen`, `a` = `appDefault`, `aa` = `appAcctOpen` (account menu, desktop), `al` = `appLangOpen` (language list in the app, desktop), `am` = `appMenuOpen` (app drawer, phone). Example: `d390` = `default-390.png`, `dDark` = `default-1440-dark.png`, `m390D` = `menuOpen-390-dark.png`.

Interactions are exercised by `web/e2e/design/interactions/shell.spec.ts` (both widths, one test per interaction), the layout and behaviour details by the unit tests next to each component.

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Public header (every page but the landing): sticky, bottom border `line`, bg `bg`; the inner box is content-box 1200 + 24 padding each side (padding 14/24), so at 1440 the logo is at x=120 and Sign in ends at x=1320 | `header.tl-only-d` > `div style="max-width:1200px; margin:0 auto; padding:14px 24px"`, no `box-sizing` | n/a | d1440 | dDark | pass: logo x=120, Sign in right edge 1320 (spec `geometry`); fixes NotFound rows 1 and 9b |
| 2 | Wordmark: text only, Space Grotesk 700, 22 px, letter-spacing -0.01em; "Tech" `ink`, "Latam" `accentText`; the link names itself "TechLatam home" | header `a > span` (`font-weight:700; font-size:22px; letter-spacing:-0.01em`) | d390 | d1440 | dDark, d390D | pass: size 22 px and spacing -0.22 px measured (spec `geometry`); closed (WP15): fonts load, v0-10 merged (the Space Grotesk face is not loaded yet) |
| 3 | Desktop nav (How it works, Countries, Connect your AI, FAQ): 15 px, gap 24, centred between the logo and the actions; the current item 600 `ink`, the others 500 `muted`; Countries is current on the countries and country pages | `nav aria-label="Main"`, `Countries.dc.html` header (`font-weight:600; color:{{ink}}`) | n/a | d1440 | dDark | pass (spec `public nav and footer`; unit `header.test.tsx`) |
| 4 | Language control: 44 px high bordered button (radius 10, `surface` bg, `line` border, 14/500 `ink`, padding 0 14, gap 10) showing the language name and a 14 px `muted` chevron; desktop only | `button aria-label="Language" aria-haspopup="listbox"` | n/a | d1440 | dDark | pass: fixes NotFound row 3. Accessible name starts with the visible text (WCAG 2.5.3, maintainer ruling): "English — Language", "Español — Idioma", "Português — Idioma"; the source's bare `aria-label="Language"` fails Lighthouse `label-content-name-mismatch` |
| 5 | Theme control: one 44x44 bordered icon button (radius 10, `surface`, `line` border) with the 18 px moon icon, no text, no popup; starts from the system setting and flips light and dark on each click (maintainer decision 2026-12-04) | `button aria-label="Switch light or dark theme"`, `toggleTheme` | d390 | d1440 | d390D, dDark | pass: fixes NotFound rows 4 and 29 (spec `theme toggle`) |
| 6 | Sign in: `accent` fill, `onAccent` text, 1 px `accent` border, radius 8, padding 9/14, 14/600, min height 40 | `a href=SignIn` | d390 | d1440 | d390D, dDark | allowed difference A2: built 44 px high; padding 9/14 and radius 8 as drawn |
| 7 | Phone header (390): ONE row, padding 12/16, gap 8: logo left, then theme toggle, Sign in, 44x44 menu button; no nav, no language control in the bar | `header.tl-only-p` | d390 | n/a | d390D | pass: one row, menu button right edge at x=374 (spec `app bar` checks the same bar in the app); fixes NotFound row 6; the language moved into the drawer, see decision D1 |
| 8 | Menu button: 44x44, bordered, three-line icon, `aria-haspopup="dialog"`, `aria-expanded` | `button aria-label="Open menu"` | d390 | n/a | d390D | pass: fixes the missing `aria-haspopup` (spec `public drawer`) |
| 9 | Landing header (`/en`): its own markup; padding 14/24 at every width; nav and language hidden at 820 px and below, menu button shown; Sign in padding 10/16, no border | `Main.dc.html` header, `.tl-nav`, `.tl-wide`, `.tl-menu`, `@media (max-width:820px)` | ld390 | ld1440 | ld390D, ldDark | pass (spec `landing header`, including 700 px where a page still shows its full bar); the hero below is WP04 |
| 10 | App header, desktop: sticky, `line` bottom border; inner content-box 1200 + padding 12/24; logo (links to the landing page, `Main.dc.html`, as on every page), nav Today / My applications / Profile / Connect your AI, then language, theme and avatar | `header.tl-only-d` in `Today.dc.html` | n/a | a1440 | aDark | pass (spec `app header and account menu`) |
| 11 | App nav: 15 px, gap 24; the current item 600 `ink` with a 2 px `accent` underline (padding 8/0), the others 500 `muted` with a transparent underline; follows the route | `nav aria-label="Main"` > `a aria-current="page"` | n/a | a1440 | aDark | pass: the link is a 44 px target, the underline hangs on an inner span so it sits where drawn |
| 12 | Avatar: 44 px round, `accentSoft` fill, `accentText` initials 14/700, `aria-haspopup="menu"` | `button aria-label="Account menu"` | n/a | aa1440 | aaDark | open: backend gap (the name is "A — Account menu": the visible initial, then the label); the session has an email and no `name`, so the avatar shows the first letter of the email, not two initials |
| 13 | App header, phone: logo, theme toggle, 44x44 menu button (`aria-haspopup="dialog"`), padding 12/16; no nav, language or avatar in the bar | `header.tl-only-p` in `Today.dc.html` | a390 | n/a | a390D | pass (spec `app bar, drawer and tab bar`) |
| 14 | Bottom tab bar (phone): sticky at the bottom, `surface`, `line` top border; five equal tabs Today / Applications / Profile / Connect AI / Menu; each an icon (22 px) above a 12 px label, min height 56; current tab 700 `accentText`, the others 500 `muted`; Menu opens the drawer (`aria-haspopup="dialog"`, accessible name "Menu — Open menu": the visible label first, WCAG 2.5.3; the source's `aria-label="Open menu"` does not start with it) | `nav.tl-only-p aria-label="Main" style="position:sticky; bottom:0"` | a390 | n/a | a390D | pass: bar bottom at y=844, height at least 56 (spec); the design names it "Main", the build keeps "Primary" so the two navs have different names |
| 15 | Footer: `line` top border; inner content-box 1200 + padding 28/24, 14 px `muted`; "TechLatam · Free · No trackers" left; Sources, Coverage, Privacy, Terms, Remove my company, Support right (gap 16/20), underlined; about 74 px tall on one row; at 1440 the text starts at x=120 and Support ends at x=1320 | `<footer>`, `.tl-foot`, `.tl-foot-links` | d390 | d1440 | d390D, dDark | pass: fixes NotFound rows 8, 9a and 9b; no Countries link, "Privacy" not "Privacy policy"; "Coverage" added after Sources by v0-18 (no render shows it; same link style); links underlined (the source sets no `text-decoration`; the reference image shows none, the source wins); phone, see 16 and A3 |
| 16 | Footer on phone: stacked, centred text and links (`flex-direction:column; align-items:center; text-align:center`, links `justify-content:center`) | `.tl-foot` `@media (max-width:640px)` | d390 | n/a | d390D | pass: fixes NotFound row 9; on the landing the stack applies at 820 px (`Main.dc.html`) |
| 17 | App footer: under every app page; hidden on a phone on Today and the job page (the design puts it in the desktop block there), shown on a phone on the other app pages | `<footer>` position in `Today.dc.html` and `JobDetail.dc.html` against `Applications.dc.html` | a390 | a1440 | aDark | pass (spec: hidden at 390 on Today, shown on Applications) |
| 18 | Minimal header (Maintenance): logo and avatar menu only, padding 12/24 at every width, no nav, language or theme control, no footer | `Maintenance.dc.html` `<header>` | n/a | n/a | n/a | closed (WP15): the component `MinimalHeader` is built and unit-tested and the maintenance page renders it (screenshots opened) (`minimal-header.test.tsx`; it mounts `ThemeKeeper` like the other headers, so a stored dark theme survives a language switch), but the maintenance page is WP06's: WP06 renders it and takes the screenshots |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 19 | Header bar height at 1440: 73 px public (44 px controls + 14/14 padding + border), 69 px app (12/12) | padding in rows 1 and 10 | n/a | d1440, a1440 | dDark, aDark | pass: compared with the references |
| 20 | Page shell: `min-height:100vh` flex column, footer pushed to the bottom (`margin-top:auto`); the tab bar sits below the footer on a phone | root div, `footer margin-top:auto` | d390, a390 | d1440, a1440 | d390D, dDark | pass (e2e `public-shell.spec.ts` short-page test) |
| 21 | No horizontal page scroll at 390 or 1440 with the menus closed | NFR | d390 | d1440 | n/a | pass (spec `every width`) |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 22 | Nav 15 px / 500 (600 when current); language button 14 / 500; Sign in 14 / 600; footer 14; account email 13 `muted`; menu rows 15 / 500; tab labels 12 | inline styles in rows 3 to 15 | d390, a390 | d1440, a1440 | dDark, aDark | pass for sizes and weights; closed (WP15): fonts load, v0-10 merged (Inter falls back until v0-10) |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 23 | Language list: `role="listbox"` 200 px wide, right-aligned 54 px under the button, `surface`, `line` border, radius 14, menu shadow, padding 6; one 44 px `role="option"` row per language (English, Español, Português), 15/500, radius 10, padding 0 12, a 16 px `accentText` check on the selected one | `div role="listbox" aria-label="Language"`, `button role="option" aria-selected` | n/a | l1440, al1440 | lDark, alDark | pass: fixes NotFound row 23 (spec `language button and list`) |
| 24 | Account menu: `role="menu"` 260 px wide, 54 px under the avatar, `surface`, `line` border, radius 14, menu shadow, padding 6; who is signed in (padding 10/12/8), a separator, Settings, Privacy center, FAQ (44 px rows, radius 10, 15/500 `ink`), a separator, Sign out in `danger` | `div role="menu" aria-label="Account"` | n/a | aa1440 | aaDark | open: no name line (backend gap, row 12); Add a job and "Admin (admins only)" are not built (no route; the item set must not depend on the role, `nav-items.test.ts`), see Open items |
| 25 | Drawer (public): `role="dialog" aria-modal`, 86% wide, max 340, full height, `surface`, `line` left border, padding 12, gap 4, over a scrim; head row (logo, 44x44 close button); nav links 44 px, radius 10, 15/500 `ink`: How it works, Countries, Connect your AI, FAQ, Sources; a rule, the language select (44 px, radius 10, chevron) and the theme toggle; Sign in (48 px, radius 12, padding 13/20, 15/600) | `sc-if {{menuOpen}}` in `NotFound.dc.html` | m390 | n/a | m390D | pass: width 335 px at 390; the select keeps its own width (about 125 px) and the theme button follows it (the span around the select is a flex item that does not grow); fixes NotFound row 24; open: the scrim colour, see Open items |
| 26 | Drawer (app): the same shell with who is signed in (40 px round avatar, email 13 `muted`), Settings / Privacy center / FAQ, a separator, Sign out in `danger`, then the language select and theme toggle; the logo links to the landing page | `sc-if {{menuOpen}}` in `Today.dc.html` | am390 | n/a | am390D | pass (the select keeps its own width, as in row 25); open: no name, no Add a job, no Admin (rows 12 and 24) |
| 27 | Landing menu: not a drawer but a panel under the bar: nav links 17/500 `ink`, padding 14/0, a `line` rule under each; then the Language label (15 `muted`) with the select, which keeps its own width | `nav aria-label="Menu"` in `Main.dc.html` | lm390 | n/a | lm390D | pass (spec `landing header`, which measures the select) |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 28 | Bar, page and footer `bg`; text `ink`; muted text, borders, surfaces `muted`, `line`, `surface`; wordmark accent, current-tab and check `accentText`; avatar `accentSoft`/`accentText`; Sign in `accent`/`onAccent`; Sign out `danger`; light and dark values from `renderVals()` | script `renderVals` | d390, a390 | d1440, a1440 | d390D, dDark, aaDark | pass: the semantic variables of `colors.css` only; text contrast 4.5:1 or more in light and dark (spec `text contrast`) |
| 29 | Scrim: `rgba(20,22,26,.45)` light, `rgba(0,0,0,.6)` dark | `scrim` in `renderVals()` | m390 | n/a | m390D | closed (WP15): the `--color-scrim` token exists (WP10) and the drawer uses it, light 45% and dark 60%; pinned by the journey spec `focus-and-session` |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 30 | `menuOpen` (phone, public): the drawer in row 25 | `sc-if {{menuOpen}}` | m390 | n/a | m390D | pass |
| 31 | `langOpen`: the language list in row 23, public and app | `sc-if {{langOpen}}` | n/a | l1440, al1440 | lDark, alDark | pass |
| 32 | `acctOpen` (desktop, app): the account menu in row 24 | `sc-if {{acctOpen}}` | n/a | aa1440 | aaDark | pass with the open items of row 24 |
| 33 | `menuOpen` (phone, app): the drawer in row 26 | `sc-if {{menuOpen}}` | am390 | n/a | am390D | pass with the open items of row 26 |
| 34 | `menuOpen` (landing): the panel in row 27 | `sc-if {{menuOpen}}` in `Main.dc.html` | lm390 | n/a | lm390D | pass |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 35 | Language button toggles the list; choosing a language closes it and goes to the same page in that language (maintainer decision); Escape and a click elsewhere close it; focus returns to the button; arrow keys move | `toggleLang`, `pick` | n/a | l1440 | lDark | pass (spec `language button and list`; unit `locale-menu.test.tsx`) |
| 36 | Theme button flips light and dark, starting from the system setting; the choice survives a reload and a language switch (the page stays dark after switching language with dark stored: bug fixed; the e2e test failed against the old code first) | `toggleTheme` | d390 | d1440 | d390D, dDark | pass (spec `theme toggle`, `language switch with the dark theme stored`) |
| 37 | Menu button opens the drawer (the bar's button and the tab bar's Menu tab); the close button, the scrim and Escape close it; focus goes back to the opener; focus stays inside while it is open | `toggleMenu`, `closeMenus` | m390, am390 | n/a | m390D, am390D | pass (spec `public drawer`, `app bar, drawer and tab bar`) |
| 38 | Avatar toggles the account menu; opening it closes the language list and the reverse (any click outside closes the other); Sign out leaves for the landing | `toggleAcct` | n/a | aa1440 | aaDark | pass (spec `app header and account menu`) |
| 39 | Nav links, tab bar tabs and drawer links navigate; `aria-current` follows the route | `href`s | a390 | a1440 | aDark | pass |
| 40 | Hover and focus: the design declares no hover style; keyboard focus shows the browser's focus ring on every control (outline width > 0) | none declared | d390 | d1440 | n/a | pass (spec `every width`) |
| 41 | With JavaScript off, a phone still has a language control (plain links in the header) | FR-008, NFR-010 | d390 | n/a | n/a | pass (spec: `<noscript>` links at 390 on `/en` and `/en/sources`) |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 42 | No transitions or animations are declared in any of the shell blocks | no `transition` or `@keyframes` | n/a | n/a | n/a | pass: none added |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Source fonts load from Google Fonts | FR-012 | The built page self-hosts the fonts; until v0-10 merges they fall back |
| A2 | Sign in is built 44 px high (source 40) | Maintainer decision 2026-12-04: buttons are at least 44 px | Touch target; padding, radius and weight as drawn. The drawer's Sign in (48) and the 44 px controls match exactly |
| A3 | Footer links keep a 44 px target without changing the layout. Each link's box is 44 px tall and 20 px wider than its text (`min-h-11`, `px-2.5`); negative margins (`-my-[13.5px]`, `-mx-2.5`) give that space back, so the visible gaps are the design's 20 px between links in a row and 33 px between rows (17 px line + 16 px gap), and the bar is as tall as the design's. The boxes of two stacked rows overlap by 11 px; each link's own text stays inside its own box | Maintainer decision 2026-12-04: the tap target is at least 44 px while the visible size follows the design (replaces the earlier `min-w-11`, which widened "Terms" and made its gap 25 px) | The visible look is exactly the design's; only the tap area is larger. Spec `every width` measures the gaps and the 44 px boxes |
| A4 | The drawer's scrim is Radix's overlay (a `div`), not a second "Close menu" button | Accessibility: one close control, modal focus handling | Clicking it closes the drawer, as in the design |
| A5 | The app header and drawer show the email only, with an initial from the email | Backend gap (no `name` on the session) | Not faked; see Open items |
| A6 | The landing and the pages differ in the header (820 vs 640 px, panel vs drawer) | The design: `Main.dc.html` is its own markup | Both built from source |

## Open items (for the orchestrator)

1. Scrim token: `scrim` (`rgba(20,22,26,.45)` light, `rgba(0,0,0,.6)` dark) is in `renderVals()` but not in `colors.css`; WP10 owns that file.
2. Add a job and "Admin (admins only)" in the account menu and drawer have no route; `Privacy center` points at Settings' data-rights section.
3. The session has no `name`; the design shows a name and two initials.
4. `rows/not-found.ts` and `interactions/not-found.spec.ts` drove the old language menu (`menuitem`, button visible on a phone). The workspace has since moved both files into WP02's owned files (commit e38d5d96), so the edits to them are WP02's own: they now skip the language-button steps on a phone and use the `listbox` / `option` roles. `docs/design/checklists/NotFound.md` (WP06's) is not edited here; its theme and menu rows (4, 29, 3, 6, 24, 23) are fixed by this shell.
4a. Out-of-map edit: `web/e2e/specs/a11y.spec.ts` (WP15's file) changes two tests that opened the old menus. "language menu open" became "language list open" (desktop only, role `listbox`), and "theme menu open" became "menu drawer open" (phone only, the dialog), because the language menu is a listbox now and the theme control is a one-click toggle with no menu to open. The accessibility scan they run is unchanged. WP15 should keep these when it takes over the file.
5. The maintenance page (WP06) renders `MinimalHeader`.

## Decisions to record (WP15 copies them into `docs/DECISIONS.md`)

- D1: On a phone the language control is in the drawer (a select), as in the design; the bar has none (v0-10 measured the wrap). The no-JS fallback is a `<noscript>` row of plain links in the header. This supersedes the 2026-12-01 (WP21) placement; the no-JS requirement (FR-008) still holds.
- D2: The theme control is a one-click light/dark toggle starting from the system setting (maintainer, 2026-12-04); the stored choice is re-applied when a header mounts, which fixes the page rendering light after a language switch with dark stored.
- D3: Public nav items follow the design: on every page but the landing, Countries goes to `/countries` and Connect your AI to `/connect` (a sign-in redirect for visitors); on the landing all four are its own anchors.
- D4: Label in Name (WCAG 2.5.3, level A; maintainer ruling 2026-12-04, the same as the hero's): a shell control that shows text has an accessible name that starts with that text. Language button "English — Language"; avatar "A — Account menu"; phone Menu tab "Menu — Open menu"; the Spanish and Portuguese logo names are "TechLatam — inicio" / "TechLatam — início" (the visible text "TechLatam" first; `nav.home` now serves the app header and drawer too). The theme toggle, the header menu button and the drawer close button are icon-only (no visible text), so the rule does not apply to them, and Lighthouse does not flag them. Proven by `web/src/components/shell/label-in-name.test.tsx` (every shell control that shows text, en/es/pt) and Lighthouse `label-content-name-mismatch` on `/en`, mobile and desktop.

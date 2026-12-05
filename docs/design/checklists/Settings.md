# Settings

Source: `docs/design/pages/Settings.dc.html`, read as text only. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Settings.png`. Built page: `/en/settings` (row `web/e2e/design/rows/settings.ts`, interactions `web/e2e/design/interactions/settings.spec.ts`). Evidence: `web/e2e/design/out/settings/<state>-<width>[-dark].png`.

The page also carries two things no render draws, built from the design system and its tokens (FR-015): the data-rights card ("Your data": download, delete) and the delete confirmation dialog, plus the post-deletion page `/en/account-deleted` (row state `accountDeleted`).

Shorthand in the evidence columns: `d` = `default`, `dc` = `deleteConfirm`, `dr` = `deleteConfirmReady`, `ad` = `accountDeleted`, `ao` = `acctOpen`; each is `<state>-390.png`, `<state>-1440.png`, `<state>-1440-dark.png` under `web/e2e/design/out/settings/`.

Standing notes for this page:
- **Shell:** the lane has the old header, footer and tab bar. Every shell row is `closed (WP15): WP02's shell is in the integrated build`.
- **Site line height:** the site's base line height (1.5, `globals.css`) moves to `normal` in WP15. Text without its own line height is taller than the design until then; each such case is marked `closed (WP15): the site line height is now `normal`, re-measured by the design suite` with the numbers.
- **Fonts:** the real fonts are in (v0-10). Typography is measured, not waived.

## 1. Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1.1 | Desktop header: wordmark, four nav links (Today, My applications, Profile, Connect your AI), language menu, theme button, account avatar | `header.tl-only-d` | n/a | d-1440 | d-1440-dark | closed (WP15): WP02's shell is in the integrated build |
| 1.2 | Phone header: wordmark, theme button, menu button; menu drawer | `header.tl-only-p`, `menuOpen` | d-390 | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |
| 1.3 | Footer: "TechLatam · Free · No trackers" and five links; stacked and centred on a phone (`.tl-foot`) | `footer` | d-390 | d-1440 | d-1440-dark | closed (WP15): WP02's shell is in the integrated build |
| 1.4 | Phone bottom tab bar: Today, Applications, Profile, Connect AI, Menu (Menu in `accentText`, 700) | `nav.tl-only-p` | d-390 | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 2.1 | Page column: max 1200, centred, padding 32 / 24 (24 / 16 at 640 and below) | `main.tl-main` | d-390 | d-1440 | d-1440-dark | pass (spec "the page column": 16 / 24 px side padding at 640 / 641; measured x = 16 and 144) |
| 2.2 | Column of cards with a 20 px gap | `main > div` `gap: 20px` | d-390 | d-1440 | d-1440-dark | pass (spec: 20 px between Account and Language and theme) |
| 2.3 | Section card: radius 18, 1px `line` border, `surface` fill, padding 24 (16 on a phone) | `.tl-card` | d-390 | d-1440 | d-1440-dark | pass (spec: 18 / 1 px / 24 or 16 on all five cards) |
| 2.4 | Card content is a 14 px column: heading, content, note | first three cards `gap: 14px` | d-390 | d-1440 | d-1440-dark | pass (Account: h2 at card top + 24, email label 14 px under the heading box; read in the images) |
| 2.5 | Account form grid `repeat(auto-fit, minmax(200px, 1fr))`, gap 16: one field filling the card width | `#acc-email` wrapper | d-390 | d-1440 | d-1440-dark | pass (email box 324 px at 390, 1102 px at 1440 = card inner width) |
| 2.6 | Language and theme: two fields in a wrapping row, gap 24, sized to their content | `display:flex; flex-wrap:wrap; gap:24px` | d-390 | d-1440 | d-1440-dark | pass (selects 124 and 104 px wide at both widths; 24 px apart) |
| 2.7 | Privacy and tokens link cards: a wrapping row, gap 16, each `flex: 1 1 260px`; two columns on desktop, stacked on a phone | last row | d-390 | d-1440 | d-1440-dark | pass (spec: 16 px gap, same top at 1440; stacked 16 px apart at 390; 568 px each at 1440) |
| 2.8 | No horizontal page scroll | repo rule | d-390 | d-1440 | n/a | pass (spec; scrollWidth 390 and 1440) |
| 2.9 | The 640 / 641 px switch | `<style>` `@media (max-width: 640px)` | n/a | n/a | n/a | pass (spec "the 640 / 641 px switch": at 640 h1 30, card padding 16, column padding 16; at 641 34, 24, 24; fails if the breakpoint moves) |
| 2.10 | Card heights equal the design's | derived | d-390 | d-1440 | n/a | closed (WP15): the site line height is now `normal`, re-measured by the design suite. Built 1440: Account 193.6, Language and theme 192.3, link cards 130, against 190, 188, 130 read from the reference. The extra 2 to 4 px is the labels (19.5 px at line height 1.5) and the 13 px notes' text boxes |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 3.1 | h1 "Settings": Space Grotesk 700, 34 px (30 on a phone), line height 1.1, letter spacing -0.02em | `h1.tl-h1` | d-390 | d-1440 | d-1440-dark | pass (measured 30 px / 33 px line / -0.6 px at 390; 34 px / 37.4 px / -0.68 px at 1440; family `spaceGrotesk`) |
| 3.2 | Card h2 (Account, Language and theme): Space Grotesk 700, 20 px, line 1.2, -0.01em; unchanged on a phone (`class=""`) | `h2` | d-390 | d-1440 | d-1440-dark | pass (20 px, line 24 px) |
| 3.3 | Link-card h2 (Privacy, AI assistant tokens): 18 px, same face | link-card `h2` | d-390 | d-1440 | d-1440-dark | pass (18 px, line 21.6 px) |
| 3.4 | Field labels 13 px / 600 (Email, Language, Theme) | `label`, `span` `font-size:13px; font-weight:600` | d-390 | d-1440 | d-1440-dark | pass (spec: 13 px / 600). Line box 19.5 px against the design's `normal`: closed (WP15): the site line height is now `normal`, re-measured by the design suite |
| 3.5 | Hints 13 px, line 1.55 (email) and 1.6 (language), `muted` | `#acc-email-hint`, hint `p` | d-390 | d-1440 | d-1440-dark | pass (measured 20.1 px and 20.8 px lines) |
| 3.6 | Link-card sentence 14 px, line 1.6, `muted`; link 14 px, `accentText` | link-card `p`, `a` | d-390 | d-1440 | d-1440-dark | pass (22.4 px lines). Link box 20 px on desktop (line height 1.5), the design's text box is about 17: closed (WP15): the site line height is now `normal`, re-measured by the design suite |
| 3.7 | Select text 14 / 500; email text 15 `muted` | `select`, `#acc-email` | d-390 | d-1440 | d-1440-dark | pass (read in the images and the spec's computed radius, padding) |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 4.1 | Email field: disabled, `panel` fill, `muted` text, radius 10, 46 px high, padding 0 40px 0 14px, `not-allowed` cursor, opacity 1, lock icon 16 px at right 14 | `input#acc-email` + svg | d-390 | d-1440 | d-1440-dark | pass (spec: 46 px, 14 / 40 padding, radius 10, cursor, disabled, described by the hint) |
| 4.2 | Selects: native, `appearance: none`, 44 px, radius 10, 40 px right padding, 14 px chevron `muted`, sized to content (about 124 and 104 px) | `select#set-lang`, `#set-theme` | d-390 | d-1440 | d-1440-dark | pass (spec: 44 px, radius 10, padding-right 40, widths 124 / 104). `min-w-[160px]` removed as WP03 asked |
| 4.3 | Email card: "Daily digest" switch (40 x 22) with its sentence, a rule, "Minimum score for the digest" number field (46 px), the always-sent note | `input#dig`, `input#thr` | n/a | n/a | n/a | decided 2026-12-05 (maintainer): not in v0 (F10 is outside v0). The API has no digest or threshold field (`PATCH /v1/me/settings` takes `locale` and `theme`; `Session` has neither) and the digest is F10, outside v0. Not built; no fake field. Reported to the orchestrator |
| 4.4 | Link cards: heading, sentence, link "Open the Privacy center" / "Manage tokens" | last row | d-390 | d-1440 | d-1440-dark | pass, with the Privacy difference in section 9 |
| 4.5 | Data-rights card (built, no render): heading 20 / 700, sentence 14, two rows in the Email card's row layout (text left 15 / 600 and 13 `muted`, control right, `line` rule between) | no source; the Email card's rows | d-390 | d-1440 | d-1440-dark | pass (images) |
| 4.6 | Buttons (built): radius 12, 48 px high, 15 / 600, padding 13 / 20. Secondary: `surface`, `ink`, `line` border. Danger trigger: `danger` border and text on `surface`. Danger confirm: `danger` fill, `bg` text | TokenRevoke.dc.html "Cancel", "Revoke token" | dc-390 | dc-1440 | dc-1440-dark | pass (spec: 48 px at `line-height: normal`, radius 12, 15 px / 600). Natural height 50.5 px at line height 1.5: closed (WP15): the site line height is now `normal`, re-measured by the design suite |
| 4.7 | Delete dialog (built): 480 px panel, radius 18, padding 28, 72 px from the top; full screen on a phone (no radius, padding 16); title 24 Space Grotesk, 44 px close button, 15 / 1.6 sentence, field, footer right-aligned with 12 px gap | TokenRevoke.dc.html `.tl-dlg` | dc-390 | dc-1440 | dc-1440-dark | pass (spec: y 72, width 480, radius 18, padding 28; phone 0, 0, 390 x 844, padding 16; close 44) |
| 4.8 | Account-deleted page (built, no render), on the message page's scale (NotFound.dc.html `h1.tl-h1` and its buttons): public header and footer; main block padded 40 / 24 (24 / 16 up to 640 px, switching at 641) around a centred 80 px block with a 16 px gap; h1 36 / 1.1 / -0.02em (30 on a phone); sentence 16 / 1.6 `muted`; accent button 15 / 600, padding 13 / 20, radius 12, 48 px high | NotFound.dc.html | ad-390 | ad-1440 | ad-1440-dark | pass (spec "Farewell page type scale": measured 36 px / 39.6 px / -0.72 px and 30 px / 33 px / -0.6 px, 16 px / 25.6 px, 13 / 20, radius 12, 48 px, paddings; at 640 and 641 px). Header and footer: closed (WP15): WP02's shell is in the integrated build |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 5.1 | Page `bg`, text `ink`; cards `surface` with `line` border; notes `muted` | root `div` | d-390 | d-1440 | d-1440-dark | pass (utility classes `bg-bg`, `text-text`, `bg-surface`, `border-border`, `text-muted`; no literals) |
| 5.2 | Email field fill `panel`, text `muted` | `#acc-email` | d-390 | d-1440 | d-1440-dark | pass. Contrast 6.31:1 light, 7.97:1 dark |
| 5.3 | Links `accentText` | `a{color:var(--tl-link)}` | d-390 | d-1440 | d-1440-dark | pass. 5.48:1 on `surface` light, 8.70:1 dark |
| 5.4 | Danger: border and text on `surface` 6.57:1 light, 6.01:1 dark; solid button `bg` on `danger` 6.30:1 light, 6.79:1 dark; alert `danger` on `danger-soft` 5.45:1 / 5.00:1 | `danger`, `dangerSoft` | dc-390 | dc-1440 | dc-1440-dark | pass (computed from `colors.css`; axe in `make e2e` `a11y.spec.ts` covers the page in both themes) |
| 5.5 | Dark theme values | `renderVals()` | n/a | n/a | d-1440-dark | pass (images) |

## 6. States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 6.1 | Default | no `<sc-if>` in the content | d-390 | d-1440 | d-1440-dark | pass |
| 6.2 | `acctOpen`: the header's account menu | `<sc-if value="{{acctOpen}}">` | n/a | ao-1440 | ao-1440-dark | closed (WP15): WP02's shell is in the integrated build (desktop only; the phone has the drawer) |
| 6.3 | `menuOpen`: the phone menu drawer | `<sc-if value="{{menuOpen}}">` | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |
| 6.4 | `langOpen`: the header language list | `<sc-if value="{{langOpen}}">` | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |
| 6.5 | Delete confirmation, and armed (built) | no source | dc-390, dr-390 | dc-1440, dr-1440 | dc-1440-dark, dr-1440-dark | pass |
| 6.6 | Error and in-flight notes (built): language save failure, download progress and failure, deletion failure | `role="alert"` / `role="status"` | n/a | n/a | n/a | pass by unit tests only (`settings-view.test.tsx`, `export.test.tsx`, `delete-account.test.tsx`); not photographed |

## 7. Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 7.1 | Language select applies | `select#set-lang` | spec | spec | n/a | pass (spec: choosing Español goes to `/es/settings`, heading "Configuración") |
| 7.2 | Theme select applies | `select#set-theme` | spec | spec | n/a | pass (spec: Dark puts `dark` on `html` at once, Light removes it) |
| 7.3 | Digest switch toggles | `input#dig` | n/a | n/a | n/a | decided 2026-12-05 (maintainer): not in v0 (F10 is outside v0) (see 4.3) |
| 7.4 | "Open the Privacy center" navigates | `a href="Privacy.dc.html"` | spec | spec | n/a | pass, to `#data-rights` on this page (section 9; spec checks the URL and that the card is in view) |
| 7.5 | "Manage tokens" navigates | `a href="ConnectAI.dc.html"` | spec | spec | n/a | pass (spec: `/en/connect`) |
| 7.6 | Delete opens a confirmation; Cancel, the close button and Escape keep the account | built | spec | spec | n/a | pass (spec; real browser `toBeFocused`: the typing field has focus on open, the trigger has it again after Cancel, close and Escape; Tab never leaves the dialog) |
| 7.7 | Typing the exact word arms the red button; confirming signs out and lands on the farewell page | built | spec | spec | n/a | pass (spec: "delete" leaves it unarmed and a forced click does nothing; "DELETE" arms it) |
| 7.8 | Download returns a JSON file | built | spec | spec | n/a | pass (spec: the file name `techlatam-my-data-<date>.json`) |
| 7.9 | While a request runs, controls are `aria-disabled`, never `disabled`; input is ignored | rule | n/a | n/a | n/a | pass by unit tests (`delete-account.test.tsx`: confirm keeps focus, Escape and Cancel do nothing, the navigation still happens; `export.test.tsx`: second click ignored; `settings-view.test.tsx`: theme select). Not in a real browser: the mock answers in 10 ms and a failed request cannot be injected there |
| 7.10 | Header interactions: toggleLang, toggleTheme, toggleAcct, toggleMenu | state object | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |
| 7.11 | Link tap areas are 44 px high | standing rule | spec | spec | n/a | pass (spec, `elementFromPoint` 9 x 9 grid over the link grown to 44 px: every point hits the link; points 14 px further out do not). Desktop: the link box is 20 px with an invisible 44 px area (`relative` ::after); phone: the box itself is 44 px (see section 9) |

## 8. Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 8.1 | None declared in the source | n/a | n/a | n/a | n/a | pass |

## 9. Allowed differences

| # | Difference | Reason | Result |
|---|------------|--------|--------|
| 9.1 | The "Email" card (digest, minimum score) is not built | Backend gap, 4.3. FR-012 does not apply: nothing forbids it, the API lacks the field. Reported, not faked | decided 2026-12-05 (maintainer): not in v0 (F10 is outside v0) |
| 9.2 | The Privacy card's sentence reads "Download your data or delete your account." (the design: "Consents, download, pause, delete.") and its link goes to `/en/settings#data-rights` (the design: the Privacy center page) | The Privacy center is out of v0 (PRD §12.1: only download and delete ship), so there is no page to open, and consents and pause would be promises the release cannot keep. The same target the account menu's "Privacy center" item already uses. Heading and link text are the design's | decided 2026-12-05 (workspace, from the record: the Privacy center is not in v0; WP15 copies it into `docs/DECISIONS.md`) |
| 9.3 | Link underline: the Privacy and Tokens card links have none | The reference screenshot draws none; decided with the maintainer, 2026-12-05. The link colour keeps its contrast and a 2 px focus ring shows on keyboard focus | decided 2026-12-05 (maintainer); pass (spec: `text-decoration-line: none`, 2 px solid outline on focus; contrast sweep unchanged) |
| 9.4 | On a phone each link box is 44 px high (the design's text box is about 17), with `-my-3` so it takes 20 px in the flow, as on desktop | The repo's responsive e2e measures boxes (WP07 title-link precedent). The design's spacing wins: card 114 px at 390 against 138 before (the design's ~109 less the 3 px of site line height, WP15 / 3.6); the link sits 8 px under the sentence; the 44 px tap area overlaps only the sentence above (`relative` paints the link over it) and the card padding | pass (spec "the link cards keep the design's spacing" asserts slot height ≤ 21, the 8 px gap and the padding below, at 390 and 1440; the elementFromPoint grid over the 44 px box hits the link in every point) |
| 9.5 | Focus ring: 2 px `accent-text`, 2 px offset | The design draws the browser default; the primitives' ring keeps 3:1 in both themes | allowed |
| 9.6 | Labels are visible `<label>` elements | The design repeats the name in a visible `span` and a screen-reader-only `label`; one visible label has the same look and one accessible name | allowed |
| 9.7 | The settings strings use the curly apostrophe ("can’t", "You’ll", "We’re", the email hint) | The source has it; the English strings had straight ones (es and pt have none) | pass (unit test over the three settings.json files) |
| 9.8 | The data-rights card and the delete dialog have no render | Anything the product shows that no design shows uses the same tokens and component styles (FR-015) | allowed |
| 9.9 | A selected language or theme is not kept across a reload in the e2e build | The mock API is in memory. The real API saves it | allowed (mock only) |
| 9.10 | The page holds exactly seven controls (Email field, Language, Theme, the two card links, Download, Delete my account), for a user and an admin role alike: no admin button or link, no switch, no checkbox | FR-012, AGENTS.md (admin features sit under `/admin`, never on Settings) | pass (spec reads the accessibility tree of `main` for both roles; unit test lists the same by role and name; a `<button>Refresh configuration</button>` mutant fails both) |

## 10. Accessibility

| # | Item | Result |
|---|------|--------|
| 10.1 | Every field has a label; the email is described by its hint; the delete field by its hint | pass (specs, unit tests) |
| 10.2 | Dialog: focus enters on open, is trapped, and returns to the trigger on close, in a real browser | pass (spec, `toBeFocused`) |
| 10.3 | Contrast: every text on Settings, its dialog and the farewell page meets AA, in both themes | pass (spec "Contrast in both themes": reads each text node's colour and the fill under it in the browser; fails on a text under 4.5:1, or 3:1 when large). The repo's structural a11y sweep (`a11y.spec.ts`) passes on `/settings` and `/account-deleted` in both themes at both widths |
| 10.4 | Lighthouse accessibility, `/en/settings` and `/en/account-deleted`, mobile and desktop, light and dark scheme | pass: 1.00 in all eight runs. The one audit that scores 0 without moving the category, `label-content-name-mismatch`, names the shell's account-menu button (WP02's header), not this page |

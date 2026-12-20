# Privacy

Source: `docs/design/pages/Privacy.dc.html`, read as text only. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Privacy.png`. Built page: `/en/privacy-center` (row `web/e2e/design/rows/privacy.ts`, interactions `web/e2e/design/interactions/privacy.spec.ts`). Evidence: `web/e2e/design/out/privacy/` (git-ignored, written by `npm run design:screenshots -- -g privacy`).

Built in v1-33 (WP02) from the existing pieces: the Consents and Contact details cards moved from Settings, Download my data (`ExportMyData`), the Consent history table (`GET /v1/me/consents`), and the Delete my account section (`DeleteAccount`, the typed-DELETE dialog and `/account-deleted`). Supersedes DECISIONS 2026-12-01 and 2026-12-05 (the inline "Your data" section in Settings).

Shorthand in the evidence columns: `d` = `default` (AI run consent given), `w` = `withdrawn`, `e` = `empty` (no consent ever), `he` = `historyError`, `dc` = `deleteConfirm`, `ao` = `acctOpen`; each is `<state>-390.png`, `<state>-1440.png`, `<state>-1440-dark.png` (and `<state>-390-dark.png`) under `web/e2e/design/out/privacy/`. Items that need no picture say `spec`.

Built in v1-37 (WP03): the CV tailoring switch and the contact-detail fields with "Save on this device" (new shorthand: `cf` = `contactFilled`, `to` = `tailoringOn`).

Built in v1-39 (WP02): the Pause my account card (Privacy.dc.html:49) and its paused state (`p` = `paused`; undrawn, design system).

Built in v1-45 (WP02): the CV statistics switch (`t3`, Privacy.dc.html:45), drawn off like the other rows (new shorthand: `so` = `statisticsOn`).

Built in v1-46: no visual change. While the service is paused the page stays on screen (the maintenance redirect spares it): the three consent switches load and turn off, and a refused grant shows the row's existing error with the switch off. Evidence: `web/e2e/specs/settings-data-rights.spec.ts` (real-mode build) and the screenshots of the paused state listed in the v1-46 report.

Two things differ from the render by decision (section 9): the delete button's look and the paused state of the Pause card. The "Withdrawn" status is built in the drawn cell style (the render shows no such state).

## 1. Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1.1 | Desktop header: wordmark, four nav links, language menu, theme button, account avatar | `header.tl-only-d` | n/a | d-1440 | d-1440-dark | closed: the shell's (Shell.md); not changed here |
| 1.2 | Phone header: wordmark, theme button, menu button; drawer lists Settings, Privacy center, Add a job, FAQ | `header.tl-only-p`, `menuOpen` | d-390 | n/a | n/a | closed: the shell's; spec: the drawer's "Privacy center" lands on this page |
| 1.3 | Footer: "techlatam · Free · No trackers" and links; stacked and centred on a phone | `footer` | d-390 | d-1440 | d-1440-dark | closed: the shell's |
| 1.4 | Phone bottom tab bar with Menu | `nav.tl-only-p` | d-390 | n/a | n/a | closed: the shell's |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 2.1 | Page column: max 1200, centred, padding 32 / 24 (24 / 16 at 640 and below) | `main.tl-main` | d-390 | d-1440 | n/a | pass (spec "the 640 / 641 px switch": 16 px card padding and 30 px h1 at 640, 24 px and 34 px at 641) |
| 2.2 | Column of blocks with a 20 px gap: title block, Consents, Contact details, the Download row, Consent history, Delete, closing line | the `display: flex; flex-direction: column; gap: 20px` wrapper | d-390 | d-1440 | n/a | pass (spec: 20 px between the five cards; images) |
| 2.3 | Section card: radius 18, 1 px `line` border, `surface` fill, padding 24 (16 on a phone, `.tl-card`) | `.tl-card` | d-390 | d-1440 | d-1440-dark | pass (spec: radius 18, padding 24 / 16, border 1 px on the first four cards) |
| 2.4 | Title block: h1 and intro in a 6 px column | first `div` | d-390 | d-1440 | n/a | pass (images) |
| 2.5 | The Download row is a wrapping flex row, gap 16, each card `flex: 1 1 260px`; Download sits beside Pause | `div` with `flex-wrap: wrap` | d-390 | d-1440 | n/a | pass (spec: at 1440 Pause is beside Download, same y and width, 16 px apart; at 390 it stacks under it, 16 px below, same x; the row is one block in the 20 px column) |
| 2.6 | Consent history table inside an `overflow-x: auto` wrapper, 100% wide; at 390 the table keeps its columns and wraps text, as drawn | `div` + `table` | d-390 | d-1440 | n/a | pass (images; spec: `overflow-x: auto`; no horizontal page scroll) |
| 2.7 | No horizontal page scroll | standing rule | spec | spec | n/a | pass (spec: `scrollWidth <= innerWidth` at 390 and 1440) |
| 2.8 | Closing line sits 20 px under the Delete section | `p` at the end of the column | d-390 | d-1440 | n/a | pass (images) |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 3.1 | h1 "Privacy center": Space Grotesk 700, 34 px (30 on a phone), line height 1.1, -0.02em | `h1.tl-h1` | d-390 | d-1440 | d-1440-dark | pass (spec: 30 px / -0.6 px at 390, 34 px / -0.68 px at 1440, weight 700) |
| 3.2 | Intro: 15 px, line 1.6, `muted` | first `p` | d-390 | d-1440 | d-1440-dark | pass (spec: 15 px) |
| 3.3 | Consents and Contact details h2: 20 px, 700, line 1.2, -0.01em | `h2` at 20 px | d-390 | d-1440 | d-1440-dark | pass (spec: 20 px / 700) |
| 3.4 | Download, Consent history and Delete h2: 18 px, 700 | `h2` at 18 px | d-390 | d-1440 | d-1440-dark | pass (spec: 18 px / 700) |
| 3.5 | Consent row label 15 / 600, description 13 / 1.6 `muted` | `label`, `p` in the Consents card | d-390 | d-1440 | d-1440-dark | pass (images; the moved `SwitchRow`: 15 px / 600 and 13 px / 1.6) |
| 3.6 | Card sentences 14 px, line 1.6, `muted` (Contact, Download, Delete) | `p` | d-390 | d-1440 | d-1440-dark | pass (images) |
| 3.7 | Table text 14 px; header row `muted` | `table` `font-size: 14px`, `tr` `color: muted` | d-390 | d-1440 | d-1440-dark | pass (spec: 14 px; header and version cells share the `muted` colour, the status cell does not) |
| 3.8 | Closing line 13 px, line 1.6, `muted` | last `p` | d-390 | d-1440 | d-1440-dark | pass (spec: 13 px) |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 4.1 | Consents card: h2, then one row per consent (label and sentence left, switch right, 16 px above and below, a `line` rule under it, the last one too) | `div` rows with `padding: 16px 0; border-bottom` | d-390 | d-1440 | d-1440-dark | pass for the Monthly AI run, CV tailoring and CV statistics rows, in that order (images d, to, so; spec: the three switches in order, the third row's 16 px padding above and below, its 1 px rule, label 15 / 600, sentence 13 px, 40 x 22 switch at the top of the row). The CV statistics row is the render's `t3`, drawn off; it is built (v1-45) |
| 4.2 | Contact details card: h2, the drawn 14 px sentence ("Used only to put your name and contact details on CVs you download. Stored in this browser, encrypted. Never sent to techlatam."; "techlatam" lowercase by the brand rule, es and pt translated), "Keep only for this session" checkbox row, "Forget on this device" button | the card's column (gap 12) | d-390 | d-1440 | d-1440-dark | pass (images d, cf; the card's column gap is 12; spec: the form is the card's column) |
| 4.3 | Download my data card: h2 18, sentence 14, a "Download" button (radius 8, 14 px / 600, padding 9 / 14) | the card with `flex: 1 1 260px`, column gap 10 | d-390 | d-1440 | d-1440-dark | pass (spec: radius 8, 14 px / 600, 44 px high at `line-height: normal`: drawn 40, built 44 per the touch-target rule). Sentence is the drawn one, see 9.4 |
| 4.4 | Pause my account card: `tl-card` (1 px `line` border, radius 18, padding 24, `surface`, `flex: 1 1 260px`), column gap 10; h2 "Pause my account" (Space Grotesk 700, 18 px, 1.2, -0.01em); "No ranking, emails or processing until you come back." (14 px, 1.6, `muted`); a secondary "Pause" button (`surface` fill, `ink` text, 1 px `line` border, radius 8, padding 9 / 14, 14 px / 600, min height 40) | `Privacy.dc.html:49` | d-390 | d-1440 | d-1440-dark, d-390-dark | pass (spec: radius 18, padding 24 / 16, border 1 px, h2 18 px / 700, sentence 14 px, button radius 8, padding-left 14, 14 px / 600, fill = `--color-surface`, border = `--color-border`; button 44 px high per 9.11, drawn 40) |
| 4.5 | Consent history card: h2 18, an `overflow-x: auto` wrapper, a 100%-wide `border-collapse` table | the card, column gap 10 | d-390 | d-1440 | d-1440-dark | pass (images; spec) |
| 4.6 | Table header cells: padding 8 / 12, 1 px `line` rule under, left-aligned; body cells padding 10 / 12, 1 px rule under; the version cell `muted` | `th`, `td` | d-390 | d-1440 | d-1440-dark | pass (spec: `padding: 8px 12px` and `10px 12px`, 1 px bottom borders, `text-align: left`) |
| 4.7 | One row per purpose, in the order Monthly AI run (CV reading), CV tailoring, CV statistics; all three always show | `tbody` | d-390 | d-1440 | d-1440-dark | pass (unit tests and spec) |
| 4.8 | Delete section: 1 px `danger` border, radius 18, padding 20, no fill, 10 px gap, h2 18, sentence 14, a danger button | `section` with `border: 1px solid danger` | d-390 | d-1440 | d-1440-dark | pass (spec: radius 18, padding 20 / 20, border 1 px in the `danger` colour, no fill). The button is the drawn filled one, see 9.3 |
| 4.9 | Closing line "Questions or can't sign in? Write to privacy@techlatam.dev." | last `p` | d-390 | d-1440 | d-1440-dark | pass (spec: the text, 13 px). The address is a `mailto:` link, see 9.5 |
| 4.10 | Delete confirmation dialog (built, no render): 480 px panel, radius 18, padding 28, 72 px from the top; full screen on a phone; the red button armed by typing DELETE | no source; TokenRevoke.dc.html `.tl-dlg` | dc-390 | dc-1440 | dc-1440-dark | pass (spec: y 72, width 480, radius 18, padding 28; phone 0, 0, 390 x 844, padding 16; buttons 48 px, radius 12; the same dialog moved from Settings) |
| 4.11 | Consent history error (built, no render): the site's inline error (`danger` border, `danger-soft` fill) with one line and a "Try again" button | no source; the export and delete errors' style | he-390 | he-1440 | he-1440-dark | pass (images; spec: the heading stays, no row shows, Try again reads it again) |
| 4.12 | Contact fields grid: Name, Email, Phone, City in `repeat(auto-fit, minmax(220px, 1fr))` with a 12 px gap; label 13 px / 600 above, 6 px gap; input radius 10, `line` border, `surface` fill, padding 11 / 12, 15 px, min height 46; "Profile links" full width under the grid | the card's `grid` and the `label`/`input` pairs (`#cn`, `#ce`, `#cp`, `#cc`, `#cl`) | d-390, cf-390 | d-1440, cf-1440 | d-1440-dark, cf-1440-dark | pass (images; spec: one column at 390 with no horizontal scroll, two at 1440, Profile links as wide as the grid, 46 px high inputs) |
| 4.13 | Input types: Name and City text, Email `type=email`, Phone `type=tel`, Profile links text; `maxLength` from `schemas/contact.v1.json` | `input#cn`, `#ce`, `#cp`, `#cc`, `#cl` | unit | unit | n/a | pass (unit test pins the limits to the schema) |
| 4.14 | Buttons row: primary "Save on this device" (radius 8, 14 px / 600, 9 / 14, accent fill) and secondary "Forget on this device", 12 px gap, wrapping | the two `button`s | d-390, cf-390 | d-1440, cf-1440 | cf-1440-dark | pass (images; spec: 44 px high per the touch-target rule, see 9.11) |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 5.1 | Page `bg`, text `ink`; cards `surface` with `line` border; notes `muted` | root `div` | d-390 | d-1440 | d-1440-dark | pass (images) |
| 5.2 | Links `accentText` | `a{color:var(--tl-link)}` | d-390 | d-1440 | d-1440-dark | pass (the closing line's address) |
| 5.3 | Danger border and the Delete heading's section: `danger` on `bg` | `{{danger}}` | d-390 | d-1440 | d-1440-dark | pass (spec compares the computed border colour with `var(--color-danger)`) |
| 5.4 | Danger surfaces: border and text on `surface` 6.57:1 light, 6.01:1 dark; solid dialog button `bg` on `danger` 6.30:1 light, 6.79:1 dark; error `danger` on `danger-soft` 5.45:1 / 5.00:1 | `danger`, `dangerSoft` | dc-390 | dc-1440 | dc-1440-dark | pass (computed from `colors.css`; spec "every text ... meets AA" in both themes, including the dialog) |
| 5.5 | Dark theme values | `renderVals()` | n/a | n/a | d-1440-dark, w-1440-dark | pass (images) |

## 6. States

The source has one state (the header's `acctOpen` and the phone `menuOpen`); the rest are built.

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 6.1 | Default: AI run consent given; history says Granted, the date and the text version; the other two Not granted with two dashes | no `<sc-if>` in the content | d-390 | d-1440 | d-1440-dark | pass (images; unit tests). The CV tailoring row reads Not granted here; the render's "Granted" row is state 6.10 |
| 6.2 | `withdrawn` (built, not drawn): the AI run switch turned off; its row says Withdrawn with the withdrawal's date and version | built | w-390 | w-1440 | w-1440-dark | pass (images; unit test: the latest record wins over an older grant) |
| 6.3 | `empty`: nothing ever consented; three Not granted rows, "—" and "—" | the drawn "Not granted" row | e-390 | e-1440 | e-1440-dark | pass (images; spec) |
| 6.4 | `historyError` (built): the error line and Try again, no table | built | he-390 | he-1440 | he-1440-dark | pass (images; spec) |
| 6.5 | Loading (built): the heading and the table header, no row, a screen-reader "Loading" note | built | n/a | n/a | n/a | pass by unit test only (`consent-history-card.test.tsx`); not photographed (it lasts one request) |
| 6.6 | `deleteConfirm` (built): the typed-DELETE dialog | built | dc-390 | dc-1440 | dc-1440-dark | pass (images; the same dialog the Settings suite checked before) |
| 6.7 | `acctOpen`: the header's account menu | `<sc-if value="{{acctOpen}}">` | n/a | ao-1440 | ao-1440-dark | closed: the shell's; spec: its "Privacy center" lands here |
| 6.8 | `menuOpen`, `langOpen` | `<sc-if>` | n/a | n/a | n/a | closed: the shell's |
| 6.9 | Other error and in-flight notes (built): AI run consent failure, download progress and failure, deletion failure | `role="alert"` / `role="status"` | n/a | n/a | n/a | pass by unit tests only (`privacy-center-view.test.tsx`, `export.test.tsx`, `delete-account.test.tsx`); not photographed |
| 6.10 | `tailoringOn` (built from the render's checked `t2`): the CV tailoring switch on; its history row says Granted with the date and the text version | `input#t2` | to-390 | to-1440 | to-1440-dark | pass (images; unit and spec) |
| 6.11 | `contactFilled`: every contact field typed and saved; the status line says it was saved on this device | the contact card | cf-390 | cf-1440 | cf-1440-dark | pass (images; spec) |
| 6.12 | Contact save failure (built, no render, e.g. no IndexedDB in private mode): the fields start empty; Save shows the site's inline `danger` error line | no source; the consent switch error's style | n/a | n/a | n/a | pass by unit test only (`device-contact-card.test.tsx`); not photographed |
| 6.13 | `paused` (undrawn, design system): after Pause the card keeps its title and layout, the sentence reads "Your account is paused. Nothing is processed until you resume." and the button is the primary "Resume" (accent fill, `on-accent` text, same size as the secondary one); the paused banner shows above the page (Shell.md); Consents, Contact details, Download, History and Delete stay | no source; the page primary button (ConnectAI.dc.html "Create a token") | p-390 | p-1440 | p-390-dark, p-1440-dark | pass (images p; spec; unit tests) |
| 6.14 | `statisticsOn` (built; the render draws `t3` off only): the CV statistics switch on; its history row says Granted with the date and the text version | `input#t3` | so-390 | so-1440 | so-1440-dark, so-390-dark | pass (images; unit and spec) |

## 7. Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 7.1 | Toggling Monthly AI run updates its history row without a reload (Granted, Withdrawn, Granted) | `input#t1` | spec | spec | n/a | pass (spec; unit test) |
| 7.2 | Turning it off deletes the stored CV content (`DELETE /v1/ai-run/consent`); turning it on records it | the row's sentence | unit | unit | n/a | pass (unit tests, moved from Settings) |
| 7.3 | CV tailoring switch: never pre-ticked, on only with the current consent; turning it on or off grants or withdraws it and its history row updates without a reload. The CV statistics switch (`input#t3`) is the same: never pre-ticked, on only with the current consent (a stale text version reads off), turning it on or off grants (`POST /v1/cv-statistics/consent`) or withdraws (`DELETE`) and its history row updates without a reload; a visible `<label>` ties to it, and Space toggles it | `input#t2`, `input#t3` | spec | spec | n/a | pass (spec; unit tests, mutation-proved) |
| 7.4 | "Keep only for this session" remembers the choice; "Forget on this device" clears the encrypted store and says so | `input#sess`, button | unit | unit | n/a | pass (unit tests, moved from Settings) |
| 7.14 | Typed contact values are saved on this device (encrypted), come back after a reload, and "Forget on this device" empties the fields and the store | `button` "Save on this device", `button` "Forget on this device" | spec | spec | n/a | pass (spec; unit tests) |
| 7.15 | Saving or forgetting makes no request: no typed value in any request URL, header or body | rule (Contact details stay in the browser) | spec | spec | n/a | pass (spec network check; unit test with a `fetch` spy, mutation-proved) |
| 7.5 | Download returns a JSON file | the "Download" button | spec | spec | n/a | pass (spec: the file name `techlatam-my-data-<date>.json`) |
| 7.6 | Pause: pressing it pauses the account at once, with no confirmation dialog (maintainer decision (b), 2026-12-18) | the "Pause" button | spec | spec | n/a | pass (spec: no dialog, no native dialog, the banner shows; unit test: one `POST /v1/me/pause`, the button `aria-disabled` and its label unchanged while pending, a second press sends nothing) |
| 7.7 | Delete opens a confirmation; Cancel, the close button and Escape keep the account; typing the exact word arms the red button and confirming lands on the farewell page | the Delete button (the dialog is built) | spec | spec | n/a | pass (spec, moved from Settings; the typing field has focus on open, the trigger has it again after Cancel, close and Escape; Tab never leaves the dialog) |
| 7.8 | The privacy address is a `mailto:` link | closing line | spec | spec | n/a | pass (spec: `mailto:privacy@techlatam.dev`) |
| 7.9 | The account menu's and the drawer's "Privacy center" land on this page | `a href="Privacy.dc.html"` | spec | spec | n/a | pass (spec) |
| 7.10 | An old `/settings#data-rights` link lands on the Settings Privacy card, and its link opens this page | built | spec | spec | n/a | pass (spec) |
| 7.11 | "Try again" on a failed history reads it again | built | spec | spec | n/a | pass (spec; unit test) |
| 7.12 | While a request runs, controls are `aria-disabled`, never `disabled` | rule | n/a | n/a | n/a | pass by unit tests (`delete-account.test.tsx`, `export.test.tsx`; the consent switch ignores a second change while pending) |
| 7.13 | Header interactions: toggleLang, toggleTheme, toggleAcct, toggleMenu | state object | n/a | n/a | n/a | closed: the shell's |
| 7.16 | Resume (card or banner) takes the account back: the banner goes and the card shows the drawn Pause state again, without a reload | the paused state | spec | spec | n/a | pass (spec; unit tests) |

## 8. Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 8.1 | None declared in the source | n/a | n/a | n/a | n/a | pass |

## 9. Allowed differences

| # | Difference | Reason | Result |
|---|------------|--------|--------|
| 9.1 | The CV statistics consent switch was not built, and its history row read "Not granted" for everyone | CV statistics (F15) did not exist, so a switch would have promised it (DECISIONS 2026-11-28, separate consents per purpose, and the v1-33 row) | resolved by v1-45 (2026-12-20): the switch is built as drawn (row `t3`, 4.1, 6.14, 7.3); the consent API (`/v1/cv-statistics/consent`) and the admin statistics exist |
| 9.2 | The contact-detail fields (Name, Email, Phone, City, Profile links) and "Save on this device" are built as drawn; an empty field is left out of what is saved | Closed in v1-37 (WP03): a typing form lets a person set the details a downloaded CV carries. Values stay in this browser (encrypted IndexedDB) and are never sent | closed: built in v1-37 |
| 9.3 | The Delete button is 44 px high (drawn: `min-height: 36px`) | Touch-target rule (web/AGENTS.md). Everything else is as drawn: `danger` fill and border, `bg` text, radius 8, padding 8 / 14, 13 px / 600 (spec; 6.30:1 light, 6.79:1 dark) | pass (allowed: 44 px) |
| 9.4 | The Download sentence is the drawn one: "Profile, CV content, statuses, added jobs, reviews and consents, as a JSON file." (es and pt translated) | The export already holds all of these (`account.Export` dumps every user-keyed table) | pass |
| 9.5 | The Delete sentence keeps the current wording ("... signs you out everywhere. This can't be undone."), not "Backups expire within [7] days. You'll get a confirmation email." | Superseded by DECISIONS 2026-12-16 (v1-16) and the 6-hour backup policy | decided (DECISIONS 2026-12-16) |
| 9.6 | The privacy address in the closing line is a `mailto:` link in `accentText`, underlined; the render draws plain text | A link inside a sentence is not a touch target to size (the inline exception); the task asks for a link | allowed |
| 9.7 | Switch control: the site's switch (`role="switch"`) in place of the render's checkbox look | The moved `SwitchRow`; the source gives the input `role="switch"` and 40 x 22 | allowed |
| 9.8 | The Consents card is left out while the service is paused by the operator | Its read, `GET /v1/ai-run`, is not allowlisted, so a switch never shows a consent it does not know; the CV tailoring row is likewise left out when `GET /v1/tailor` can't be read (paused, or no text version configured); the history, download and delete keep working | allowed (unchanged from Settings) |
| 9.9 | The "Withdrawn" status and the history error state have no render | Anything the product shows that no design shows uses the same tokens and component styles (FR-015) | allowed (DECISIONS v1-33) |
| 9.10 | Focus ring: 2 px `accent-text`, 2 px offset; visible `<label>` for the consent row | The primitives' ring keeps 3:1 in both themes | allowed |
| 9.11 | Buttons are 44 px high at 390 and 1440 (drawn 40) | Touch-target rule (maintainer, 2026-12-04) | allowed |
| 9.12 | In the e2e build the history lives in memory: a reload forgets a withdrawal | The mock API; the real API stores the records | allowed (mock only) |
| 9.13 | The Pause card's paused state, the paused banner and Resume have no render | Built from the design system: the card keeps the drawn frame, the primary page button and the `warning-soft` / `warning` tokens of the admin Paused pill and the waitlist badge; listed as "undrawn, design system" in 6.13 and Shell.md (v1-39) | allowed (undrawn, design system) |

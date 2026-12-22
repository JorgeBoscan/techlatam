# Onboarding step 1 (profile)

Source: `docs/design/pages/Onboarding.dc.html` (read as text, never rendered). Reference: `docs/design/screenshots/{desktop,phone}-{light,dark}/Onboarding.png`. Built by WP12. Evidence: `web/e2e/design/out/onboarding/<state>-<width>[-dark].png`, driven by `web/e2e/design/rows/onboarding.ts`; interactions in `web/e2e/design/interactions/onboarding.spec.ts`.

States (images): `default` (the blank account, "Fill a short form" selected), `filled` (the design's example values typed in, as a user would), `pasteSelected` ("Paste a profile" chosen). Each at 390 and 1440, light and dark (`-dark`). Every image was opened and read against the reference. The page is reached as the blank account (the e2e admin seed has neither a profile nor preferences); the seeded "user" is already onboarded and is sent to Today by the onboarding guard.

The design source has one `<sc-if>` set, the shell's (`acctOpen`, `langOpen`, `menuOpen`). The page itself has no state object: its interactions are native radios, native inputs and links.

## 1. Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| S1 | Header (wordmark, Today, My applications, Profile, Connect your AI, account button) | header, `tl-only-d` | default-390 | default-1440 | default-1440-dark | closed (WP15): WP02's shell is in the integrated build |
| S2 | Account menu and language menu (`acctOpen`, `langOpen`) | `<sc-if>` blocks | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |
| S3 | Phone tab bar and menu sheet (`menuOpen`) | `tl-only-p` | default-390 | n/a | default-390-dark | closed (WP15): WP02's shell is in the integrated build |
| S4 | Footer | footer block | default-390 | default-1440 | n/a | closed (WP15): WP02's shell is in the integrated build |
| S5 | The step does not draw its own "Leave setup" link: "Skip for now" is the way out, as in the design | no such element in `main` | default-390 | default-1440 | n/a | pass |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| L1 | `main`: max 1200, centred, padding 40 / 24 (24 / 16 at 640 and below) | `tl-main` | default-390 | default-1440 | n/a | pass (measured in the built page by `expectColumnPaddingSwitch`: the page column pads 16 sideways and 24 on top up to 640 px, 24 and 40 from 641 px; mutation: moving the switch to `min-[700px]` fails it) |
| L2 | Inner column: 900 max, centred, gap 24 | first child of `main` | default-390 | default-1440 | n/a | pass (h1 and cards measure 358 / 900 wide) |
| L3 | Progress group: name left, "Step 1 of 3" right on one baseline, 3 segments 6 px high, gap 6 | `role="group"` block | default-390 | default-1440 | default-390-dark | pass (segments 115.3 px at 390, 296 px at 1440, 6 px high, radius 3) |
| L4 | Method cards: a wrapping row, gap 12, each `flex: 1 1 200px`, padding 24 (16 on a phone), radius 18 | `fieldset` > cards | default-390 | default-1440 | default-1440-dark | pass (four cards, 216 wide at 1440; one per row at 390, 358 wide) |
| L5 | Form card below the cards: padding 24 (16), radius 18; fields in an auto-fit grid, min 200, gap 16 | `tl-card` | filled-390 | filled-1440 | filled-1440-dark | pass (card 900 / 358 wide, padding 24 / 16, radius 18) |
| L6 | Actions row: wrap, space-between, gap 12; Skip for now and Continue at the right | last div | default-390 | default-1440 | n/a | pass |
| L7 | No horizontal page scroll in any method | n/a | default-390, pasteSelected-390 | default-1440 | n/a | pass (`interactions/onboarding.spec.ts`: no horizontal scroll, in any method) |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| T1 | h1: Space Grotesk 700, 34 px (30 at 640 and below), line height 1.1, letter spacing -0.02em | `tl-h1` | default-390 | default-1440 | n/a | pass (30 px / 33 px, -0.6 px at 390; 34 px / 37.4 px, -0.68 px at 1440) |
| T2 | Lead: 15 px, line height 1.6, muted | `<p>` under h1 | default-390 | default-1440 | n/a | pass (15 px, 24 px) |
| T3 | Progress name 14 px 700; "Step n of 3" 13 px muted | progress block | default-390 | default-1440 | n/a | pass (name measures 14 px 700) |
| T4 | Method title 16 px 600; hint 14 px, line height 1.6, muted | card label and `<p>` | default-390 | default-1440 | n/a | pass (16 px 600 / 24 px; hint 14 px / 22.4 px) |
| T5 | Field labels 13 px 600; hints 12 px muted | labels, hint spans | filled-390 | filled-1440 | n/a | pass (labels 13 px 600 / 19.5 px) |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| C1 | Four compact method cards (maintainer, 2026-12-09, overrides the render; see DECISIONS): one row of four from 1000 px, 2×2 from 601 to 999 px, stacked on phones; each card one line, about 46 px (min 44 px touch target): padding 8 / 12, a 28 px icon tile (16 px icon), a short label at 15 px / 600 on one line (en "Short form", "Paste a profile", "Connect your AI", "Upload CV"; es and pt equivalents), gap 10; 10 px between cards; no visible radio, the radio is named by the short label | `name="way"` radios, restyled | default-390 | default-1440, wide-1650 | default-1440-dark, wide-1650-dark | pass (screenshots 390, 1440 and 1650, light and dark: every card 46 px, one line) |
| C2 | Selected card: 2 px accent border, accent-soft fill, accent icon tile with a white icon, an 18 px check circle centred on the right; the selected method's FULL name and description in one line 10 px under the cards, "<b>Fill a short form:</b> description", aria-live (maintainer, 2026-12-09) | `checked` radio | default-1440 | default-1440 | default-1440-dark | pass |
| C3 | Target titles: tag field, radius 10, padding 6 / 8, min height 46, placeholder "Type and press Enter" | tag block | filled-390 | filled-1440 | filled-1440-dark | pass (46 px field); open: WP03 `TagInput` (and fonts). Filled-1440, measured on the built page: the Target titles field is 273 wide, the "Tech Lead" chip 106 and the input 142 (134 inside its padding), all on one line (chip 106 + gap 6 + input 142 = 254 of 255), so the input stays beside the chip and its placeholder shows as "Type and press Ente". The reference wraps the input onto its own line under "Tech Lead": for it to wrap, its chip must measure 110 px or more (255 - 6 - 140), 4 px more than the built one; the fallback font (`closed (WP15): fonts load, v0-10 merged`) is the likely cause, not measured. Both fields use `TagInput`'s own flex basis and min width (same numbers as the design), which this WP does not edit and does not compensate for with sizes; at 390 the placeholder of a wrapped field is clipped by about 3 px (same cause) |
| C4 | Seniority select: 44 px, radius 10, chevron at the right | `select` | filled-390 | filled-1440 | filled-1440-dark | pass (44 px, radius 10) |
| C5 | Years of experience: text input, min height 46, radius 10, padding 11 / 12 | `#yoe` | filled-390 | filled-1440 | n/a | closed (WP15): the site line height is now `normal`, re-measured by the design suite: 46.5 px measured against 46 (15 px at line height 1.5 is 22.5 px) |
| C6 | Skills and Languages tag fields; language tags read "Spanish (native)", "English (C1)" | tag blocks | filled-390 | filled-1440 | filled-1440-dark | pass |
| C7 | Skip for now: secondary button; Continue: primary button; 48 high, radius 12, 15 / 600, padding 13 / 20 | last row | default-390 | default-1440 | default-1440-dark | closed (WP15): the site line height is now `normal`, re-measured by the design suite: 50.5 px measured against 48 (22.5 px line); radius, font and padding pass |
| C8 | Upload card: enabled since v1-49 (maintainer, 2026-12-21): the same compact card as the others, no dashed border, no dimmed label and no "Coming soon" chip; choosing it opens the CV card under the cards (see `CvUpload.md`) | `Onboarding.dc.html` fourth card | default-390 | default-1440 | default-390-dark | pass (`interactions`: enabled, opens the CV card; Vitest `profile-form.test.tsx`) |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| K1 | Page `bg`; cards `surface` with `line` border; text `ink`; hints `muted` | `{{bg}}`, `{{surface}}`, `{{line}}`, `{{muted}}` | default-390 | default-1440 | default-390-dark, default-1440-dark | pass |
| K2 | Progress: reached segments `accent`, the rest `line` | progress spans | default-390 | default-1440 | default-1440-dark | pass (computed colours differ for step 1 and 2, equal for 2 and 3) |
| K3 | Continue: `accent` fill, `onAccent` text; Skip: `surface`, `line` border, `ink` | link styles | default-390 | default-1440 | default-1440-dark | pass |
| K4 | No colour literal added; no new theme token | n/a | n/a | n/a | n/a | pass (`check:colors`) |

## 6. States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| ST1 | Default: form method chosen, empty fields | `checked` radio | default-390 | default-1440 | default-390-dark | pass |
| ST2 | Filled (the design's example values) | design draws them | filled-390 | filled-1440 | filled-1440-dark | pass |
| ST3 | Paste method chosen: JSON box, hint, error list place | built panel (the design draws no panel) | pasteSelected-390 | pasteSelected-1440 | pasteSelected-1440-dark | pass (built from the design system's Field and Textarea) |
| ST4 | Connect method chosen: short text and a link to Connect your AI | built panel | n/a | n/a | n/a | pass (read; `interactions`: choosing a method swaps the panel) |
| ST5 | Refused paste (contact field, protected attribute, bad JSON) shows an alert with the reason | built | n/a | n/a | n/a | pass (`interactions` and unit tests) |

## 7. Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| I1 | Choosing a card moves the one selection and swaps the panel, in both directions; arrow keys move it between the enabled cards | native radio group | pasteSelected-390 | pasteSelected-1440 | n/a | pass (`onboarding.spec.ts`: choosing a method; arrow keys) |
| I2 | The whole card is the tap area (the card is the radio's label) | label | default-390 | default-1440 | n/a | pass (`elementFromPoint` at the centre and 8 px inside each corner answers the card, 358 x 142 at 390 and 216 x 205 at 1440) |
| I3 | Tags: Enter adds, the cross removes one, a duplicate is refused with a message | tag field | filled-390 | filled-1440 | n/a | pass |
| I4 | Languages are picked from a suggestion list as they are typed (combobox: arrows, Enter, click, Escape); typed text that matches no option is not added and "Pick a language from the list" shows; a language picked at a new level replaces its tag (v0-27, maintainer) | built | filled-390 | filled-1440 | n/a | pass |
| I5 | Continue saves and goes to step 2 | `<a href="OnboardingPrefs…">` | n/a | n/a | n/a | pass |
| I6 | Skip for now leaves for Today, saving nothing | `<a href="TodayEmpty…">` | n/a | n/a | n/a | pass |

## 8. Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| M1 | None declared in the source | n/a | n/a | n/a | n/a | pass |

## 9. Allowed differences

| # | Difference | Reason |
|---|------------|--------|
| A1 | The "Upload your CV" card is enabled and opens the CV card (v1-49, supersedes the 2026-12-05 "no CV code path in onboarding" rule) | The CV is read once in memory by `POST /v1/ai-run/cv?save=false`; nothing is stored before Continue. `no-cv-handling.test.tsx` pins where file code may live and that a file dropped or pasted elsewhere is ignored; `onboarding-cv.test.tsx` pins the consent, the refusals, and that the contact store is written only after the save succeeds |
| A2 | "Connect your AI assistant" opens a short panel with a link to Connect your AI | the design shows a card with no panel; a selectable card needs a result. Decided 2026-12-05 (maintainer). |
| A3 | Language tags are written "Spanish (native)"; the stored value is the schema's code and level | design wording over `profile.v1`'s `{code, level}` |
| A6 | The Languages tag field suggests language and level options as the user types and adds only a picked one | the design draws a plain tag input; maintainer decision 2026-12-09 (v0-27), built from the menus' list style |
| A7 | Profile, not Today, is the current nav item on every onboarding step (header and tab bar) | maintainer, 2026-12-09 (v0-29): the steps build the profile; the render draws Today |
| A8 | "Paste a profile" shows a prompt box above the paste card: the MCP `profile_from_cv` prompt in the design's dark code block, a primary "Copy prompt" button that reads "Copied" for 2 s, and "select and copy" text when the clipboard is blocked | v0-29 (maintainer): not drawn; built from the card, code block and the token's copy button |
| A4 | "Target roles" (role families) is not drawn | the design has no such field |
| A5 | Placeholder data: [N] and example tags | the design's values are examples |

## 10. Backend gaps

None blocks this screen.

## 11. Evidence notes and accessibility

- Tap areas (measured with `elementFromPoint`): method cards, Skip for now and Continue answer from the centre and 8 px inside the four corners; buttons are at least 48 high.
- Label in name: every button, link and radio with a visible label has a name that contains it (`expectLabelInName`).
- Focus: radios, tag fields and buttons show a ring in the focused control or its frame (`expectFocusRing`).
- 640 / 641: card padding 16 to 24 and h1 30 to 34 flip between 640 and 641 (`expectSwitchAt640`). Moving the breakpoint to 640 made all four screens' switch tests fail (mutation run).
- Lighthouse accessibility (snapshot, mobile and desktop, light and dark): 1.00. Its one audit failure, `label-content-name-mismatch`, is the old shell's account button, not this page.
- Contrast: Lighthouse's colour-contrast audit passes in both themes for every state it ran.
- closed (WP15): `TagInput` returns focus to the field after a keyboard remove (`useFocusAfterRemove`, journey spec `focus-and-session`). Removing a tag with the keyboard drops focus to the page body; the tag field is WP03's and is not edited here (WCAG 2.4.3).

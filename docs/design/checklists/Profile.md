# Profile

Source: `docs/design/pages/Profile.dc.html` (read as text, never rendered). Reference: `docs/design/screenshots/{desktop,phone}-{light,dark}/Profile.png`. Built by WP12. Evidence: `web/e2e/design/out/profile/<state>-<width>[-dark].png`, driven by `web/e2e/design/rows/profile.ts`; interactions in `web/e2e/design/interactions/profile.spec.ts`.

States (images): `default` (the seeded "user": a saved profile and preferences), `saved` (after "Save profile": the status banner says "Saved."), `skillAdd` (the row "+ Add skill" opens), `paste` / `connect` (the method tabs' cards, v0-31), `saveError` (a refused save names the field, v0-31), (was `pasteOpen` before v0-31) ("Paste JSON" opens the card), `empty` (a blank account: the banner says nothing is saved yet). Each at 390 and 1440, light and dark. Every image was opened and read against the reference. The design source has only the shell's `<sc-if>` set; the page's own behaviour is native controls and the buttons listed in section 7.

## 1. Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| S1 | Header with "Profile" current, account and language menus, phone tab bar and menu sheet, footer | shell blocks | default-390 | default-1440 | default-1440-dark | closed (WP15): WP02's shell is in the integrated build |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| L1 | `main`: 1200 max, centred, padding 32 / 24 (24 / 16); column gap 20 | `tl-main` | default-390 | default-1440 | n/a | pass (measured in the built page by `expectColumnPaddingSwitch`: the page column pads 16 sideways and 24 on top up to 640 px, 24 and 32 from 641 px; mutation: moving the switch to `min-[700px]` fails it); cards 358 / 1152 wide |
| L2 | Three source cards in a wrapping row, each `flex: 1 1 240px`, gap 12; one per row at 390, three at 1440 | cards row | default-390 | default-1440 | default-1440-dark | pass (376 wide each at 1440; 358 at 390); superseded by A11 (v0-31) |
| L3 | "From your CV" card: radius 18, padding 24 (16), inner gap 16 | `tl-card` | default-390 | default-1440 | default-1440-dark | pass (radius 18, padding 24 / 16, gap 16) |
| L4 | Target titles (3 parts), Seniority (1), Years (1) in one wrapping row; stacked at 390 | identity row | default-390 | default-1440 | n/a | pass |
| L5 | Skills grid: name, years, level chip, Remove; columns 1fr 88 104 76; rows 1 px apart | skill rows | default-390 | default-1440 | default-1440-dark | pass (tracks measured: 88 / 104 / 76 px; the name column truncates to "P…" on a phone, as the design's) |
| L6 | "+ Add skill" button under the rows | button | default-390 | default-1440 | n/a | pass |
| L7 | Languages, Domains, Leadership in one auto-fit row | closing row | default-390 | default-1440 | n/a | pass |
| L8 | Preferences card: Country and City; Work modes and Employment types; Minimum salary, Currency, Period, Basis; Exclusions | preferences card | default-390 | default-1440 | default-1440-dark | pass (salary row aligned to the bottom edge at 1440, as the design) |
| L9 | Save profile and Cancel under the cards, left aligned | last row | default-390 | default-1440 | default-390-dark | pass |
| L10 | No horizontal page scroll, with the paste card and the add row open | n/a | pasteOpen-390 | pasteOpen-1440 | n/a | pass |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| T1 | h1 "Profile" 34 px (30), 700, line height 1.1, -0.02em | `tl-h1` | default-390 | default-1440 | n/a | pass (30 / 34 px) |
| T2 | Card headings h2 20 px, Space Grotesk 700, line height 1.2, -0.01em | `<h2>` | default-390 | default-1440 | n/a | pass (20 px, 24 px, -0.2 px) |
| T3 | Source card titles `<strong>`; body 13 px, line height 1.6, muted | source cards | default-390 | default-1440 | n/a | pass (16 px 700; body 13 px); superseded by A11 (v0-31) |
| T4 | Labels 13 px 600; "Skills" `<strong>` 14 px | labels | default-390 | default-1440 | n/a | pass |
| T5 | Skill name 16; years 13 muted; chip 12 / 500, radius 999, padding 4 / 10; Remove 14 muted | rows | default-390 | default-1440 | n/a | pass |
| T6 | Hints 12 px muted | hints | default-390 | default-1440 | n/a | pass |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| C1 | Upload CV: accent button with the chip "After v0 · F12" | first card | default-390 | default-1440 | default-1440-dark | pass; the button is disabled, so it is drawn at reduced opacity (allowed difference A1); superseded by A11 (v0-31) |
| C2 | Edit below, Paste JSON, + Add skill: secondary buttons, radius 8, padding 9 / 14, 14 / 600 | card buttons | default-390 | default-1440 | default-1440-dark | pass (radius 8, padding 9 / 14, 14 px 600; 44 px high against the design's 38: A2); superseded by A11 (v0-31) |
| C3 | Status banner: 1 px accent border, radius 10, padding 14 / 16, 14 px; a live region | `role="status"` | saved-390 | saved-1440 | saved-1440-dark | pass (border accent, radius 10; empty and invisible until there is a message) |
| C4 | Correction-window text in the banner and "Can be replaced once every 30 days · next: [date]" at the card's top right | banner, card header | n/a | n/a | n/a | open: backend (G1, G2) |
| C5 | Tag fields (titles, languages, domains, exclusions): radius 10, padding 6 / 8, min height 46 | tag fields | default-390 | default-1440 | default-1440-dark | pass; at 390 the placeholder of a wrapped field is clipped by about 3 px (WP03 `TagInput`, not edited here) |
| C6 | Seniority select 44 px; Years input; Country, Currency, Period, Basis selects 44 px, radius 10 | controls | default-390 | default-1440 | n/a | pass (44 px selects) / closed (WP15): the site line height is now `normal`, re-measured by the design suite for inputs (46.5 px against 46) |
| C7 | Check rows 36 px, 18 px box | rows | default-390 | default-1440 | default-1440-dark | pass at 1440 (36 px rows); 44 px rows at 390: allowed difference A3 |
| C8 | Leadership: one text input "Led a team of [N]" | `#lead` | default-390 | default-1440 | n/a | open: backend (G3): two number inputs, "People managed" and "Years leading", each with a visible label above it (section 11), are drawn instead, since `profile.v1` stores `people_managed` and `years` |
| C9 | Paste card: JSON box, "Use this profile", "Close" | built (the design draws only the button) | pasteOpen-390 | pasteOpen-1440 | pasteOpen-1440-dark | pass (design system Textarea, buttons as above) |
| C10 | Add row: Skill, Years, Level, Add, Close | built (the design draws only the button) | skillAdd-390 | skillAdd-1440 | skillAdd-1440-dark | pass (design system Input and Select) |
| C11 | Save profile (primary) and Cancel (secondary): radius 12, 15 / 600, 48 high | buttons | default-390 | default-1440 | default-1440-dark | closed (WP15): the site line height is now `normal`, re-measured by the design suite: 50.5 px measured against 48; radius, font and padding pass |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| K1 | Cards `surface` / `line`; page `bg`; text `ink`; muted hints | tokens | default-390 | default-1440 | default-390-dark, default-1440-dark | pass |
| K2 | Skill chip `chip` fill, `muted` text | chip | default-390 | default-1440 | default-1440-dark | pass |
| K3 | Banner border `accent` | banner | saved-390 | saved-1440 | saved-1440-dark | pass |
| K4 | Disabled Upload CV at reduced opacity | design system | default-390 | default-1440 | default-1440-dark | pass |

## 6. States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| ST1 | Default: saved values shown | design | default-390 | default-1440 | default-390-dark | pass |
| ST2 | Saved: banner "Saved." | built text, design's banner | saved-390 | saved-1440 | saved-1440-dark | pass |
| ST3 | Blank account: banner says nothing is saved yet, the form is empty | built | empty-390 | empty-1440 | empty-1440-dark | pass |
| ST4 | Skill add row open | built | skillAdd-390 | skillAdd-1440 | skillAdd-1440-dark | pass |
| ST5 | Paste card open | built | pasteOpen-390 | pasteOpen-1440 | pasteOpen-1440-dark | pass |
| ST6 | Draft restored: banner offers to discard it | existing behaviour | n/a | n/a | n/a | pass (unit tests; the draft is read from `sessionStorage`, see section 11, privacy) |
| ST7 | Save failed: an alert under the cards | existing behaviour | n/a | n/a | n/a | pass (`profile-view.test.tsx`, "shows an alert when the save fails": `PUT /v1/me/profile` forced to fail, the `role="alert"` message shows, the edit stays and "Saved." does not appear; mutation: dropping the `role` fails it) |

## 7. Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| I1 | Upload CV is disabled; no file input exists | F12 after v0 | default-390 | default-1440 | n/a | pass |
| I2 | Edit below puts the cursor in Target titles | button | n/a | n/a | n/a | pass; superseded by A11 (v0-31) |
| I3 | Paste JSON opens the card, a second press closes it (`aria-expanded`); a pasted contact field is refused with its reason; a valid paste fills the form without saving | button | pasteOpen-390 | pasteOpen-1440 | n/a | pass; superseded by A11 (v0-31) |
| I4 | Tags: Enter adds, the cross removes one | tag fields | default-390 | default-1440 | n/a | pass |
| I5 | A skill is removed by its Remove; "+ Add skill" opens the add row; an empty name adds nothing; Close shuts the row | rows | skillAdd-390 | skillAdd-1440 | n/a | pass |
| I6 | Preferences controls edit and keep their values | native | default-390 | default-1440 | n/a | pass |
| I7 | Save profile writes the profile and the preferences and says "Saved." | button | saved-390 | saved-1440 | n/a | pass (what is stored is asserted in the unit tests through the API client; the stand-in API resets on a page load, so the browser test checks the page's own feedback) |
| I8 | Cancel puts back what was saved | button | n/a | n/a | n/a | pass |
| I9 | Country offers the same countries as onboarding step 2 (A8); a pasted profile with another country is refused with its reason | select, paste | default-390 | default-1440 | n/a | pass |
| I10 | Languages are picked from a suggestion list as they are typed, as on onboarding step 1 (Onboarding I4, A6); unmatched text is not added | built | n/a | n/a | n/a | pass |

## 8. Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| M1 | None declared in the source | n/a | n/a | n/a | n/a | pass |

## 9. Allowed differences

| # | Difference | Reason |
|---|------------|--------|
| A1 | Upload CV is disabled (reduced opacity) | F12 is after v0; nothing reads a CV (guardrail). Decided 2026-12-05 (maintainer). A test (`no-cv-handling.test.tsx`) proves no CV code path exists behind it (see Onboarding A1) |
| A2 | Buttons are 44 px high where the design's are about 38 | the site-wide 44 px minimum for buttons |
| A3 | Check rows are the design's 36 px on a desktop and 44 px on a phone (approved WP07 precedent: `CheckboxRow` compact off at 640 px and below; measured 83 x 36 at 1440, 83 x 44 at 390) | the responsive e2e measures a phone control's box and fails under 44 px; rows touch, so an invisible area could not grow the box (same as OnboardingPrefs A2) |
| A4 | Language tags are written "Spanish (native)", stored as code and level | design wording over `profile.v1` |
| A5 | "Junior" is a seniority option | `profile.v1` allows it |
| A6 | "Target roles" (role families) is not drawn | the design has no such field |
| A7 | Placeholder data: "[N] years", "[date]", example tags | examples |
| A8 | Country options are the site's own country list (the same one onboarding step 2 offers, `schemas/profile.v1.json`'s `location.country` enum), not the design's six | the design's list is an example; a pasted or MCP profile with another country is refused by the API (maintainer, 2026-12-09) |
| A9 | "Paste JSON" shows the same prompt box as onboarding step 1, above the paste card | v0-29 (maintainer): not drawn; one shared component; superseded by A11 (v0-31) |
| A10 | A refused save lists the refused fields (as onboarding step 1 does) instead of the generic "try again" | v0-29: the server names them (422 `invalid_profile`) |
| A11 | Onboarding step 1's method tabs (Short form / Paste a profile / Connect your AI / Upload CV "Coming soon"), the same component, replace the three source cards; one card below for the chosen method: the short form ("Your profile", onboarding's labels, hints and placeholders, plus Profile's skill years and levels, domains and leadership), the prompt box and the JSON paste with "Use this profile", or the Connect your AI card. The preferences card uses onboarding step 2's fields and wording ("Where and how do you want to work?", "Country you live in", "Also show jobs that don't publish a salary"). Status banner, Save / Cancel, field-level save errors and the prefill stay | v0-31 (maintainer, 2026-12-09): approved deviation from Profile.dc.html |

## 10. Backend gaps

| # | Element | Missing |
|---|---------|---------|
| G1 | Banner "Correction window open: you can fix extraction mistakes in the CV part until [date, time]. After that it locks for 30 days." | a field in the profile response for the correction window and its end; not drawn, the banner carries only "Saved." and the empty and draft messages. Decided 2026-12-05 (maintainer): ships undrawn, open for a backend follow-up |
| G2 | "Can be replaced once every 30 days · next: [date]" | the date the CV part can next be replaced (the same cooldown field). Decided 2026-12-05 (maintainer): ships undrawn, open for a backend follow-up |
| G3 | "Led a team of [N]" (free text) | `profile.v1` stores `leadership.people_managed` and `years` as numbers; two number inputs are built from the design system until the maintainer chooses the text or the numbers. Decided 2026-12-05 (maintainer): stays as built |

## 11. Evidence notes and accessibility

- Expected failures in the full design config, not this screen's: WP03's switch host moved; WP15 retargets. They are `primitives.spec.ts:218` (switch toggles; phone and desktop) and `screenshots.spec.ts:33` (primitives `switchOn`; phone and desktop). WP03's row and spec used the old Profile page's "On-site" switch as their host; the Profile design draws checkboxes.
- Tap areas (`elementFromPoint` at the centre and 8 px inside the corners): Save profile and Cancel (48+), Edit below, Paste JSON, + Add skill, each Remove and each tag's cross (44); check rows 36 at 1440 and 44 at 390 (A3).
- Label in name: passes; the skill Remove buttons are named "Remove Go" and read "Remove". Mutation: renaming that label to "Delete {name}" fails the label-in-name test.
- Focus: rings on the years input, a Remove button, + Add skill, Country, a check, and Save profile.
- 640 / 641: card padding and h1 size flip exactly at 640 / 641.
- Lighthouse accessibility (snapshot, mobile and desktop, light and dark, including the paste card and the add row open): 1.00; the only audit failure is the old shell's account button.
- closed (WP15): `TagInput` returns focus to the field after a keyboard remove (`useFocusAfterRemove`, journey spec `focus-and-session`). Removing a tag with the keyboard drops focus to the page body; the tag field is WP03's and is not edited here (WCAG 2.4.3).
- Skill Remove keeps focus (WCAG 2.4.3): by keyboard, Enter on "Remove Go" moves focus to the next row's Remove, and removing the last row moves it to "+ Add skill" (`profile.spec.ts`, `toBeFocused`; unit test in `profile-view.test.tsx`; mutations: no focus move, wrong row and no fallback each fail).
- Leadership numbers carry a visible label ("People managed", "Years leading", 12 px 500 muted) above each input, so the name stays once a number is typed. It adds one 12 px line to that cell, a difference from the design, which draws a single input with its text as the value (G3); the label is the input's own `<label for>`, so its name is the visible text (unit test).
- Privacy of the draft: the unsaved profile is kept in `sessionStorage` under `tl.profileDraft` (this tab only, gone with it), never in `localStorage`. On load any old `tl.profileDraft` is removed from `localStorage` once. `clearProfileDraft()` (exported from `profile-form-state.ts`) empties it; WP15 calls it from sign-out. Tests: nothing under the key in `localStorage` after an edit; the draft survives a reload in a real browser; an old `localStorage` draft is removed and not used; `clearProfileDraft()` empties it. Mutations: writing to `localStorage` again and skipping the cleanup each fail.

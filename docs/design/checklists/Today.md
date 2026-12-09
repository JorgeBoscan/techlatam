# Today (signed-in ranked list)

Source: `docs/design/pages/Today.dc.html` (read as text, never rendered). Reference: `docs/design/screenshots/{desktop,phone}-{light,dark}/Today.png`. Built by WP07. Evidence: `web/e2e/design/out/today/<state>-<width>[-dark].png`, driven by `web/e2e/design/rows/today.ts`; interactions in `web/e2e/design/interactions/today.spec.ts`.

Images are named `d` (default), `vS` (vSaved), `vA` (vAll), `ao` (acctOpen, desktop), `fo` (filtersOpen, phone), `fb` (filtersOpenBottom, phone: the same dialog scrolled to its end, showing "Show results"), `lm` (loadingMore) plus the width, for example `d-1440` is `default-1440.png`. Every image was opened and read against the reference.

## 1. Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| S1 | Header: wordmark, Today (current, 2 px accent underline), My applications, Profile, Connect your AI, account button | header block, `aria-current="page"` | d-390 | d-1440 | d-1440-dark | closed (WP15): WP02's shell is in the integrated build |
| S2 | Account menu opens from the account button (desktop) | `acctOpen` | n/a | ao-1440 | ao-1440-dark | closed (WP15): WP02's shell is in the integrated build |
| S3 | Phone bottom tab bar (Today, Applications, Profile, Connect AI, Menu) and the menu sheet | `menuOpen`, `tl-only-p` | d-390 | n/a | d-390-dark | closed (WP15): WP02's shell is in the integrated build |
| S4 | Language menu (`langOpen`) | header block | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| L1 | Desktop: container 1200 px, filters aside left (`flex: 1 1 240px; max-width: 300px`), list column right | page wrapper, `aside` | n/a | d-1440 | d-1440-dark | pass (aside 266 px at 1440 as in the reference; see section 11, round 2) |
| L2 | Phone: one column, title, then three-column segmented tabs, then Filters button and Sort on one row, then the cards | `tl-only-p` block | d-390 | n/a | d-390-dark | pass |
| L3 | Page title "Today"; on desktop at 1440 the header row wraps, so Sort sits on its own line under the summary, at the left (the render's Sort and "+ Add a job from anywhere" do not fit beside the title; fixed 2026-12-06, was at the right); phone title is 28 px (the phone main's h1 has no `tl-h1` class; `.tl-h1` is on the desktop h1) | the two h1 blocks | d-390 | d-1440 | d-1440-dark | pass |
| L4 | Cards stack with a 16 px gap (desktop) and 14 px (phone) | list wrapper | vA-390 | vA-1440 | vA-390-dark | pass |
| L5 | Summary line under the title. Desktop: "[N] new jobs for you · updated [time] · eligibility checked for [country]" (14 px, gap 6). Phone: "[N] new · updated [time]" (13 px, gap 4; `Today.dc.html` phone block) | subheading | d-390 | d-1440 | d-390-dark | pass (ui-followups, 2026-12-09): drawn on both from the list response (`today-summary.tsx`, `phone` gives the short line); a part the response lacks is left out. Was: "the phone render has no summary line", which misread the phone block |
| L6 | No horizontal page scroll at 390 and 1440 | responsive rule | d-390 | d-1440 | n/a | pass (interaction test "the page never scrolls sideways") |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| T1 | Display face (Space Grotesk 700) for the title, the "Filters" h2 (18/1.2, -0.01em) and the score number; Inter elsewhere | inline `font-family` | d-390 | d-1440 | n/a | closed (WP15): fonts load, v0-10 merged (self-hosted fonts arrive with v0-10) |
| T2 | Card title 17/600 (desktop), 16/600 (phone); company 14 muted; why line 14 (desktop), 13 ink (phone) | card styles | d-390 | d-1440 | n/a | closed (WP15): fonts load, v0-10 merged (sizes and weights set as drawn; face is the fallback) |
| T3 | Source tag 11 px monospace | source chip style | d-390 | d-1440 | n/a | closed (WP15): fonts load, v0-10 merged |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| C1 | Tabs desktop: pills, radius 999, padding 8/16, 14/600, active ink on `bg` text | `goNew/goSaved/goAll` buttons | n/a | d-1440, vS-1440 | d-1440-dark | pass (min height 44 vs 40 drawn: see A1) |
| C2 | Tabs phone: segmented group, three equal columns, labels New / Saved / All | `tl-only-p` tabs | d-390, vS-390 | n/a | d-390-dark | pass |
| C3 | Filter fieldsets: Work mode, Role family (Engineering, Data, Product, Design, DevOps / SRE), Seniority (Mid, Senior, Lead / Staff), Employment type, Languages required, Salary; 14/600 legends, 1 px bottom rules | `aside` fieldsets | fo-390 | d-1440 | fo-390-dark | pass |
| C4 | Checkbox rows 36 px, 18 px box, 10 px gap, label 14 | row style | fo-390 | d-1440 | d-1440-dark | pass (44 px rows in the phone dialog: A2) |
| C5 | Salary: "Only jobs that publish a salary" checkbox plus "Minimum (USD / month)" 13/600 label and number input | salary fieldset | fo-390 | d-1440 | n/a | pass |
| C6 | "Reset filters" button, bordered, radius 8 | last aside child | fo-390 | d-1440 | d-1440-dark | pass |
| C7 | Sort select with a "Sort" label (13/600) under the summary, at the left (desktop, as the 1440 render wraps it); label hidden, select only (phone) | sort block | d-390 | d-1440 | n/a | pass |
| C8 | Desktop card: radius 18, padding 24, title link, company, "Why:" line, source tag, score ring with "Confidence:" line, and Open posting / Save / Discard… stacked | `vNew` card | n/a | d-1440 | d-1440-dark | pass except the pills (G1) |
| C9 | Phone card: radius 16, padding 14, title and company link, compact ring (52 px), why line, rule, source tag, bookmark and cross icon buttons | phone card | d-390 | n/a | d-390-dark | pass except the pills (G1) |
| C10 | Score ring: viewBox 56, r 24, stroke 5, track in chip colour on desktop and `panel` on the phone, accent arc, round caps, offset 150.8 x (1 - score/100), number centred | ring SVG | d-390 | d-1440 | d-1440-dark | pass (shape); open: score values (G4) |
| C11 | Saved bookmark is filled on the phone card; Save becomes a disabled "Saved" | A5 and existing behaviour (`useJobStatus`); no `vSaved` card in the source draws it | vS-390 | vS-1440 | vS-390-dark | pass |
| C12 | Open posting is a filled accent link (desktop only); phone title opens the job | desktop actions | n/a | d-1440 | d-1440-dark | pass |
| C13 | Phone "Filters (N)" button: sliders icon, bordered, radius 10, count of active filters | filters button | d-390 | n/a | n/a | pass |
| C14 | Pills under the title: "Remote · Chile eligible", salary, skill chips; the "Company · mode · location" line | card pills | d-390 | d-1440 | n/a | open: backend gap (G1). v0-15: the eligibility pill reads "[Country] eligible" with the list response's `country`, or "Eligible" without one |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| K1 | Surfaces use `bg-surface`, page `bg`, borders `border`, muted text `muted`, active tab ink/bg, accent for ring arc and primary button, no colour literals (`npm run check:colors` passes) | `{{token}}` placeholders | d-390 | d-1440 | d-1440-dark | pass |
| K2 | Dark values match the reference dark screenshots | `renderVals()` dark | d-390-dark | d-1440-dark | yes | pass |
| K3 | Any token the design needs and `colors.css` lacks | n/a | n/a | n/a | n/a | open: token (WP10) (none found) |

## 6. States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| ST1 | `vNew`: New tab selected, list of new jobs | `vNew` | d-390 | d-1440 | d-1440-dark | pass |
| ST2 | `vSaved`: Saved tab selected, saved jobs; "That's everything for now." under the list | `goSaved`; the end line is existing behaviour, the source has none | vS-390 | vS-1440 | vS-390-dark | pass |
| ST3 | `vAll`: All matches tab, the whole ranked list | `vAll` | vA-390 | vA-1440 | vA-390-dark | pass |
| ST4 | `nNew` / `nSaved` / `nAll`: the inactive tab look (surface, border) | `nNew`... | d-390 | d-1440 | n/a | pass |
| ST5 | `acctOpen`: account menu open (desktop) | `acctOpen` | n/a | ao-1440 | ao-1440-dark | closed (WP15): WP02's shell is in the integrated build |
| ST6 | Phone filters dialog open, full-screen, top and bottom | no render; built from the design system (FR-015) | fo-390, fb-390 | n/a | fo-390-dark, fb-390-dark | pass (added element, see A3) |
| ST7 | Endless scroll: next page loads when the end is reached, with a skeleton card and "Loading more jobs…"; no Load more button | endless-scroll note in the source | lm-390 | lm-1440 | n/a | pass |
| ST8 | Tab counts "New ([N])", "Saved ([N])", "All matches ([N])" | tab labels | d-390 | d-1440 | n/a | open: backend gap (G2) |

## 7. Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| I1 | Tabs switch the list and the selection; URL carries `tab` | `goNew/goSaved/goAll` | vS-390 | vS-1440 | n/a | pass (test "switching tabs ...") |
| I2 | Filters apply, "Reset filters" clears them (aside on desktop, dialog on phone; "Show results" closes it) | filter checkboxes | fo-390 | d-1440 | n/a | pass |
| I3 | Sort changes the order | sort select | d-390 | d-1440 | n/a | pass |
| I4 | Save moves the job to Saved and the button's visible text is "Saved" (accessible name "Saved: {title} at {company}"), disabled | Save button | vS-390 | vS-1440 | n/a | pass |
| I5 | Discard… opens the confirmation dialog; Cancel closes it; confirm closes the job | Discard… button | n/a | n/a | n/a | pass |
| I6 | Phone Filters button opens the dialog; the close button and Escape close it; scrolled to its end the dialog shows "Show results" | filters button | fo-390, fb-390 | n/a | n/a | pass |
| I7 | Scrolling loads the next page (no button) | endless scroll | lm-390 | lm-1440 | n/a | pass |
| I8 | Every card shows its source tag (via ... checked ..., or "Added by you, from ...") | source disclosure guardrail | d-390 | d-1440 | n/a | pass (mutation-proved, section 11) |
| I9 | "+ Add a job from anywhere" (desktop, secondary button beside Sort under the summary; phone, compact "+ Add job" link beside the title) links to AddJob (`/en/add-job?from=today`); the phone drawer's "Add a job" follows Privacy center; "See this month's AI ranking" stays hidden | header of the list; `a[href=AddJob.dc.html]` | d-390 | d-1440 | d-1440-dark | pass for "+ Add" (mission v0-24, F18; `today.spec.ts` "add a job from anywhere"); open for "AI ranking": F12, not built, hidden by design |

## 8. Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| M1 | Loading-more spinner rotates 0.9 s linear, off under `prefers-reduced-motion` | the source declares no ring animation; the spinner is the design system's | lm-390 | lm-1440 | n/a | pass |
| M2 | Score ring has no animation in the source | ring SVG | n/a | n/a | n/a | pass (none built) |

## 9. Allowed differences

| # | Difference | Tied to | Result |
|---|-----------|---------|--------|
| A1 | Buttons, tabs and card actions are at least 44 px high; the design draws 40 px (tabs, Save, Discard, icon buttons) | brief: 44 px minimum, design look kept | allowed |
| A2 | Filter checkbox rows are 36 px high as drawn on desktop, with a 38 px tap area (an invisible span reaching 1 px above and below the row: y 169.6 to 207.6, then 207.6 to 245.6), touching and not overlapping; 44 px rows in the phone dialog | STANDING: the design's tighter spacing wins, with a tap area as large as fits | allowed |
| A3 | The phone Filters dialog has no render: built from the dialog primitive (WP03), header with close button, the same fieldsets, a "Show results" primary button | FR-015 | allowed (record in DECISIONS, WP15) |
| A4 | "Language" row is one checkbox "Only jobs whose languages I have", mapped to the profile's languages. The source has exactly one language checkbox (`c-only-jobs-whose-languages-i-have`), so this matches the render | the source | match, not a difference |
| A5 | Save goes to a disabled "Saved" state because the API has no unsave | contract | allowed |
| A6 | Real mock data (titles, companies, sources) in place of placeholders | placeholder data | allowed |

## 10. Backend gaps (stop on the element; not invented)

| # | Screen / element | Missing field | Result |
|---|------------------|---------------|--------|
| G1 | Card pills and the "Company · mode · location" line | `Job` has no mode, location, eligibility, salary or skills | closed (v0-15): work mode, place, eligibility and salary pills and the phone card's "Company · mode" line come from `Job` (`job-facts.tsx`); skill pills have no field and stay undrawn Location is now served (migration 00013, 2026-12-05); passes. |
| G2 | Tab counts | no count endpoint | closed (v0-15): `New (n)` and `Saved (n)` on the desktop tabs from `counts` in the list response; All matches and the phone tabs carry none, as drawn |
| G3 | Summary line | no total count, updated-at or country on the list response | closed (v0-15): `counts`, `updated_at` and `country` |
| G4 | Score ring and bar values | mock `analysis.score` is 0 to 1; the contract says 0 to 100 (rings show 0 or 1) | closed (WP15): the mock's `analysis.score` is an integer 0 to 100 (`api-mock/index.test.ts` fails on a 0 to 1 value); the rings read 11, 22 and so on at 390 and 1440 |

## 11. Evidence notes

Out-of-map edits (each justified):
- `web/src/lib/job-taxonomy.ts`: added `devops_sre` to `ROLE_FAMILIES`, because the design's Role family list has "DevOps / SRE". The mock fixture spread in `jobs.ts` is `index % ROLE_FAMILIES.length`, so adding it changes which fixture jobs get which family (the fifth family now takes every fifth job).
- `web/src/components/app/job/job-card-actions.tsx` (in `job/`, shared with WP08): the card actions split by viewport (desktop column, phone icon buttons), because the two renders draw different action sets.
- `web/src/components/app/applications/application-card.tsx`: now `"use client"` and picks the phone card with `useIsPhone` (`phone` prop of `JobCard`), because it reuses `JobCard` and the card has two trees; without it Applications would always get the desktop card. `application-card.test.tsx`: the source disclosure is asserted on the new `source-tag` (the old source badge link is gone from the card) and the title says "source tag".
- `web/e2e/specs/a11y.spec.ts`: the keyboard test clicked `h1` to place focus before tabbing; the filters aside now comes before the list in the page (as the design draws it), so it clicks the aside's own heading, or tabbing would cross every card first.
- `web/e2e/specs/onboarding.spec.ts`: the incomplete-profile notice's test id is `profile-incomplete-slot` (the slot component was replaced by the card of `TodayEmpty.dc.html`) and its link is found by its `href`.
- `web/e2e/specs/journey/v0-journey.spec.ts`: the source is asserted on the card's `source-tag` test id instead of the old badge's `a[target="_blank"][title]` link, which the card no longer has.

Mutation proof recorded in the WP report: removing the source tag fails 6 card and list tests; reverting the ring offset fails 4; replacing Reset with a no-op fails 1; forcing the desktop actions on phone fails 1; swapping the layout switch fails 4. Not mutation-proved (read only): the no-new tab condition in the list body.

Expected failures at this head (not this WP's): the not-found "Jobs by country" `test.fail`, and `primitives.spec.ts:190`, "switch with the arrow keys and show the active pill in the ink fill", on the phone project only. WP03 is approved and its file frozen; that test looks for the pill tabs on `/en/today`, where the phone tabs are correctly the segmented group (radius 8). WP15 fixes it after consolidate.

Round 2 (review 1):
- Aside width: `min-w-[266px]` on the filters aside (`filters-desktop.tsx`). The source's salary input has no width, so its natural width in the design's font is the aside's minimum, and the reference draws 266 px. The fonts are not self-hosted yet (v0-10), so the natural width here is smaller; the minimum keeps the layout, with "Only jobs whose languages I have" on one line.
- Accessibility: the tabs now control a real `role="tabpanel"` (the list sits in `TabsPanel`), so the selected tab's `aria-controls` resolves. Radix mounts only the active panel, so the two inactive tabs carry no `aria-controls` (`TabsNav` removes it); before round 3 they pointed at panels that did not exist, which axe skips because `aria-selected` is false. The other Radix tab uses (token setup steps) mount one panel the same way; the primitive has no hidden-panel-per-tab pattern to match. The Open posting and Saved names start with their visible text: "Open posting: {title} at {company}" and "Saved: {title} at {company}" (new `today.json` keys `card.openPostingFor` and `card.savedFor`, en, es and pt, since `job.json` is WP08's). Checked the other actions the same way: "Save {title} at {company}" and "Discard {title} at {company}" already start with "Save" and "Discard…" (the punctuation is ignored); the icon buttons on the phone have no visible text.
- Breakpoint: `sm:` (640) replaced by `min-[641px]:` in `empty-card.tsx` and `today-view.tsx`; a unit test (`breakpoints.test.ts`) fails on any `sm:`, `md:`, `lg:`, `xl:`, `2xl:` in Today's files.
- Title link box: the desktop title link's padded box is 49.5 px high; the extra overlaps only the non-interactive "Why" line.
- Evidence: `fb` is new (the phone dialog scrolled to its end, with "Show results").
- Lighthouse accessibility on `/en/today` (round 2): 1.00 on mobile and desktop; `aria-valid-attr-value` passes on both. `label-content-name-mismatch` passes on mobile; on desktop its only hit is the shell's Account button (the old header; WP02 replaces it at consolidate).
- Evidence re-taken: `d-1440` shows the aside 266 px wide (x 144 to 410) with "Only jobs whose languages I have" on one line, as in the reference; `fb-390` shows the dialog's bottom, with the last fieldsets, "Reset filters" and "Show results".

## v0-15 screenshot pass

Captures in `docs/design/screenshots/v0-15/<screen>/` (390 and 1440 px, light and dark). Today: `oneNew` (1 job: "1 new job for you", `New (1)`, pill "Remote · Argentina eligible" + salary pill), `default` (39 jobs, summary line, counts, pills, phone "Company · mode" line), `vSaved`. Pills, counts and summary match Today.dc.html within 2 px: pass. Skill chips stay undrawn (no field).

Location pass (job-location, `docs/design/screenshots/job-location/today/`, 390 and 1440, light, retaken after e8a899c, opened and checked): hybrid and onsite cards read "Company · Hybrid · [place]" on the phone and carry a "Hybrid · [place]" pill on desktop; remote cards keep "Company · Remote" and the "Remote · [Country] eligible" pill; pass.

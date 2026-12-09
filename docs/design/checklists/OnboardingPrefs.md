# Onboarding step 2 (preferences)

Source: `docs/design/pages/OnboardingPrefs.dc.html` (read as text, never rendered). Reference: `docs/design/screenshots/{desktop,phone}-{light,dark}/OnboardingPrefs.png`. Built by WP12. Evidence: `web/e2e/design/out/onboarding-prefs/<state>-<width>[-dark].png`, driven by `web/e2e/design/rows/onboarding-prefs.ts`; interactions in `web/e2e/design/interactions/onboarding-prefs.spec.ts`.

States (images): `default` (the blank account), `filled` (the design's values: Chile, Santiago, Remote, Employee and Contractor, "PHP"), `invalidSalary` and `countryRequired` (the two errors the page can show that the design does not). Each at 390 and 1440, light and dark. Every image was opened and read against the reference.

The design source has only the shell's `<sc-if>` set (`acctOpen`, `langOpen`, `menuOpen`) and no state object for the page.

## 1. Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| S1 | Header, account and language menus, phone tab bar and menu sheet, footer | shell blocks | default-390 | default-1440 | default-1440-dark | closed (WP15): WP02's shell is in the integrated build |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| L1 | `main` 1200 max, padding 40 / 24 (24 / 16); column 900 max, gap 24 | `tl-main`, first div | default-390 | default-1440 | n/a | pass (measured in the built page by `expectColumnPaddingSwitch`: the page column pads 16 sideways and 24 on top up to 640 px, 24 and 40 from 641 px; mutation: moving the switch to `min-[700px]` fails it); card 358 / 900 wide |
| L2 | Progress group "Your preferences", "Step 2 of 3", segments: two in accent, one in `line` | progress block | default-390 | default-1440 | default-390-dark | pass (6 px segments, radius 3) |
| L3 | Card: padding 24 (16), radius 18; inner column gap 18 | `tl-card` | filled-390 | filled-1440 | filled-1440-dark | pass (padding 24 / 16, radius 18) |
| L4 | Country and City: auto-fit grid, min 200, gap 16 (two columns at 1440, one at 390) | grid | filled-390 | filled-1440 | n/a | pass (equal widths 417 / 417 at 1440, 324 at 390) |
| L5 | Work modes and Employment types: two fieldsets side by side, gap 32, wrapping | flex wrap | filled-390 | filled-1440 | n/a | pass |
| L6 | Salary row: Minimum salary, Currency, Period, Basis in one auto-fit grid (one row at 1440, stacked at 390) | grid | filled-390 | filled-1440 | n/a | pass (tested: same row at 1440 only) |
| L7 | "Also show jobs that don't publish a salary" checkbox under the salary row | `#ob-nosal` | n/a | n/a | n/a | open: backend (no field for it in `Preferences` or `profile.v1`; not drawn) |
| L8 | Exclusions: tag field full width with the hint under it | `#ob-excl` | filled-390 | filled-1440 | n/a | pass |
| L9 | Actions: Back at the left; Skip for now and Continue at the right; wrap | last div | default-390 | default-1440 | default-390-dark | pass |
| L10 | No horizontal page scroll | n/a | default-390 | default-1440 | n/a | pass (`interactions/onboarding-prefs.spec.ts`) |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| T1 | h1 34 px (30), line height 1.1, -0.02em; lead 15 px, line height 1.6, muted | `tl-h1`, `<p>` | default-390 | default-1440 | n/a | pass (30 / 34 px; lead 24 px line) |
| T2 | Labels 13 px 600; legends 13 px 600 with 6 px under | labels, `legend` | filled-390 | filled-1440 | n/a | pass (13 px 600, legend padding-bottom 6) |
| T3 | Checkbox labels 14 px; select text 14 px 500; input text 15 px | rows, selects, inputs | filled-390 | filled-1440 | n/a | pass (14 px; 14 px 500; 15 px) |
| T4 | Exclusions hint 12 px muted | `#ob-excl-hint` | filled-390 | filled-1440 | n/a | pass |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| C1 | Selects: 44 px, radius 10, padding 0 40 0 12, chevron 14 px at 14 px from the right | `select` + svg | filled-390 | filled-1440 | filled-1440-dark | pass (44 px, radius 10, padding 12 / 40) |
| C2 | Country options: Chile, Mexico, Brazil, Colombia, Argentina, Peru, Uruguay, Costa Rica | `#ob-country` | n/a | n/a | n/a | pass (allowed difference A5) |
| C3 | Currency options USD, CLP, BRL, MXN, COP, ARS (PEN and UYU added: the contract allows them) | `#ob-cur` | n/a | n/a | n/a | pass (order as the design) |
| C4 | Period: Month, Year, Hour; Basis: Gross, Net | `#ob-per`, `#ob-basis` | n/a | n/a | n/a | pass (tested) |
| C5 | City, Minimum salary: input, min height 46, radius 10, padding 11 / 12 | `#ob-city`, `#ob-sal` | filled-390 | filled-1440 | n/a | closed (WP15): the site line height is now `normal`, re-measured by the design suite: 46.5 px measured against 46 |
| C6 | Check rows: 36 px high, 18 px box, 10 px gap | rows | filled-390 | filled-1440 | filled-1440-dark | pass at 1440 (36 px rows, 18 px boxes); 44 px rows at 390: allowed difference A2 |
| C7 | Exclusions tag field: radius 10, padding 6 / 8, min height 46, placeholder "For example: PHP, crypto, on-call" | `#ob-excl` | default-390 | default-1440 | n/a | pass |
| C8 | Back, Skip for now, Continue: 48 high, radius 12, 15 / 600 | link styles | default-390 | default-1440 | default-1440-dark | closed (WP15): the site line height is now `normal`, re-measured by the design suite: 50.5 px measured against 48 |
| C9 | Invalid amount: red message under the field, field outlined | built (the design draws none) | invalidSalary-390 | invalidSalary-1440 | invalidSalary-390-dark | pass (design system Field; the field keeps what was typed) |
| C10 | No country on Continue: "Choose the country you live in." in red under the select, select outlined in `danger` | built (the design draws none) | countryRequired-390 | countryRequired-1440 | countryRequired-390-dark, countryRequired-1440-dark | pass (design system Field, as C9) |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| K1 | Card `surface` / `line`; page `bg`; text `ink`; hints `muted` | tokens | default-390 | default-1440 | default-390-dark, default-1440-dark | pass |
| K2 | Continue `accent` / `onAccent`; Back and Skip `surface` / `line` | tokens | default-390 | default-1440 | default-1440-dark | pass |
| K3 | Error text `danger` | design system | invalidSalary-390 | invalidSalary-1440 | invalidSalary-390-dark | pass |

## 6. States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| ST1 | Blank account: nothing ticked, country unchosen | default | default-390 | default-1440 | default-390-dark | pass (nothing is pre-ticked; unit and e2e tests) |
| ST2 | Filled as the design draws | filled | filled-390 | filled-1440 | filled-1440-dark | pass |
| ST3 | An amount outside 0 to 10000000 or not a number | built | invalidSalary-390 | invalidSalary-1440 | invalidSalary-390-dark | pass |
| ST4 | Continue without a country: the country is required (maintainer, 2026-12-09) | built | countryRequired-390 | countryRequired-1440 | countryRequired-390-dark | pass |

## 7. Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| I1 | Country and City take a choice and a text and keep them | native | filled-390 | filled-1440 | n/a | pass |
| I2 | A check toggles on a click on its text; both groups are labelled groups | `label for` | filled-390 | filled-1440 | n/a | pass |
| I3 | Salary: amount, then currency, period, basis from their lists | native | filled-390 | filled-1440 | n/a | pass |
| I4 | Exclusions: Enter adds, the cross removes one | tag field | filled-390 | filled-1440 | n/a | pass |
| I5 | Back returns to step 1 | `<a href="Onboarding…">` | n/a | n/a | n/a | pass |
| I6 | Skip for now leaves for Today | `<a href="TodayEmpty…">` | n/a | n/a | n/a | pass |
| I7 | Continue saves and goes to step 3; its lead names the chosen country | `<a href="OnboardingList…">` | n/a | n/a | n/a | pass |
| I8 | Continue without a country stays on step 2, saves nothing and shows the message under the select; choosing a country clears it | built (ST4) | countryRequired-390 | countryRequired-1440 | n/a | pass |

## 8. Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| M1 | None declared in the source | n/a | n/a | n/a | n/a | pass |

## 9. Allowed differences

| # | Difference | Reason |
|---|------------|--------|
| A1 | City, employment types, period and basis are written to the profile's preference half, which can mark the profile as started (`has_profile` means any profile data was saved) | `Preferences` has no field for them; `profile.v1` has. Decided 2026-12-05 (maintainer). |
| A2 | Check rows are the design's 36 px on a desktop and 44 px on a phone (WP07's `CheckboxRow`, `compact` off at 640 px and below, as Today's filter dialog does) | the responsive e2e (`responsive.spec.ts`, not editable here) fails any phone control whose box is under 44 px; rows touch, so an invisible area could not grow the box. Measured: 83 x 36 at 1440, 83 x 44 at 390; `elementFromPoint` answers the row on its whole box |
| A3 | "Choose a country" is the first option of a blank account | the design preselects an example country |
| A4 | Placeholder data: "[amount]" | example |
| A5 | Country options are the site's own country list, sorted by name in the page's language, not the design's eight | countries are data, not code (AGENTS.md); the design's list is an example. The list is `schemas/profile.v1.json`'s `location.country` enum, which the API and MCP tools enforce; `web/src/i18n/country-locale.ts` is pinned to it by a test |
| A6 | The country is required: Continue without one shows a message under the select (C10) | maintainer, 2026-12-09; the design draws no required marker, so none is drawn |
| A7 | Profile, not Today, is the current nav item on every onboarding step (header and tab bar) | maintainer, 2026-12-09 (v0-29): the steps build the profile; the render draws Today |

## 10. Backend gaps

| # | Element | Missing |
|---|---------|---------|
| G1 | "Also show jobs that don't publish a salary" (`#ob-nosal`) | a field to hold it in `Preferences` or `profile.v1` (the Today filter has its own "only jobs that publish a salary" and no stored counterpart); closed (v0-15): `Preferences.include_no_salary`, absent means checked; the checkbox sits between the salary row and the exclusions, saved with the step (`preferences-fields.tsx`). The Profile page's render has no such control, so it is not drawn there; the Profile page keeps the stored value when it saves |

## 11. Evidence notes and accessibility

- Tap areas, label in name and focus ring measured as in `Onboarding.md`; every control takes keyboard focus and shows a ring.
- 640 / 641: card padding flips at exactly 640 / 641 (`expectSwitchAt640`).
- Lighthouse accessibility (snapshot, mobile and desktop, light and dark): 1.00; the only audit failure is the old shell's account button.
- closed (WP15): `TagInput` returns focus to the field after a keyboard remove (`useFocusAfterRemove`, journey spec `focus-and-session`). Removing a tag with the keyboard drops focus to the page body; the tag field is WP03's and is not edited here (WCAG 2.4.3).

## v0-15 screenshot pass

Captures in `docs/design/screenshots/v0-15/<screen>/` (390 and 1440 px, light and dark). Onboarding preferences: `default` (#ob-nosal ticked) and `noSalaryOff` (unticked), 18 px box, 36 px row, between the salary row and the exclusions: pass.

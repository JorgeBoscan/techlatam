# CountryRole

Source: `docs/design/pages/CountryRole.dc.html` (new, v1-52; prop `salaryHidden`). Built routes: `/en/tech-jobs/mexico/design` (default: four salary bands), `/en/tech-jobs/brazil/design` (state `salary-hidden`: 6 US$ salaries, no band), `/en/tech-jobs/chile/design` (state `few-jobs`: 6 jobs, no companies, no introduction, noindex), `/es/empleos-tecnologia/brasil/diseno` (`es`) and `/pt/vagas-tecnologia/brasil/design` (`pt`). Evidence: `web/e2e/design/out/country-role/` (git-ignored). Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/CountryRole.png` (the delivered captures; the dark ones show the salary-hidden state, see `screenshots/README.md`; every delivered capture is in `screenshots/country-role/`). The built `default` images were compared side by side with the references at 390 and 1440, light and dark; `salary-hidden` with the delivered dark captures.

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `d390D` = `default-390-dark.png`, `dDark` = `default-1440-dark.png`; `h…` = `salary-hidden-…`, `f…` = `few-jobs-…`, `e…` = `es-…`, `p…` = `pt-…` in the same way.

The page shows aggregates only (C-001): counts, shares, US$ ranges and company names, no job title, description or link to a job; it is plain static HTML (C-003), the only disclosure on the country page is a native `<details>`.

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Main: max 1200, padding 40/24 (24/16 at 390); one column, gap 24 | `main.tl-main`, `div style="display:flex; flex-direction:column; gap:24px"` | d390 | d1440 | d390D, dDark | pass |
| 2 | Title block max 820, gap 12 | `div ... max-width:820px` | d390 | d1440 | d390D, dDark | pass |
| 3 | Four tiles: `flex-wrap`, gap 16, each `flex: 1 1 220px`: four across at 1440, one per row at 390 | first `flex-wrap` row | d390 | d1440 | d390D, dDark | pass (interaction spec measures it) |
| 4 | "By work mode" (`flex: 1 1 460px`) and "Typical salary ranges" (`flex: 1 1 460px`, `min-width: 0`) side by side at 1440, stacked at 390 | second `flex-wrap` row | d390 | d1440 | d390D, dDark | pass |
| 5 | Companies card and CTA card (`flex: 1 1 420px` each) in one row, `align-items: flex-start` | third row | d390 | d1440 | d390D, dDark | pass |
| 6 | "{Type} jobs in other countries", "Other job types in {country}": column gap 10, chips wrap with gap 8; back link last | last blocks | d390 | d1440 | d390D, dDark | pass |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 7 | Breadcrumb "Home / Countries / Mexico / Design": 14 px `muted`, links `accentText` underlined, the job type a plain `span aria-current="page"` | `nav aria-label="Breadcrumb"` | d390 | d1440 | d390D, dDark | pass (same component as Country.md row 8) |
| 8 | h1: Space Grotesk 700, 44 px (30 at 390), 1.1, -0.02em, "Remote design jobs you can take from Mexico" | `h1.tl-h1` | d390 | d1440 | d390D, dDark | pass: two lines at 1440, two at 390 as drawn |
| 9 | Intro 17 px / 1.6 `muted` (hand-written; the design shows a bracketed placeholder) | `p style="font-size:17px"` | d390 | d1440 | d390D, dDark | pass (allowed difference A1) |
| 10 | "last update [date] · figures only, no job listings": 13 px / 1.6 `muted`; **no "Updated daily"** (maintainer, 2026-12-22: the figures refresh per deploy) | `p style="font-size:13px"` | d390 | d1440 | d390D, dDark | pass (allowed difference A2) |
| 11 | Tile label 12 px 700 uppercase .08em `accentText`; number Space Grotesk 700 34 px; note 13 px / 1.6 `muted` | tile `span`s, `p` | d390 | d1440 | d390D, dDark | pass |
| 12 | Card titles "By work mode", "Typical salary ranges", "Companies hiring the most", chip headings: Space Grotesk 700 18 px, 1.2, -0.01em; CTA title 20 px | `h2` | d390 | d1440 | d390D, dDark | pass |
| 13 | Salary explanation 13 px / 1.6 `muted`; row text 14 px; scale labels 12 px `muted` | `p`, row `div`s | d390 | d1440 | d390D, dDark | pass |
| 14 | Scale labels: `gap: 8px` between min and max. **Departs from the render, by maintainer decision (2026-12-22)**: at 390 px the render's labels touch ("US$800US$7,000") | scale `div`, `gap-2` | d390 | d1440 | d390D | pass |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 14 | Cards: `surface`, 1 px `line`, radius 18, padding 24 (16 at 390); CTA card has the `accent` border | `.tl-card` | d390 | d1440 | d390D, dDark | pass |
| 15 | Work-mode bar rows as the country page (160 px label, 14 px `panel` track, `accent` fill = share, 60 px count) | bar `div`s | d390 | d1440 | d390D, dDark | pass |
| 16 | Salary rows: 110 px label, track `flex: 1 1 auto` 14 px high on `panel`, `accent` bar positioned from p25 to p75 on one shared scale (left `%`, right `calc(100% - %)`), 132 px right-aligned `muted` "US$min–max", gap 12; one row per band the file carries, in `seniority_bands` order | `div ... flex: 0 0 110px`, `position:absolute; left; right` | d390 | d1440 | d390D, dDark | pass (unit test pins the scale maths; interaction spec checks bars are ordered) |
| 17 | Scale row under the rows: 12 px `muted`, `padding-left: 122px; padding-right: 144px`, space-between, the smallest p25 and the largest p75 | last `div aria-hidden` of the card | d390 | d1440 | d390D, dDark | pass. At 390 the two labels touch ("US$800US$7,000"), exactly as the delivered phone capture draws them |
| 18 | Hidden state: dashed `line` box radius 12, padding 16, info icon 20 px `muted`, bold 15 px title, 14 px `muted` text; `role="note"` | `sc-if salaryHidden` | h390 | h1440 | h390D, hDark | pass (compared with `country-role-salary-hidden-*-dark.png`); the why-line counts US$ salaries (maintainer) |
| 19 | Companies card: rows 10 px padding, `line` bottom border, name left, count right | `li` | d390 | d1440 | d390D, dDark | pass |
| 20 | CTA: "Sign in with Google" primary and "Connect your AI" secondary, 48 px | buttons | d390 | d1440 | d390D, dDark | pass |
| 21 | Chips: radius 999, 1 px `line`, padding 8/14, **min height 44**, 14 px `ink`; a two-letter chip is at least 44 wide (touch-target rule) | chip `a` | d390 | d1440 | d390D, dDark | pass |
| 22 | Back link: chevron left 16 px, 15 px / 600 `accentText`, min height 44, no underline | last `a` | d390 | d1440 | d390D, dDark | pass |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 23 | `bg`, `surface`, `ink`, `muted`, `line`, `panel`, `accent`, `accentText` light and dark; the repo's `tokens.json`, not the zip's | script `renderVals` | d390 | d1440 | d390D, dDark | pass |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 24 | Salary hidden (no band in `usd_salary_bands`): the salary tile says "Too few to show a range yet", the card shows the dashed note; no bar, no range | `salaryHidden` | h390 | h1440 | h390D, hDark | pass |
| 25 | Few jobs (Chile x design, 6 jobs): reads complete; no introduction; companies "Not enough data yet."; noindex and not in the sitemap | no source state; native to the design system (FR-015) | f390 | f1440 | f390D, fDark | pass |
| 26 | Spanish and Portuguese: longer labels and the pt article ("no Brasil"), no overflow at 390 | `es`, `pt` states | e390, p390 | e1440, p1440 | e390D, pDark | pass |
| 27 | `menuOpen`, `langOpen` (the shell's) | `sc-if` | n/a | n/a | n/a | pass: the shell's own checklist |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 28 | Breadcrumb Home, Countries and the country go there; the job type is the current page | `a href=...` | n/a | n/a | n/a | pass: `interactions/country-role.spec.ts` |
| 29 | A "{Type} jobs in other countries" chip opens that country's page for the same job type; an "Other job types" chip opens that type in this country | `a href="CountryRole.dc.html"` | n/a | n/a | n/a | pass |
| 30 | "All tech jobs from Mexico" returns to the country page | `a href="Country.dc.html"` | n/a | n/a | n/a | pass |
| 31 | "Sign in with Google" and "Connect your AI" | `a href="SignIn.dc.html"`, `a href="ConnectAI.dc.html"` | n/a | n/a | n/a | pass |
| 32 | The page reads with JavaScript off (every number is in the HTML) | design note "No JavaScript" | n/a | n/a | n/a | pass: `specs/country-pages.spec.ts` (`@js-off-desktop`) |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 33 | No transitions or animations declared | none in the source | n/a | n/a | n/a | pass |

## Backend gaps

None. Every figure is in the figures file's `roles` entry for the country and job type. The tile sub-note's job type description is locale copy (15 neutral descriptions in `countries.json`, coordinator decision 2026-12-22), not computed from jobs.

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Real figures and the hand-written introduction replace `[N]`, `[date]` and the bracketed intro; Mexico (three companies) is the default evidence | Placeholder data | The built page shows fixture data |
| A2 | "Last update {date} · figures only, no job listings" without "Updated daily" | Maintainer, 2026-12-22 | No schedule refreshes the figures; the claim was removed everywhere |
| A3 | The hidden-state sentence and the salary explanation say "in US$" ("…publish a salary in US$") | Maintainer: the line counts US$ salaries | The count is `usd_salaried_jobs` |
| A4 | "Design jobs in other countries" lists every other country with at least one design job (two in the fixture; the design draws seven) | Placeholder data | The chip list follows the data |
| A5 | Shell differences as on the other public pages (theme icon, footer links): not this page's | Shell | Shell.md |

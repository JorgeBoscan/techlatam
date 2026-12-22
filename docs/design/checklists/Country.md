# Country

Source: `docs/design/pages/Country.dc.html`. Built routes: `/en/tech-jobs/mexico` (default, every figure and five companies), `/en/tech-jobs/chile` (state `sparse`: no company list, no employment split), `/es/empleos-tecnologia/brasil` (`es`) and `/pt/vagas-tecnologia/brasil` (`pt`), the other two slugs and the longer text. Evidence: `web/e2e/design/out/country/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Country.png`; the built `default` images were compared with them side by side at 390 and 1440, light and dark.

The role card was changed in v1-52 (`docs/design/diffs` delivery, `screenshots/country/country-updated-role-links-desktop-light.png`, 1280 px light, is the only reference for it); rows 33 to 36 below are that change.

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `d390D` = `default-390-dark.png`, `dDark` = `default-1440-dark.png`; `s…` = `sparse-…`, `e…` = `es-…`, `p…` = `pt-…` in the same way.

The shell is WP02's and reaches this lane at consolidate; the evidence shows the old shell (`closed (WP15): WP02's shell is in the integrated build`). Fonts fall back until v0-10 merges (`closed (WP15): fonts load, v0-10 merged`). The page shows aggregates only (C-003): counts, shares and company names, no job title, description or link.

## Shell

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Public header and footer as in NotFound.md rows 1 to 9b; "Countries" is the active nav item | `header`, `footer` | d390 | d1440 | d390D, dDark | closed (WP15): WP02's shell is in the integrated build |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 2 | Main: max 1200, padding 40/24 (24/16 at 390); one column, gap 24 | `main.tl-main`, `div style="display:flex; flex-direction:column; gap:24px"` | d390 | d1440 | d390D, dDark | pass |
| 3 | Title block max 820, gap 12 | `div ... max-width:820px` | d390 | d1440 | d390D, dDark | pass |
| 4 | Four stat cards: `flex-wrap`, gap 16, each `flex: 1 1 220px`: four across at 1440, one per row at 390 | `div style="display:flex; flex-wrap:wrap; gap:16px"` | d390 | d1440 | d390D, dDark | pass (interaction spec measures it) |
| 5 | Two breakdown cards, `flex: 1 1 460px`, gap 16: side by side at 1440, stacked at 390 | second `flex-wrap` row | d390 | d1440 | d390D, dDark | pass |
| 6 | Companies card (`flex: 1 1 420px`) and CTA card (`flex: 1 1 420px`) in one row, `align-items: flex-start` | third row | d390 | d1440 | d390D, dDark | pass |
| 7 | "Other countries": column gap 10, chips wrap with gap 8 | last block | d390 | d1440 | d390D, dDark | pass |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 8 | Breadcrumb: 14 px, `muted`; links in the link colour (`accentText`) and **underlined, as the source's default anchor style** (`a{color:var(--tl-link)}`, no `text-decoration:none` on these anchors); " / " between; the current page a plain `span aria-current="page"` | `nav aria-label="Breadcrumb"`, `a{color:var(--tl-link)}` | d390 | d1440 | d390D, dDark | pass |
| 9 | h1: Space Grotesk 700, 44 px (30 at 390), line height 1.1, -0.02em, "Remote tech jobs you can take from [country]" | `h1.tl-h1` | d390 | d1440 | d390D, dDark | pass for size and wrap (two lines at 1440); closed (WP15): fonts load, v0-10 merged |
| 10 | Intro 17 px / 1.6 `muted` (hand-written text from the country file; the design shows a bracketed placeholder) | `p style="font-size:17px"` | d390 | d1440 | d390D, dDark | pass (allowed difference A1) |
| 11 | "Updated daily · last update [date] · figures only, no job listings": 13 px / 1.6 `muted` | `p style="font-size:13px"` | d390 | d1440 | d390D, dDark | pass for style; the app drops "Updated daily" (maintainer, 2026-12-22, allowed difference A5) |
| 12 | Stat label: 12 px, 700, uppercase, .08em, `accentText` | `span style="font-size:12px; ... text-transform:uppercase"` | d390 | d1440 | d390D, dDark | pass |
| 13 | Stat number: Space Grotesk 700, 34 px | `span style="font-family:'Space Grotesk'; font-size:34px"` | d390 | d1440 | d390D, dDark | pass for size; closed (WP15): fonts load, v0-10 merged |
| 14 | Stat note: 13 px / 1.6 `muted` | `p style="font-size:13px"` | d390 | d1440 | d390D, dDark | pass |
| 15 | Card titles "By work mode", "By role family", "Companies hiring the most", "Other countries": Space Grotesk 700, 18 px, line height 1.2, -0.01em | `h2` | d390 | d1440 | d390D, dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 16 | CTA title 20 px / 700; CTA body 15 px / 1.6 `muted` | `h2 ... font-size:20px`, `p font-size:15px` | d390 | d1440 | d390D, dDark | pass |
| 17 | Breakdown rows 14 px; company rows 14 px with the count in `muted` | `div ... font-size:14px` | d390 | d1440 | d390D, dDark | pass |
| 18 | Chips 14 px `ink` | chip `a` | d390 | d1440 | d390D, dDark | pass |
| 19 | Line height `normal` where the source sets none | n/a | d390 | d1440 | d390D, dDark | pass |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 20 | Cards: `surface`, 1 px `line`, radius 18, padding 24 (16 at 390), no shadow | `.tl-card` | d390 | d1440 | d390D, dDark | pass |
| 21 | Bar rows: 160 px label, track `flex: 1 1 auto`, 14 px high, `panel` fill, radius 4; fill `accent`, radius 4, width = the row's share of the card; 60 px right-aligned count in `muted`; gap 12 | bar `div`s | d390 | d1440 | d390D, dDark | pass. The spec text says "on `chip`"; the source draws the track in `panel`, and the source wins |
| 22 | Companies list: rows with 10 px vertical padding, 1 px `line` bottom border (also on the last row), name left, count right | `li style="display:flex; justify-content:space-between; padding:10px 0; border-bottom:1px solid {{line}}"` | d390 | d1440 | d390D, dDark | pass |
| 23 | CTA card: card with an `accent` border; "Sign in with Google" primary (radius 12, 13/20, 15/600, 48), "Connect your AI" secondary (`surface`, `line` border, `ink`), gap 12, wraps | `border-color:{{accent}}`, buttons | d390 | d1440 | d390D, dDark | pass (button text weight and size as the source; heights 48 as drawn) |
| 24 | Chips: radius 999, 1 px `line` border, padding 8/14, min height 36, `ink`, no fill | `a style="border-radius:999px; padding:8px 14px; min-height:36px"` | d390 | d1440 | d390D, dDark | pass: drawn 36 px (37 to 38 with the fallback face, never 44); tap area 44 through an invisible pad, see A3 |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 25 | `bg`, `surface`, `ink`, `muted`, `line`, `panel`, `accent`, `accentText` in light and dark | script `renderVals` | d390 | d1440 | d390D, dDark | pass |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 26 | `menuOpen`, `langOpen` (the shell's) | `sc-if` | n/a | n/a | n/a | closed (WP15): WP02's shell is in the integrated build |
| 27 | Sparse country (Chile: 19 jobs, no companies, no employment split): "Not enough data yet." and the "not enough jobs yet" stat cards read complete, not broken | no source state; native to the design system (FR-015) | s390 | s1440 | s390D, sDark | pass |
| 28 | Spanish and Portuguese slugs: long intro, longer labels ("Empleado vs. contratista", "Por familia de función"), no overflow at 390 | `es`, `pt` states | e390, p390 | e1440, p1440 | e390D, pDark | pass |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 29 | Breadcrumb "Home" and "Countries" navigate | `a href="Main.dc.html"`, `a href="Countries.dc.html"` | n/a | n/a | n/a | pass: `interactions/country.spec.ts` |
| 30 | "Sign in with Google" goes to sign in; "Connect your AI" goes to the Connect your AI page (`/connect`; the old link `/connect-ai` had no page) | `a href="SignIn.dc.html"`, `a href="ConnectAI.dc.html"` | n/a | n/a | n/a | pass |
| 31 | Each "Other countries" chip opens that country's page | `a href="Country.dc.html"` | n/a | n/a | n/a | pass |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 32 | No transitions or animations declared | none in the source | n/a | n/a | n/a | pass |

## By role family (v1-52)

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 33 | The four biggest job types are link rows: the whole row is the link (`display:flex; gap:12; min-height:44; no underline`); name in `accentText`, 500, underlined with offset 3 px, 160 px; `panel` track and `accent` fill as before; 60 px count `muted`; chevron right 14 px `muted` | `a href="CountryRole.dc.html"` rows | d390 | d1440 | d390D, dDark | pass (compared with the delivered 1280 px capture) |
| 34 | `<details>` with a 1 px `line` top border and 8 px top padding; summary: "{N} more job types" (N computed: types minus four), chevron down, min height 44, 14 px / 600 `accentText`, no marker; inside, link chips (radius 999, 1 px `line`, 14 px, min height 44) for the other job types, gap 8 | `details`, `summary`, chips | d390 | d1440 | d390D, dDark | pass; the list opens with JavaScript off (`interactions/country.spec.ts`) |
| 35 | Labels come from the figures file (`role_families`), by count, ties in taxonomy order; no "Sales and other" row | data | d390 | d1440 | d390D, dDark | pass |
| 36 | A country with no job type jobs shows "Not enough data yet." and no `<details>` | no source state | n/a | n/a | n/a | pass: unit test (`country/content.test.tsx`, Cuba); Chile (`sparse`) has jobs, so it shows its rows |

## Backend gaps

None found: every figure the design shows (eligible jobs, publish-salary share and range, English share, employee/contractor split, work-mode and role-family counts, top companies) is in `web/fixtures/countries.json` and the page renders it. The employee/contractor card and the salary card fall back to a "not enough data" card when the data is below threshold, as before.

## Edits outside the WP's file map

- **`web/src/app/[locale]/(public)/content-page.tsx`** (not in WP06's `owned_files`): the shared page frame, title block, card and button classes of the public content pages. It was rewritten to carry the designs' shared values (frame padding 40/24 and 24/16 on a phone with a 24 px gap, card padding and radius, button sizes, title sizes) in one place, so Countries, Country, Sources, Legal, FAQ, How it works, the 404 and Maintenance stop repeating them. Its importers are all WP06 pages (`not-found.tsx`, `sources`, `how-it-works`, `faq`, `countries`, `legal`, `country/*`, `maintenance`); no other WP imports it (`grep content-page web/src`).
- **`web/src/components/public/breadcrumbs.tsx`** is in the map, but WP08's `components/app/job/job-detail-content.tsx` also uses it (trail "Today / job title"). After this WP it draws there as on the Country page: one inline run in 14 px `muted`, links in `accentText` underlined (each an inline link in a sentence, so the touch-target helper's inline exception applies and its 44 px tap area comes from the pseudo-element), "/" between, the current page plain `muted` text. Before, it carried its own `max-w-[1200px] px-5 py-3` wrapper, `text-border` slashes and a medium-weight `text` current item; that wrapper is gone, and `job-detail-content.tsx`'s own container (`max-w-[1200px] px-5 py-8 gap-6`) now supplies the frame. JobDetail.dc.html draws no breadcrumb, so WP08 decides whether to keep it. The app shell passes an empty trail and still renders nothing.

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Real figures and the hand-written intro replace `[N]`, `[date]` and the bracketed intro; Mexico (five companies) is the default evidence | Placeholder data | The built page shows fixture data |
| A2 | Seven "Other countries" chips in the design; the app shows the other published countries, biggest first, capped at seven (`CHIP_COUNT` in `other-countries.tsx`; three in the fixture) | Placeholder data | The chip list follows the data |
| A3 | Chips drawn 36 px keep that look; the tap area is 44 px through an invisible 4 px pad above and below. Breadcrumb links are drawn about 17 px tall with their text exactly where the design puts it (Home at the nav's left edge, one 3.8 px inline space before the "/"; the trail is one inline run, as in the source); the tap area is a separate box from a pseudo-element, 44 px tall and at least 44 px wide, from the text's left edge to the right. Measured on the built page at 390 and 1440 (`measure.log`, `elementFromPoint`): Home hit area 44.5 x 44.5 px starting 0.5 px left of the text (text 38.3 px wide, so it runs 6 px over the "/" and its spaces and stops before "Countries", which starts 50.0 px from the nav's left), Countries 63 x 44.5 px; nav height 17 px | Maintainer standing rule 2026-12-04 (design tighter than 44: the look wins, the tap area is as large as fits) | `interactions/country.spec.ts` measures both the text position and the tap area |
| A5 | "Updated daily" is dropped from the update line ("Last update {date} · figures only, no job listings"); the intro files and locale strings no longer claim a daily refresh | Maintainer, 2026-12-22 | No schedule refreshes the figures; they refresh per deploy |
| A4 | Source fonts load from Google Fonts | FR-012 | Self-hosted by v0-10 |

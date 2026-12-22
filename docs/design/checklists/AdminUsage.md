# Admin usage

Source: `docs/design/pages/AdminUsage.dc.html`, read as text only (never rendered, its `support.js` never loaded). Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/AdminUsage.png` (the 7-day Operations tab) and the state shots in `docs/design/screenshots/admin-usage/`. Built page: `/en/admin/usage` (`web/src/app/[locale]/(app)/admin/usage/`, inside the admin frame `admin-frame.tsx`; row `web/e2e/design/rows/admin-usage.ts`, interactions `web/e2e/design/interactions/admin-usage.spec.ts`). Evidence: `web/e2e/design/out/admin-usage/<state>-<width>[-dark].png`.

States in the row file (each is `<state>-390.png`, `<state>-1440.png`, `<state>-390-dark.png`, `<state>-1440-dark.png`): `default` (Operations, 7 days), `ops-30`, `ops-90`, `alerts`, `no-aws`, `small` (every count of people under k), `empty`, `loading`, `error`, `traffic`, `traffic-30`, `traffic-90`, `traffic-empty`, `product`, `product-30`, `product-90`, `product-small`, `product-empty` and `overview-hidden-weekly` (the Overview, not this page). Shorthand below: `d` = default, `a` = alerts, `s` = small, `e` = empty, `t30` = traffic-30, `p30` = product-30, `ps` = product-small.

Decisions behind this page: the data and its hiding rules are WP01's (`docs/DECISIONS.md`, v1-47 rows); the maintainer's answers Q9, Q10 and Q11 (2026-12-21) and every difference from the render are in the v1-47 WP02 rows of `docs/DECISIONS.md`. What the render draws with placeholders (`[N]`, `[date]`, `[time]`, `[k]`, bar heights) is not content to copy; the built page draws real values.

Fields the API sends and the page does not show (by design): `dau.total` (the render draws the two channels), `retention_by_channel`, the 4xx counts, the per-day `ai_votes` points (only their totals are used), each source's `finished_at` (the card shows the run's time).

## Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1 | The admin frame: menu "Admin" eyebrow (12 / 700 uppercase `accent-text`) and links (14 px, `muted`; the current one on `panel`, `ink`, 600), a column `flex: 1 1 200px; max-width: 240px`, 12 px under the header on desktop, stacked above the page on a phone | `nav aria-label=Admin` | `d-390` | `d-1440` | `d-1440-dark` | pass: opened; links are 44 px tall (the touch rule), so the menu is taller than the render's 35 px pitch (allowed: web/AGENTS.md touch targets, as on every admin page) |
| 2 | Usage is the second link ("Overview", "Usage", "Users and waitlist", ...), the current page, with `aria-current="page"`; the links to Review queue and Audit log are not built, so the menu has six links where the render has eight | `nav` | `d-390` | `d-1440` | `d-1440-dark` | pass: opened; spec "Usage is second in the admin menu" |
| 3 | Header and footer are the app shell's (signed-in header, footer with the source links); nothing of the page's own | shell | `d-390` | `d-1440` | `d-1440-dark` | pass: opened; the avatar initials and the theme icon differ by the signed-in account (placeholder) |
| 4 | A user session gets the not-found page, never the page or its menu | spec FR-006 | n/a | n/a | n/a | pass: spec "a user session gets the not-found page" |

## Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 5 | Main: `max-width: 1200px`, padding 32 / 24 (24 / 16 on a phone); the menu and the page side by side with a 32 px gap, wrapping; the page column `flex: 999 1 560px`, 20 px between blocks | `main.tl-main`, `div` flex | `d-390` | `d-1440` | `d-1440-dark` | pass: opened |
| 6 | Header row: H1 "Usage" (Space Grotesk 700, 32 px, 30 on a phone, line 1.1, -0.02em) with the line "Totals only, per day. Admin and test accounts are left out." (13 / 1.6 `muted`) on the left; the "Range" group on the right (wraps under the title on a phone), aligned to the bottom | `h1.tl-h1`, `div role=group` | `d-390` | `d-1440` | `d-1440-dark` | pass: opened |
| 7 | Range group: label "Range" 13 px `muted`; three buttons "7 days", "30 days", "90 days", radius 8, padding 9 / 12, 14 / 600, min 44 x 64, the pressed one on `accent` with `on-accent` text, the others `surface` with a `line` border | `button aria-pressed` | `d-390`, `ops-30-390` | `d-1440`, `ops-30-1440` | `d-1440-dark` | pass: opened |
| 8 | Tabs: a tablist with a bottom `line` border; "Operations", "Traffic", "Product", 15 / 600, padding 10 / 14, min-height 44, the selected one `ink` with a 2 px `accent` underline, the others `muted`; on a phone each takes an equal third | `div.tu-tabs role=tablist` | `d-390`, `t30-390` | `d-1440`, `t30-1440` | `d-1440-dark` | pass: opened |
| 9 | Operations: "Generated at [time] · last N days · changes compare with the previous N days" (13 / 1.6 `muted`); then the banner when something warns; the Sources card full width; requests (`flex: 2 1 480px`) beside Spend (`flex: 1 1 280px`) with a 16 px gap; the "Today" title and three cards (`1 1 200px`, 12 px gap); the "Service" title and the Jobs open and Unknown terms cards (`1 1 200px`), then AI rankings, Reviews and reports and Users (`1 1 240px`) | tab Operations | `d-390`, `a-390` | `d-1440`, `a-1440` | `a-1440-dark` | pass: opened |
| 10 | Traffic: the line with " · admins included in visits"; the note "Admins are included here. ..." on `panel` (radius 14, padding 12 / 16, an info icon, "Admins are included here." bold); Visits and Unique visitors cards (`1 1 380px`, 16 px gap) with a 24 px bar chart each, then "Visits per page" full width, "Visits by visitor country" and "Visits by referring site" side by side (`1 1 380px`), then the requests card | tab Traffic | `traffic-390`, `t30-390` | `t30-1440` | `traffic-90-390-dark` | pass: opened |
| 11 | Product: "Sign-up funnel" card full width (five bars and the weekly table), "Retention by sign-up week", "Daily views per screen" and "Daily calls per MCP tool" side by side, the "Website vs AI app" title with two channel cards, "Source value" full width | tab Product | `product-390` | `p30-1440` | `product-90-1440-dark` | pass: opened |
| 12 | Cards: radius 18, 1px `line`, padding 24 (16 on a phone), `surface`, `min-width: 0`; the 12 px column inside | `.tl-card` | `d-390` | `d-1440` | `d-1440-dark` | pass: opened |
| 13 | No horizontal page scroll at 360, 390, 768, 1280 and 1440 on every tab at 90 days; a wide table scrolls inside its own box (`min-width: 560px` on a phone) | `.tu-scroll` | n/a | n/a | n/a | pass: spec "no horizontal page scroll at 360, 390, 768, 1280, 1440 px" (three tabs) |
| 14 | The page is only as tall as its content (the screen-reader tables are clipped, so they do not stretch it) | built | n/a | n/a | n/a | pass: spec "the page is only as tall as its content" |

## Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 15 | Card titles (h2): Space Grotesk 700, 18 px, 1.2, -0.01em; the section titles "Today", "Service", "Website vs AI app" 22 px | `h2`, `h2.tl-h2` | `d-390` | `d-1440` | `d-1440-dark` | pass: opened |
| 16 | Eyebrows: 12 / 700 uppercase, 0.08em, `accent-text`; big numbers Space Grotesk 700, 28 px, 1.1; "Not yet counted" in the same size; notes 13 / 1.6 `muted` | `span`, `p` | `d-390` | `d-1440` | `d-1440-dark` | pass: opened |
| 17 | Tables: header cells 12 / 600 `muted`, nowrap; cells 14 px, padding 10 / 12, a 1px bottom border, the last row none; numbers right-aligned; the tool names in the mono face | `.tu-t` | `t30-390` | `t30-1440` | `product-90-1440-dark` | pass: opened |

## Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 18 | Change chip: a pill (radius 999, padding 4 / 10, 12 / 600, `chip` background, `ink`), "▲12 %", "▼3 pts", "—" with nothing to compare; title "Change vs the previous period"; never red | `span[title]` | `d-390` | `d-1440` | `d-1440-dark` | pass: opened |
| 19 | Sources card: a pill per source (radius 999, 6 / 12, 13 / 600, a `line` border), a check and "Name · N jobs"; the failed one on `danger-soft` with `danger` ink, a cross and "· failed"; the header line "date, time UTC · N of M ran fine · K failed" | `span` pills | `d-390`, `a-390` | `d-1440`, `a-1440` | `a-1440-dark` | pass: opened |
| 20 | Requests card: the total with its chip, "requests", "Error rate" with the rate (18 / 700, `danger` over the limit) and its change in points; the red chip "Above N % limit" when over; the legend squares (10 px, radius 3): API `accent`, MCP `muted`; the bars stack MCP on top of API | `div role=img` | `d-390`, `a-390` | `d-1440`, `a-1440` | `a-1440-dark` | pass: opened |
| 21 | Spend card: a row per AWS and AI, "US$[N] of US$10", a 10 px meter on `panel` (radius 999), the note "Under 80 % of the limit" or, over 80 %, the figure, bar and note in `danger`; the footer "Month to date. Red above 80 % of a limit."; a null AWS figure is "—" with "Not available yet" and no fill | meters | `a-390` | `d-1440`, `a-1440`, `no-aws-1440` | `a-1440-dark` | pass: opened (Q9: the AWS note says AWS and AI together pause the service; the AI note over 80 % reads "Above 80 % of the limit · AI runs stop at US$Y", unit-tested; the 0-ceiling case, "No automatic pause", has no meter: unit test `usage-spend.test.tsx`) |
| 22 | Today cards: Unique visitors ("Not yet counted" and "Counted when the daily summary runs at HH:MM UTC"), Active users, Sign-ups ("Burst threshold: N a day"); on a burst the Sign-ups card has a `danger` border, `danger-soft` fill, the number in `danger` and "Burst: above the N a day threshold" | `.tl-card` x3 | `d-390`, `a-390` | `d-1440`, `a-1440` | `a-1440-dark` | pass: opened again after the review batch; the burst card has the `danger-soft` fill and `danger` border in all four captures; spec "the burst Sign-ups card is filled like the banner" compares the computed fill |
| 23 | Service cards: Jobs open (the level, closed in this range, bars of closed per day), Unknown terms (the share in %, change in points), AI rankings (runs, answered, the three-part vote bar 12 px high, the percent line, bars per day), Reviews and reports (two figures and bars of the two added), Users ("of a N user cap", the meter, Waitlist with its change, bars) | cards | `d-390` | `d-1440` | `a-1440-dark` | pass: opened |
| 24 | Charts: a flex row of bars, gap 10 / 4 / 1 px for 7 / 30 / 90 days, radius 3 3 0 0, a 1px `line` baseline, "N days ago" left and "Today" right 12 px `muted`; heights 140 (requests), 80, 64, 24 px (the sparklines) | bars | `d-390`, `traffic-90-390-dark` | `d-1440`, `ops-90-1440` | `product-90-1440-dark` | pass: opened (real heights, see Allowed differences) |
| 25 | Tables: the page table with a share bar (`panel` track, `accent` fill) and "N %"; the country table with a mono code before the name and "Other (N countries)"; referrers with "Other" and "No referrer (direct)"; Daily views per screen and per tool with a 24 px sparkline column, the total and the change | `table.tu-t` | `t30-390` | `t30-1440` | `product-90-1440-dark` | pass: opened |
| 26 | Funnel: a row per step, the label 170 px (500), the bar 22 px high on `panel` (radius 6) with `accent` (the AI app row `muted`, under a dashed `line` rule), the figure box 150 px right-aligned with the number bold and the share in 13 px `muted` ("N % of sign-ups", "of onboarded", "of saved"); the weekly table under "By week of sign-up" with the count and its share under it | funnel | `product-390` | `p30-1440` | `product-90-1440-dark` | pass: opened |
| 27 | Retention: the share as a pill whose `accent` shade is stronger for a bigger share, "—" for a week not over yet; Week 1, 2, 4 and 8 columns | retention | `product-390` | `p30-1440` | `product-90-1440-dark` | pass: opened |
| 28 | Channel cards: eyebrow "Website" and "AI app (MCP)", active users with its change, the share active again in week 4, a 64 px bar chart, the line "Signed-in users on [site]" and "Users whose AI app called a tool" | channels | `product-390` | `p30-1440` | `product-90-1440-dark` | pass: opened |
| 29 | Source value: columns Source, Open jobs, Saved, Applied, Applied per 100 open, the sorted one marked with an arrow in `ink`, the others with a two-way mark in `muted` | `table` | `product-390` | `p30-1440` | `product-90-1440-dark` | pass: opened |
| 30 | A figure about fewer than k people: a chip with a dashed `line` border, a lock icon and "fewer than k", title "Hidden to protect privacy: fewer than k people"; in a big number it replaces the number and its change is "—"; the legend line (Q10) is under every section that shows one | `FewerThanK` | `product-390` | `ps-1440`, `s-1440` | `p30-1440` | pass: opened (the render draws the chip in its table cells; the big-number and legend uses are Q10 b/c, built from the same chip) |
| 31 | The note on a new service ("No data yet. The service is new, so there is no previous period to compare with: changes show “—” until there is.", dashed `line` border, radius 14, padding 12 / 16) | `role=note` | `e-390` | `e-1440` | `e-1440-dark` | pass: opened |

## Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 32 | Surfaces: page `bg`, cards `surface`, tracks, skeleton blocks and the current menu link `panel`, borders `line`; text `ink` and `muted`, eyebrows `accent-text`; bars and fills `accent`, the MCP side `muted`, the neutral share of the vote `line`; chips `chip` | renderVals | `d-390` | `d-1440` | `d-1440-dark` | pass: opened; every colour is a `colors.css` variable (`npm run check:colors`) |
| 33 | Warnings: the banner (1px `danger` border, `danger-soft` fill, `ink` text, a warning icon), the failed-source pill, the over-80 % spend, the error-rate figure and chip, the burst card use `danger` and `danger-soft`; in dark the same two tokens | `danger`, `dangerSoft` | `a-390` | `a-1440` | `a-1440-dark` | pass: opened again after the review batch (the burst card's fill checked in the four alerts captures) |
| 34 | The banner: "N things need attention" (15 / bold), then the sentence of the warnings in the design's order (failed sources, AWS, AI, server error rate, burst) joined by " · "; no banner when nothing warns | `role=alert` | `a-390` | `a-1440` | `a-1440-dark` | pass: opened (Q11: "Server error rate is N %") |

## States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 35 | `isLoading`: "Loading figures…" (a status line) over skeleton cards in the page's layout (three, two and two cards, blocks on `panel`), `aria-busy`, a 1.4 s pulse that stops under reduced motion | `isLoading` | `loading-390-dark` | `loading-1440` | `loading-390-dark` | pass: opened; spec "the skeleton pulses for 1.4 s, and does not move under reduced motion" |
| 36 | `isError`: a card with a 44 px `danger-soft` circle and the icon, "Couldn’t load the figures", "The request failed (code). Nothing was changed. Try again, and if it keeps failing, check the API logs.", an `accent` "Try again" button | `isError` | `error-390` | `error-1440` | `error-1440-dark` | pass: opened; spec "a failure shows an alert with the error code, and Try again asks once more" |
| 37 | `isEmpty`: the dashed note above the figures, "—" for the changes, "No data yet. Figures start after the first daily summary." in a dashed box in place of each chart (same height as the chart) | `isEmpty`, `noData` | `e-390` | `e-1440` | `e-1440-dark` | pass: opened (totals with nothing collected are "—", not the render's `[N]`: allowed difference) |
| 38 | `showAlerts`: the banner, the failed source, AWS in `danger`, the error rate with "Above N % limit", the burst card | `showAlerts` | `a-390` | `a-1440` | `a-1440-dark` | pass: opened again after the review batch |
| 39 | `hasData`/`noData` per chart; `tabOps`, `tabTraffic`, `tabProduct` one panel each | `sc-if` | `d-390`, `traffic-390`, `product-390` | `d-1440`, `traffic-1440`, `product-1440` | each `-1440-dark` | pass: opened |
| 40 | No AWS figure: "—", "Not available yet", an empty track (no render draws it; built from the meter) | built | `no-aws-390` | `no-aws-1440` | `no-aws-1440-dark` | pass: opened |
| 41 | Every count of people under k (`small`): chips in the Today card, the funnel, the weekly tables, the channels and Source value; no number, share or bar over a hidden cell; the weekly "fewer than k" cells beside a count that is above k stay chips | built | `product-small-390` | `s-1440`, `ps-1440` | `product-small-1440-dark` | pass: opened; unit and spec tests find no `lt` object or "NaN" in the page |
| 42 | `menuOpen` and `acctOpen`, `langOpen`: the shell's menus (the header), not this page | shell | n/a | n/a | n/a | pass: the shell's, checked on `Admin.md` |

## Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 43 | A tab switch shows that tab's panel (`aria-selected`, `aria-controls`) and keeps the range; arrow keys, Home and End move between the tabs | `tabs` | spec | spec | n/a | pass: specs "a tab switch ..." and "the arrow keys, Home and End ..." |
| 44 | A range pick sets `aria-pressed`, asks again and redraws the bars and the "last N days" line | `ranges` | spec | spec | n/a | pass: spec "a range pick marks it pressed, asks again and redraws the bars" |
| 45 | "Try again" after an error asks once more | `isError` | spec | spec | n/a | pass: spec above |
| 46 | Source value: the default is applied per 100 open, high to low; a click on a column sorts it high to low, a second click flips it; a hidden or empty figure is last; `aria-sort` and the button names follow | `table` | spec | spec | n/a | pass: spec "sorts by applied per 100 open first, then by each column" |
| 47 | A hidden figure shows its tooltip (the `title`: "Hidden to protect privacy: fewer than k people") on hover, and is never a number; the chip is not interactive, so it is no keyboard stop, and its meaning is in its visible text and in the legend line (the render's chip is a `title` span too) | chip | spec | spec | n/a | pass: spec "a figure about fewer than k people is a chip with a tooltip, never a number" (three tabs) |
| 48 | Keyboard: the menu links, the range buttons, the tabs (roving tabindex) and the sort buttons are the tab stops; focus is visible on each; the touch targets are 44 px (the sort buttons through an invisible `::after` over the whole header cell) | all | spec | spec | spec | pass: specs "the arrow keys, Home and End ...", "contrast meets AA and touch targets are 44 px" and "the sort buttons are 44 px tall targets" |
| 49 | Contrast: every text meets WCAG AA in light and dark, on every tab, in the default, alerts and small states | all | spec | spec | spec | pass: spec "contrast meets AA ..." (18 cases) |
| 50 | Every chart has a text summary: a `role="img"` with a label and a `sr-only` table of its days and values | charts | spec | spec | n/a | pass: spec "every chart has a text summary" |

## Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 51 | One animation: the skeleton pulse `tu-pulse`, 1.4 s ease-in-out infinite, opacity .55 / 1 / .55; none under `prefers-reduced-motion: reduce`. Nothing else moves (no transitions on the bars or the tabs) | `.tu-skel` | `loading-390-dark` | `loading-1440` | n/a | pass: spec above |

## Allowed differences

Each is a row of `docs/DECISIONS.md` (v1-47, WP02, 2026-12-21).

| # | Difference | Reason | Result |
|---|------------|--------|--------|
| A1 | Placeholder bar and share values are real values scaled to the chart's peak; a day not collected or hidden has no bar and a hidden day gets the one-line legend | placeholder data; Q4 a, Q10 | pass |
| A2 | "Since midnight UTC (HH:MM)" and "UTC" on times, not "Chile time" | the API counts in UTC (`summary_time_utc`) | pass |
| A3 | Extra page groups (Quality, Other), the unknown country folded into "Other (N countries)", the derived "No referrer (direct)" row | the data has them; the render lists six | pass |
| A4 | A 0 change is "0 %" or "0 pts" without an arrow; a change over a hidden figure is "—" | no value to compare; D14 | pass |
| A5 | The range is kept when the tab changes (the Traffic and Product 30-day reference shots are reached by picking 30 days there) | the render has one `range` state | pass |
| A6 | A total with nothing collected is "—", not a number; "Not yet counted" for today's unique visitors while the API has no figure | no invented values | pass |
| A7 | The Traffic error rate is computed from the Operations answer | the Traffic payload has no 5xx counts | pass |
| A8 | MCP tool calls are plain counts (the render's chip on `report_job` is the hidden placeholder) | a call is an event, not a person | pass |
| A9 | The admin menu has six links, 44 px high each, so it is taller than the render's | pages not built; touch rule | pass |
| A10 | The "Signed-in users on [site]" line shows the site's host from the build's address | placeholder `[site]` | pass |
| A11 | The legend "Any figure about fewer than k people is hidden..." repeats under a section that shows a chip; the k comes from the first hidden cell on screen | Q10 | pass |
| A12 | The Overview has a hidden-weekly state (a chip in the Weekly active tile and the legend under the tiles); no render draws it | Q10 | pass |
| A13 | The per-screen and per-tool tables show their whole Change column at 1440 (the sparkline column is at least 72 px, with no gap between the bars of a 90-day range); on a phone a table scrolls inside its card, as the render's `tu-scroll` does | the render clips them at real totals | pass: spec "no Product table clips its Change column at 1440" |
| A14 | The funnel at 0 sign-ups (`product-empty`): every row keeps its empty `panel` track with no fill and its count reads 0, "Signed up" included; the render draws "Signed up" at `width: 100%` and has no empty state for the Product tab, so the built page departs from it (not the dashed "No data yet" box) | maintainer, 2026-12-21 (option A: empty tracks and 0s); see DECISIONS | pass: `product-empty-390`, `product-empty-1440` and their `-dark` shots opened, no filled bar; unit test "draws no filled bar at 0 sign-ups" |

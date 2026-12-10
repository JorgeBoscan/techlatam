# Today: empty and special states

Source: `docs/design/pages/TodayEmpty.dc.html` (read as text, never rendered). Reference: `docs/design/screenshots/{desktop,phone}-{light,dark}/TodayEmpty.png`. Built by WP07. The design page is a gallery: one h1 "Today: empty and special states" over four cards, each with a "State: ..." eyebrow. The built page shows one card at a time inside the Today layout, so the gallery h1 and the eyebrows are not built (A1). Evidence: `web/e2e/design/out/today-empty/<state>-<width>[-dark].png` from `web/e2e/design/rows/today-empty.ts`; interactions in `web/e2e/design/interactions/today-empty.spec.ts`. `np` = noProfile, `nn` = noNew, `ld` = loading. Every image was opened.

## 1. Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| S1 | Header, language and theme buttons (44 px), account button; phone bottom bar and menu; footer | header, `tl-only-p` bar | nn-390 | nn-1440 | nn-1440-dark | closed (WP15): WP02's shell is in the integrated build |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| L1 | Each card: border 1 px, radius 18, padding 24 (16 on phone), surface; content column gap 12, left aligned; buttons row at the bottom (`margin-top: auto; padding-top: 8px`, gap 12, wraps) | `.tl-card` | np-390, nn-390 | np-1440, nn-1440 | np-1440-dark | pass |
| L2 | Card sits in the list column under the tabs (desktop with the filters aside; phone under Filters / Sort) | Today layout | nn-390 | nn-1440 | n/a | pass |
| L3 | Gallery h1 (30/1.1, -0.02em) and the card grid (`flex: 1 1 460px`) | gallery wrapper | n/a | n/a | n/a | open: gallery layout not built (A1) |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| T1 | Card title: display face, 22/1.2, 700, -0.01em | `h2` | np-390 | np-1440 | n/a | closed (WP15): fonts load, v0-10 merged |
| T2 | Body 14/1.6 muted; hint list 14 with 1.7 line height; buttons 15/600 | `p`, `li`, `a` | np-390 | nn-1440 | n/a | closed (WP15): fonts load, v0-10 merged |
| T3 | Eyebrow 12/700, 0.08em, uppercase, accent text | `span` "State: ..." | n/a | n/a | n/a | open: not built (A1) |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| C1 | Primary button: accent fill, on-accent text, radius 12, padding 13/20, 15/600 (built 48 px high) | "Set up profile", "Edit preferences" | np-390, nn-390 | np-1440, nn-1440 | np-1440-dark | pass |
| C2 | Secondary button: surface, 1 px border, same size | "Connect your AI", "See all matches" | np-390, nn-390 | np-1440, nn-1440 | nn-1440-dark | pass |
| C3 | Hint list: three bullets (list-disc) | `li` x3 | nn-390 | nn-1440 | nn-1440-dark | pass (bullets added after the first capture, re-opened) |
| C4 | Loading: three skeleton cards (radius, border, grey bars of differing widths) | `State: loading` | ld-390 | ld-1440 | ld-1440-dark | pass |
| C5 | "Resume" primary button (account paused) | `State: account paused` | n/a | n/a | n/a | open: backend gap (G1) |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| K1 | surface / line / muted / accent / onAccent / ink map to `bg-surface`, `border-border`, `text-muted`, `bg-accent`, `text-on-accent`, `text-text`; the skeleton bars use `panel`; no literals | `{{token}}` | nn-390 | nn-1440 | nn-1440-dark | pass |

## 6. States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| ST1 | No profile yet: "Set up your profile to see jobs", "We rank jobs against your profile. It takes about 3 minutes, or your AI assistant can do it.", Set up profile, Connect your AI | card 1 | n/a | n/a | n/a | not reachable since v0-36 (FR-011: an incomplete account is redirected to onboarding) |
| ST2 | No new matches today: "Nothing new for you today", "We check jobs every day. Meanwhile you could widen your filters:", three hints, Edit preferences, See all matches | card 2 | nn-390 | nn-1440 | nn-1440-dark | pass |
| ST3 | Account paused: "Your account is paused", Resume | card 3 | n/a | n/a | n/a | open: backend gap (G1); not reachable, not built |
| ST4 | Loading: three skeleton cards | card 4 | ld-390 | ld-1440 | ld-1440-dark | pass |

## 7. Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| I1 | Set up profile goes to onboarding | link to Onboarding | np-390 | np-1440 | n/a | pass (test) |
| I2 | Connect your AI goes to Connect | link to ConnectAI | np-390 | np-1440 | n/a | pass (test) |
| I3 | Edit preferences goes to Profile | link to Profile | nn-390 | nn-1440 | n/a | pass (test) |
| I4 | See all matches opens the All matches tab | link to Today | nn-390 | nn-1440 | n/a | pass (test) |
| I5 | Resume resumes the account | button | n/a | n/a | n/a | open: backend gap (G1) |

## 8. Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| M1 | The source declares no animation for the skeleton (static bars) | `State: loading` | ld-390 | ld-1440 | n/a | pass (none built) |

## 9. Allowed differences

| # | Difference | Tied to | Result |
|---|-----------|---------|--------|
| A1 | The gallery h1 and the "State: ..." eyebrows are not built: the page is a design gallery, the built page shows the state in place | gallery vs product | allowed (record in DECISIONS, WP15) |
| A2 | Buttons are 48 px high (design: padding 13 plus a 15 px line gives about 48 to 51); radius 12 as drawn | brief | allowed |
| A3 | The states are reached through the mock's own hooks: admin role (no profile), every job closed (no new), a held 10 ms timer (loading) | evidence only | allowed |

## 10. Backend gaps

| # | Screen / element | Missing | Result |
|---|------------------|---------|--------|
| G1 | Account paused card and Resume | no paused flag on the session, no resume endpoint (`pauseMe` answers 501) | open: backend gap. Maintainer decision (2026-12-04): ship without paused / Resume, nothing faked |

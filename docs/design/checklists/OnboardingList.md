# Onboarding step 3 (your first list)

Source: `docs/design/pages/OnboardingList.dc.html` (read as text, never rendered). Reference: `docs/design/screenshots/{desktop,phone}-{light,dark}/OnboardingList.png`. Built by WP12. Evidence: `web/e2e/design/out/onboarding-list/default-<width>[-dark].png`, driven by `web/e2e/design/rows/onboarding-list.ts`; interactions in `web/e2e/design/interactions/onboarding-list.spec.ts`.

State (images): `default`, the seeded "user" (a profile and preferences), whose ranked list is the stand-in API's jobs; the first three are shown through Today's job card (WP07). The adversarial-title, 300-character-title and user-added jobs the stand-in carries appear here too, which is why the first card has a script-like title and the second a very long one. Each image at 390 and 1440, light and dark. Every image was opened and read against the reference. The design source has only the shell's `<sc-if>` set.

## 1. Shell

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| S1 | Header, account and language menus, phone tab bar and menu sheet, footer | shell blocks | default-390 | default-1440 | default-1440-dark | closed (WP15): WP02's shell is in the integrated build |

## 2. Layout

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| S2 | Current nav item: Profile, not the render's Today (maintainer, 2026-12-09, v0-29; every onboarding step) (`aria-current="page"`, 2 px accent underline in the header, accent tab on a phone) | header `nav` Profile `a`, `nav.tl-only-p` Profile `a` | default-390 | default-1440 | n/a | pass (WP15): `isNavActive` counts `/onboarding` as Today; asserted in `interactions/onboarding-list.spec.ts` and `nav-items.test.ts` |
| L1 | `main` 1200 max, padding 40 / 24 (24 / 16); column 900 max, gap 24 | `tl-main`, first div | default-390 | default-1440 | n/a | pass (measured in the built page by `expectColumnPaddingSwitch`: the page column pads 16 sideways and 24 on top up to 640 px, 24 and 40 from 641 px; mutation: moving the switch to `min-[700px]` fails it) |
| L2 | Progress group "Your first list": "Step 3 of 3" with all three segments in accent on the form path; "Step 2 of 2" with two equal segments on the paste and connect path (v0-36, maintainer) | progress block | default-390 | default-1440 | default-390-dark | pass for 3 of 3; two-step state open (v0-36, WP03) |
| L3 | Job cards: the design's desktop card (radius 18, padding 24, gap 20, wrapping row) with the score ring and the three stacked buttons | `tl-card` list | default-390 | default-1440 | default-1440-dark | pass (cards measure radius 18, padding 24, gap 20 at both widths; WP07's card, used as it is) |
| L4 | "Use it from your AI assistant too" card: text left, button right on desktop; stacked on the phone | assistant card | default-390 | default-1440 | default-390-dark | pass (button level with the text at 1440, below it at 390; card padding 24 / 16, radius 18) |
| L5 | Actions row: Back at the left, Go to Today at the right | last div | default-390 | default-1440 | default-390-dark | pass |
| L6 | No horizontal page scroll with the 300-character title in the list | n/a | default-390 | default-1440 | n/a | pass (`interactions`: no horizontal scroll; the title wraps anywhere) |
| L7 | Two-step state (the account's profile source is `paste` or `mcp`, v0-36): the group reads "Step 2 of 2", two equal segments both in accent (not three), and Back goes to step 1 (with `?method=paste` or `?method=connect`), not to preferences. Same card, spacing and tokens as the three-step state; no horizontal scroll at 390 | built (the design draws only the three-step state) | two-step-390 | two-step-1440 | two-step-390-dark | open (v0-36, WP03) |

## 3. Typography

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| T1 | h1 34 px (30), 700, line height 1.1, -0.02em | `tl-h1` | default-390 | default-1440 | n/a | pass |
| T2 | Lead 15 px, line height 1.6, muted | `<p>` | default-390 | default-1440 | n/a | pass (15 px, 24 px lines) |
| T3 | Assistant card h2: Space Grotesk 700, 18 px, line height 1.2, -0.01em | `<h2>` | default-390 | default-1440 | n/a | pass (18 px, 21.6 px, -0.18 px) |
| T4 | Card typography (title 17 / 600, company 14, why 14, source tag 11 mono) | job card | default-390 | default-1440 | n/a | pass (WP07's card, approved and unchanged) |

## 4. Components

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| C1 | Score ring, confidence line, Open posting / Save / Discard… buttons | job card | default-390 | default-1440 | default-1440-dark | pass (WP07's card; its tap areas of 44 px are measured here again) |
| C2 | The card's pills (work mode, location, salary, seniority) | card source | n/a | n/a | n/a | closed (v0-15): the card's work mode, place, eligibility and salary pills come from `Job`; the render's card has no seniority pill (seniority only appears in the Why line), so none is drawn Location is now served (migration 00013, 2026-12-05); passes. |
| C3 | The source of every job is shown on its card | AGENTS.md guardrail | default-390 | default-1440 | default-1440-dark | pass (each of the three cards carries one source tag: "via Greenhouse · checked 34 d ago", "via Himalayas…", "Added by you, from example.org"; mutation: dropping the tag from the card fails the test) |
| C4 | Back (secondary) and Go to Today (primary): 48 high, radius 12, 15 / 600; Connect your AI (secondary) | link styles | default-390 | default-1440 | default-1440-dark | closed (WP15): the site line height is now `normal`, re-measured by the design suite: 50.5 px measured against 48; radius, font and padding pass |
| C5 | Loading, error and empty cards: a card with the message; the empty one offers Adjust my preferences | built (the design draws none) | n/a | n/a | n/a | pass (unit tests; not an image state) |

## 5. Tokens

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| K1 | Cards `surface` / `line`; muted lead and hint; accent for primary and the ring | tokens | default-390 | default-1440 | default-390-dark, default-1440-dark | pass |

## 6. States

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| ST1 | Default: first three ranked jobs | design | default-390 | default-1440 | default-390-dark | pass |
| ST2 | The "limited ranking" notice (no profile: a line saying the ranking uses preferences only, with a link to step 1) is removed (v0-36): the list step now needs `profile_complete`, so an account without a complete profile never reaches it | removed (v0-36) | n/a | n/a | n/a | open (v0-36, WP03): asserted absent in `interactions` |
| ST3 | Loading, error, empty | built | n/a | n/a | n/a | pass (unit tests) |

## 7. Interactions

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| I1 | Back: on the form path it returns to step 2 with `?edit=1`, so a complete account can edit preferences instead of being sent to Today; on the paste and connect path it returns to step 1 with `?method` (v0-36) | `<a href="OnboardingPrefs…">` and built | n/a | n/a | n/a | open (v0-36, WP03) |
| I2 | Go to Today completes onboarding by landing on Today | `<a href="Today…">` | n/a | n/a | n/a | pass |
| I3 | Connect your AI goes to /connect | link | n/a | n/a | n/a | pass |
| I4 | Job text is text: a script-like title shows as typed and runs nothing | guardrail | default-390 | default-1440 | n/a | pass |

## 8. Motion

| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| M1 | None declared in the source | n/a | n/a | n/a | n/a | pass |

## 9. Allowed differences

| # | Difference | Reason |
|---|------------|--------|
| A1 | The lead says "We found 20 jobs" or "20+ jobs" (when more pages exist): a count of what loaded, not a total | closed (v0-15): the lead reads `total` from the list response; an older payload without one falls back to the loaded count |
| A2 | The jobs are the stand-in's, with their long and adversarial titles | placeholder data |
| A3 | The phone uses the same card as the desktop (the design draws one card layout for this page) | design |
| A4 | Profile, not Today, is the current nav item on every onboarding step (header and tab bar) | maintainer, 2026-12-09 (v0-29): the steps build the profile; the render draws Today |

## 10. Backend gaps

| # | Element | Missing |
|---|---------|---------|
| G1 | "We found [N] jobs you can apply to" | closed (v0-15): `total` in the jobs list response |
| G2 | The card's pills | closed (v0-15): job fields for work mode, location, eligibility and salary (as in the Today checklist) Location is now served (migration 00013, 2026-12-05); passes. |
| G3 | Score ring numbers | the rings show 0 where the design draws 82, 79 and 69: the mock's score scale is 0 to 1 and the contract says 0 to 100. Same gap as `Today.md` G4; closed (WP15): the mock's score scale is fixed (0 to 100); the rings read 11, 22 and so on, not the design's sample 82, 79, 69 (the sample data differs) |

## 11. Evidence notes and accessibility

- Tap areas measured with `elementFromPoint`: Back, Go to Today, Connect your AI (at least 48 high); Open posting, Save and Discard… on the first card (44).
- Label in name: passes (the card's "Discard…" is read as its full name, "Discard <title> at <company>", with punctuation ignored).
- Focus rings on the three buttons; 640 / 641 switch pinned through the card padding and the h1 size.
- Lighthouse accessibility (snapshot, mobile and desktop, light and dark): 1.00; the only audit failure is the old shell's account button.
- closed (WP15): `TagInput` returns focus to the field after a keyboard remove (`useFocusAfterRemove`, journey spec `focus-and-session`). Removing a tag with the keyboard drops focus to the page body; the tag field is WP03's and is not edited here (WCAG 2.4.3).

## v0-15 screenshot pass

Captures in `docs/design/screenshots/v0-15/<screen>/` (390 and 1440 px, light and dark). Onboarding list: `default` shows "We found 44 jobs ..." from `total` and cards with pills: pass.

Location pass (job-location, `docs/design/screenshots/job-location/onboarding-list/`, 390 and 1440, light, retaken after e8a899c, opened and checked): the hybrid card's pill reads "Hybrid · [place]" and the remote card's "Remote · [Country] eligible", at both widths; pass.

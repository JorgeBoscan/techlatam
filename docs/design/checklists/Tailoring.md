# Tailoring: must-match checklist

Written from `docs/design/pages/Tailoring.dc.html` (source only, never rendered). The built page is `/en/tailor?id=<job>`, captured by `cd web && npx playwright test -c e2e/design/design.config.ts -g tailoring` into `web/e2e/design/out/tailoring/<state>-<width>[-dark].png`. References: `docs/design/screenshots/{desktop,phone}-{light,dark}/Tailoring.png` (the render; where it and the source disagree, the source wins). Evidence names below are `<state>-<width>[-dark].png`; `default` is the result.

Data in the render is placeholder (`[N]`, "Company A"); the built page shows the stand-in's invented job and CV, so the words differ and the layout is what is compared.

## 1. Shell
| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 1.1 | Header, footer and tab bar are the app shell, not part of this page | `<header>`, `<footer>`, `tl-only-p` nav | default-390 | default-1440 | default-390-dark | pass (shell checklist) |

## 2. Layout
| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 2.1 | Page column 1200 px max, padding 32 / 24 (24 / 16 at 390), 20 px gap | `main.tl-main`, column `gap: 20px` | default-390 | default-1440 | default-390-dark | pass |
| 2.2 | Order: back link, title row, the two cards, "What changed" card, contact card | lines 44-51 | default-390 | default-1440 | default-390-dark | pass |
| 2.3 | Title row: title and subtitle at the left, three buttons at the right (below the title at 390), `flex-wrap`, `align-items: flex-end` | line 45 | default-390 | default-1440 | default-390-dark | pass |
| 2.4 | Two cards side by side, each `flex: 1 1 420px`, `gap: 16px`, wrapping to one column at 390 | line 46 | default-390 | default-1440 | default-390-dark | pass: the left card (`OriginalCvCard`) shows the response's `original` beside the tailored card; both 568 px wide at 1440 with a 16 px gap, stacked at 390, light and dark (checked 2026-12-18) |
| 2.5 | Contact card: note at the left, link at the right, wrapping | line 51 | default-390 | default-1440 | default-390-dark | pass |

## 3. Typography
| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 3.1 | h1 "Tailor your CV": Space Grotesk 700, 34 px (30 at 390), line 1.1, tracking -0.02em | `h1.tl-h1` | default-390 | default-1440 | default-390-dark | pass |
| 3.2 | Subtitle 14 px / 1.6, muted | `p` under the h1 | default-390 | default-1440 | default-390-dark | pass |
| 3.3 | Back link 14 px, accent text | `a` line 44 | default-390 | default-1440 | default-390-dark | pass |
| 3.4 | Card label: 12 px, 700, uppercase, tracking .08em, accent text | `span` line 46 | default-390 | default-1440 | default-390-dark | pass |
| 3.5 | Role heading 14 px bold; bullets 14 px, line 1.5; summary 14 px / 1.6 | `strong`, `li`, `p` | default-390 | default-1440 | default-390-dark | pass |
| 3.6 | "What changed" and "Still not covered by your CV": Space Grotesk 700, 18 px, line 1.2; list 14 px / 1.6 | `h2` lines 47-49 | default-390 | default-1440 | default-390-dark | pass |

## 4. Components
| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 4.1 | Buttons: Regenerate (secondary), Download DOCX (primary), Download PDF (secondary); radius 8, padding 9/14, 14 / 600, drawn 40 px (built 44, standing rule) | line 45 | default-390 | default-1440 | default-390-dark | pass |
| 4.2 | Cards: radius 18, 1 px line border, surface fill, padding 24 (16 at 390) | `tl-card` | default-390 | default-1440 | default-390-dark | pass |
| 4.3 | "Made by AI" pill: radius 999, padding 4/10, 12 px, accent-soft fill, accent text, 600, at the right of the tailored label | line 46 | default-390 | default-1440 | default-390-dark | pass |
| 4.4 | Changed bullets: accent-soft fill, radius 6, padding 4/8, no bullet marker, pulled left by the list's padding; unchanged bullets keep their marker | line 46 | default-390 | default-1440 | default-390-dark | pass (which bullets are marked comes from `changes[].origin` and `[confirm]`; the stand-in's origins mark all three of the first role's bullets) |
| 4.5 | `[confirm]` stays in the bullet's text; in the list it is bold at the start of its item | lines 46, 48 | default-390 | default-1440 | default-390-dark | pass |
| 4.6 | Uncovered chips: radius 999, padding 4/10, 12 px, chip fill, muted text, 500 | line 49 | default-390 | default-1440 | default-390-dark | pass |
| 4.7 | "What changed" is an ordered list (1., 2., ...) | line 48 `ol` | default-390 | default-1440 | default-390-dark | pass |

## 5. Tokens
| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 5.1 | ink = text, muted, line = border, surface, accent, accentText, accentSoft, chip, onAccent map to `colors.css`; light and dark switch with the theme | `renderVals()` | default-390 | default-1440 | default-390-dark | pass (no color literal outside `colors.css`) |

## 6. States
| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 6.1 | Result | lines 44-51 | default-390 | default-1440 | default-390-dark | pass (see 2.4) |
| 6.2 | Consent needed: the tailoring consent text, an unticked box (ticking records it), the privacy link | built from the AI run's consent card (AIRun.dc.html:45), not drawn | consent-390 | consent-1440 | consent-390-dark | pass: built from the design system, not drawn |
| 6.3 | Used: label, title, the date it comes back, "Back to the job" | built from the AI run's state card (AIRunStates.dc.html:44-49), not drawn | used-390 | used-1440 | used-390-dark | pass: built from the design system, not drawn |
| 6.4 | Budget spent | same pattern, not drawn | budget-390 | budget-1440 | budget-390-dark | pass: built from the design system, not drawn |
| 6.5 | Paused | same pattern, not drawn | paused-390 | paused-1440 | paused-390-dark | pass: built from the design system, not drawn |
| 6.6 | No CV content: says to read a CV first, links to the AI run | same pattern, not drawn | no-cv-390 | no-cv-1440 | no-cv-390-dark | pass: built from the design system, not drawn |
| 6.7 | Loading (a run takes up to 30 s): "Tailoring your CV for this job..." | same pattern, not drawn | loading-390 | loading-1440 | loading-390-dark | pass: built from the design system, not drawn |
| 6.8 | Error with a retry (the tailoring failed or is unavailable); a run that failed was not used | same pattern, not drawn | error-390 | error-1440 | error-390-dark | pass: built from the design system, not drawn |
| 6.9 | The state could not be read: a line and a "Try again" button, as the AI run page does | `AiRunView`, not drawn | state-error-390 | state-error-1440 | state-error-390-dark | pass: built from the design system, not drawn |
| 6.10 | No admin cap: the subtitle drops "N of 3 left" | spec (`limit` absent) | n/a | n/a | n/a | pass (unit test of `tailoringsLeft` and `screenForState`: with no `limit` nothing is ever used up; the header prints the count only when a limit exists) |

## 7. Interactions (`web/e2e/design/interactions/tailoring.spec.ts`)
| # | Item | Source | 390 | 1440 | Dark | Result |
|---|------|--------|-----|------|------|--------|
| 7.1 | The page runs the tailoring once on arrival; Regenerate runs exactly one more | line 45 button; FR-008 | n/a | n/a | n/a | pass (e2e and a unit test with the strict-mode case; the guard was mutation-checked) |
| 7.2 | "← Back to the job" goes to the job | line 44 | n/a | n/a | n/a | pass |
| 7.3 | Download DOCX and Download PDF each save `cv-<company>-<title>.<ext>`, built on the device | line 45 | n/a | n/a | n/a | pass |
| 7.4 | "Edit contact details on this device" goes to the Privacy center | line 51 | n/a | n/a | n/a | pass |
| 7.5 | The consent box starts unticked; nothing runs until it is ticked | not drawn | n/a | n/a | n/a | pass |
| 7.6 | Try again runs the tailoring again, and only then | not drawn | n/a | n/a | n/a | pass |
| 7.7 | The job detail's "Tailor my CV for this job" opens this page for that job | JobDetail.dc.html:47 | n/a | n/a | n/a | pass |
| 7.8 | No contact value reaches the server (`web/e2e/specs/tailor-no-contact.spec.ts`) | FR-010 | n/a | n/a | n/a | pass (mutation-proven) |

## 8. Motion
None in the render. The built page adds none.

## 9. Allowed differences
- Placeholder words in the render (`[N]`, "Company A", "Company X") against the stand-in's invented data.
- The 44 px button height (the render draws 40; standing rule, 2026-12-04).
- The original-content card shows the response's `original`; a changed tailored bullet is one whose text is not among the original bullets of its role (row 2.4).

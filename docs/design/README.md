# Design

The approved design for the website. **Build UI from these files**, not from memory or the PRD text alone. If the design and the PRD disagree, the PRD wins: flag the difference to the maintainer.

| File | What it is |
|---|---|
| [design-system.md](design-system.md) | Voice, color roles, type scale, spacing, components, logo, icons, motion. Read first. |
| [icons.md](icons.md) | The favicon and app icons: the files, where they are linked, why their colors are fixed. |
| [tokens.json](tokens.json) | Every design token for light and dark (colors, type, spacing, radius, shadow). The source for `web/src/styles/colors.css` and the Tailwind theme. |
| [design-system.json](design-system.json) | Token metadata. |
| `pages/*.dc.html` | One file per screen (below). The source of truth. |
| [screenshots/](screenshots/README.md) | Each page's default state at 1440 px and 390 px, light and dark. The visual reference to compare built pages with; when it disagrees with the page source, the source wins. |
| [hero-animation/](hero-animation/README.md) | The landing hero (WebGL globe and the 5-scene demo), runnable on its own, with a still per scene. To port into `web/`, never to ship as is. |
| [pages/landing-reveal-mock.dc.html](pages/landing-reveal-mock.dc.html), [landing-reveal/](landing-reveal/reveal-reference.css) | The landing's reveal on scroll (hero in on load; each later section's heading slides in from the left and its cards rise in, once). The mock is the design source, read as source and never rendered; `landing-reveal/` holds its reference style and script. The end state of every block is still `MainBg.dc.html` / `Main.dc.html`. |

## How to read a page file

Each page is HTML with inline styles, written for a design canvas. Read it for **structure, content, spacing, sizes and states**; don't copy its markup into the app.

- **Colors are tokens**, written as `{{ink}}`, `{{accent}}`, `{{surface}}`…; the light and dark values are in the `renderVals()` method at the bottom of each file and in `tokens.json`. In code they become the semantic variables in `colors.css` (`--color-ink`, `--color-accent`…), never literals (web/AGENTS.md).
- **One file is both phone and desktop.** The `<style>` block (`RESP_CSS`) switches layout at **640 px** (the landing also adapts at 820 and 1000 px): elements with class `tl-only-d` show on desktop only, `tl-only-p` on phones only. Phone screens in the design are these same files rendered at 390 px wide.
- **Interactive bits** (menus, tabs, theme, language, the token dialog's copy state) are driven by the small state object in each file's script: read it to see which states exist.
- `<sc-if>` blocks are alternative states of the same screen (for example the New / Saved / All tabs on Today); `<sc-for>` repeats an item.
- Placeholders like `[N]`, `[date]`, `[min]` are real data in the app.
- The files reference `./support.js` (the canvas runtime). It isn't included and isn't needed to read them.

## Pages

| Page | File | PRD |
|---|---|---|
| Landing | `Main.dc.html` | F9 |
| Countries index | `Countries.dc.html` | F19 |
| Country page (public, aggregates only) | `Country.dc.html` | F19 |
| Country by job type page (public, aggregates only) | `CountryRole.dc.html` | F19 |
| Sources | `Sources.dc.html` | F9, §8 |
| Sign in | `SignIn.dc.html` | F1 |
| Waitlist | `Waitlist.dc.html` | F1 |
| Privacy policy / Terms | `Legal.dc.html` | F9, §10 |
| 404 | `NotFound.dc.html` | F9 |
| Maintenance (paused at the cost ceiling) | `Maintenance.dc.html` | §11 |
| Onboarding 1: profile | `Onboarding.dc.html` | F2 |
| Onboarding 2: preferences | `OnboardingPrefs.dc.html` | F2 |
| Onboarding 3: first list | `OnboardingList.dc.html` | F7 |
| Today (ranked list; New / Saved / All, endless scroll) | `Today.dc.html` | F7, F9 |
| Today: empty and special states | `TodayEmpty.dc.html` | F7 |
| Job detail | `JobDetail.dc.html` | F4, F5, F7, F13 |
| My applications (list / board) | `Applications.dc.html` | U5, F9 |
| Profile and preferences | `Profile.dc.html` | F2, §7 |
| Monthly AI run | `AIRun.dc.html` | F12 |
| Monthly AI run: states | `AIRunStates.dc.html` | F12 |
| CV tailoring | `Tailoring.dc.html` | F22 |
| Connect your AI | `ConnectAI.dc.html` | F8, F9 |
| Settings | `Settings.dc.html` | F1, F9, F10 |
| Privacy center | `Privacy.dc.html` | F21 |
| Add a job (dialog) | `AddJob.dc.html` | F18 |
| Discard reason (dialog) | `DiscardDialog.dc.html` | U6 |
| Report a job (dialog) | `ReportDialog.dc.html` | F14 |
| Create a token (dialog) | `TokenCreate.dc.html` | F1 |
| Token created, shown once (dialog) | `TokenShown.dc.html` | F1 |
| Revoke a token (dialog) | `TokenRevoke.dc.html` | F1 |
| Setup steps (dialog) | `SetupSteps.dc.html` | F9 |
| Admin overview | `Admin.dc.html` | F11 |
| Admin: users and waitlist | `AdminUsers.dc.html` | F11 |
| Admin: companies and sources | `AdminCompanies.dc.html` | F11 |
| Admin: sources (re-run, v1-25: Starting, Running, Dropped, Disabled, failure dialog) | none; built from `Admin.dc.html` + `AdminUsers.dc.html` | F11 |
| Admin: review queue | `AdminReview.dc.html` | F11 |
| Admin: job reports | `AdminReports.dc.html` | F14 |
| Admin: service reviews | `AdminReviews.dc.html` | F12 |
| Admin: audit log | `AdminAudit.dc.html` | F11 |

## Not decided yet
- The Google sign-in button needs Google's official "G" asset; the design leaves it out on purpose. Where it goes and why it keeps its colors: `web/AGENTS.md` ("Third-party logos").
- The empty states for a user who skipped onboarding step 1, and a "paused" banner on Settings and the Privacy center.

The live, editable versions are Claude artifacts owned by the maintainer (design and wireframes); these files are a snapshot taken on 2026-11-29. When the design changes, export it again into this folder in the same PR.

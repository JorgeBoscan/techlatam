# Landing, below the hero

Source: `docs/design/pages/Main.dc.html`, from the sources strip (`<section aria-label="Where jobs come from">`) to the final CTA band. The hero (`section` with `.tl-herogrid`) is checked in `LandingHero.md` by WP04; the header and footer are WP02's. Built route: `/en`. Evidence: `web/e2e/design/out/landing/`. Reference images: `docs/design/screenshots/{desktop,phone}-{light,dark}/Main.png` (row field `reference`); the built default images were compared with them side by side (full page at 1440; the phone image in four crops), light and dark. The source wins where they differ.

Evidence names: `d390` = `default-390.png`, `d1440` = `default-1440.png`, `dDark` = `default-1440-dark.png`, `d390D` = `default-390-dark.png`; `l…` and `n…` = the same for the `live` and `liveNoNumbers` states (v1-67); `f390` / `f1440` / `fDark` / `f390D` = the same four for the `faqOpen` state (first FAQ item open). Interaction items name the test in `web/e2e/design/interactions/landing.spec.ts` that exercises them, at both widths; `mut` means a mutation that breaks the item was run and the named test failed.

Measured on the built page at the head of WP05 (`MEASURE` figures are CSS px from `getBoundingClientRect`). Typography items say `closed (WP15): fonts load, v0-10 merged` where the face (Space Grotesk, Inter, JetBrains Mono) is not yet self-hosted: the built page uses the fallback faces until v0-10 merges, and WP15 re-checks them. Sizes are not compensated.

## Shell

The header (including its anchor links) and the footer are not rebuilt in this lane: WP02's code reaches it at consolidate.

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Header and footer around the sections | `<header>`, `<footer>` | d390 | d1440 | dDark | closed (WP15): WP02's shell is in the integrated build |
| 2 | Header anchor links `#how`, `#countries`, `#ai`, `#faq` scroll to their sections (test clicks the link in whichever shell is built) | header `nav` | n/a | n/a | n/a | pass for the old shell (test below); closed (WP15): re-run on the integrated build |

## Layout

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 3 | Section order: sources strip, How it works, Connect your AI, Why techlatam, Countries, FAQ, final CTA | the `<section>` sequence | d390 | d1440 | dDark | pass |
| 4 | Backgrounds: strip `panel` with `line` top and bottom borders; How `bg`; Connect your AI `inverse` with dots; Why `bg`; Countries `panel` with a `line` top border; FAQ `bg`; CTA band `bg` around an `accent` card | each `<section style="background …">` | d390 | d1440 | dDark | pass |
| 5 | Section inner: max 1200 **content-box** plus 24 px each side, centred (so x=120…1320 at 1440, 24…366 at 390). Measured: How inner x=96 w=1248 (content 120…1320); at 390 the content is 24…366 | `max-width:1200px; margin:0 auto; padding:88px 24px`, no `box-sizing` | d390 | d1440 | dDark | pass (`box-content` on every section inner) |
| 6 | Vertical padding 88 px, 56 px at 820 px and below (`.tl-sec`); the final CTA wrapper has `0 24px 88px` at every width. Measured: `#how` padding-top 88 at 1440, 56 at 390; CTA wrapper bottom 88 at both | `.tl-sec`, `@media (max-width:820px)` | d390 | d1440 | dDark | pass (breakpoint is `min-[821px]`, not Tailwind's 820) |
| 7 | Gaps between a section's heading block and its content: How 40, Why 36, Countries 28, FAQ 20; heading block gap 12 (eyebrow to h2), max 640 | section inner `gap`, heading block | d390 | d1440 | dDark | pass |
| 8 | No horizontal page scroll. Measured `scrollWidth` 390 at 390, 1440 at 1440 | NFR | d390 | d1440 | n/a | pass |

## Typography

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 9 | Section h2: Space Grotesk 700, `clamp(30px,6.5vw,42px)` (`.tl-h2` wins over the inline 42 and 38 px, also on the CTA band), line-height 1.1, letter-spacing -0.02em, colour inherited (ink; `inverseInk` on the dark band). Measured 42 at 1440, 30 at 390 | `.tl-h2`, inline h2 styles | d390 | d1440 | dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 10 | Eyebrows ("How it works", "For your AI assistant", "Why techlatam"): 13 / 700, caps, +0.08em, `accentText` (`accentOnInverse` on the dark band) | eyebrow `span` | d390 | d1440 | dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 11 | Card h3: Space Grotesk 20, bold (user-agent default, the source sets no weight), line-height normal, margin 0 | `h3` | d390 | d1440 | dDark | pass; closed (WP15): fonts load, v0-10 merged (found by the side-by-side: Tailwind's reset had made them regular) |
| 12 | Card body 15 / 1.6 `muted`; step numbers "01"–"03" Space Grotesk 28 / 700, line-height 1, `accentText` | `p`, number `span` | d390 | d1440 | dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 13 | Strip text 14, `muted`; "Sources we use:" 600 `ink`; link 600 `accentText` | strip `div` | d390 | d1440 | dDark | pass |
| 14 | Dark band: lead 17 / 1.6 `inverseMuted`; chat text 14 / 1.55; mono lines (source, command) JetBrains Mono 12 `inverseMuted` | `#ai` | d390 | d1440 | dDark | pass; closed (WP15): fonts load, v0-10 merged (mono) |
| 15 | FAQ summary 17 / 600, line-height normal; answer 15 / 1.6 `muted`, 10 px above | `summary`, `p` | d390 | d1440 | dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 16 | Final CTA: p 17 / 1.5 at 0.9 opacity; button 16 / 700 | CTA band | d390 | d1440 | dDark | pass |

## Components

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 17 | How it works: `repeat(auto-fit, minmax(260px,1fr))`, gap 20; card `surface`, 1 px `line`, radius 18, padding 28, gap 14; each card has a `panel` radius-12 padding-14 illustration box with a 240x110 drawing (CV to profile, globe to filter, score ring "82" with 4 bars), then "01"–"03", h3, body. Measured at 1440: 3 cards 386.7 wide at x=120, 449, 778; at 390 one column 342 wide. The drawings are inline SVG with token classes, `aria-hidden` | `#how` grid, the three `svg` | f390 d390 | d1440 | dDark d390D | pass (round 2: Main.dc.html hides the marker with `list-style:none` and `::-webkit-details-marker{display:none}` and draws no replacement, so none is drawn; the build has `list-none` and the webkit marker hidden, the keyboard toggle is the native one (tested), and no triangle shows in the four faqOpen images; faqOpen images regenerated with the scroll back to the top, opened next to default: header only at the top, the only difference is the open answer; see the evidence note below) |
| 18 | Sources strip: flex, wrap, centred, gap 12 / 32, padding 22 / 24: "Sources we use:", Greenhouse, Lever, Ashby, Get on Board, Himalayas, Remote OK, Jobicy, then "How we credit them". Measured strip height 63 at 1440 (22 + 17 + 22 + 2 borders), 121 at 390 (three rows) | strip `div` | d390 | d1440 | dDark | pass; source platform names are allowed |
| 19 | Connect your AI: padding 88 / 24, flex wrap, gap 48, centred. Left column `flex:1 1 420px`, right card `flex:1 1 460px`: widths 533 / 619 at 1440 (the card is content-box, so its basis is 460 + 46 of padding and border); stacked at 390 | `#ai` inner | d390 | d1440 | dDark | pass (found by the side-by-side: the card was 596 wide before `box-content`) |
| 20 | Dark band background: `inverse`, with `inverseLine` dots, 1.2 px on a 22 px grid, drawn in CSS. Measured `background-image` radial-gradient(rgb(46,52,64) 1.2px, transparent 1.3px), size 22 x 22 | `background-image:radial-gradient({{inverseLine}} 1.2px, transparent 1.3px)` | d390 | d1440 | dDark d390D | pass |
| 21 | "Connect your AI" button: `accent`, white text, radius 12, padding 14 / 20, min-height 48 (drawn at 48, so it matches exactly). Measured 161 x 52 (fallback font line-height; the source's line-height is normal and the button is 48 or more) | `a href="ConnectAI.dc.html"` | d390 | d1440 | dDark | pass; closed (WP15): fonts load, v0-10 merged |
| 22 | Chat card: `inversePanel`, 1 px `inverseLine`, radius 18, padding 22, gap 14. Prompt bubble: right, max 80%, `inverseLine`, radius 12, padding 10 / 14. Reply: max 92%, gap 8, lead line, two jobs, mono source line. Mono command with a `inverseLine` top border and 12 px padding-top; the address comes from `NEXT_PUBLIC_MCP_URL` | `#ai` right column | d390 | d1440 | dDark d390D | pass (content: see A1, A2, A6) |
| 23 | Why techlatam: `repeat(auto-fit, minmax(280px,1fr))`, gap 20: four columns of 285 at 1440, one of 342 at 390. Card `surface`, 1 px `line`, radius 18, clipped; panel 192 high (box-sizing border-box), padding 20 / 18, centred, bottom border `line`, with its own pattern in `patternLine`; inner example card `surface`, 1 px `line`, radius 12, padding 14 / 16, centred, gap 10; text block padding 22, gap 8. Measured card height 317 | `[aria-label="Why techlatam"]` grid | d390 | d1440 | dDark d390D | pass |
| 24 | Panel patterns: card 1 dots 16 px grid (1.3 px), card 2 diagonal lines 135° every 14 px, card 3 square grid 22 px offset -1 px, card 4 concentric rings from the bottom right every 18 px | `background-image` of each panel | d390 | d1440 | dDark d390D | pass (all four are CSS gradients on `var(--color-pattern-line)`) |
| 25 | Card 1: struck-through "Remote · US only" pill (`chip` fill, `muted`, with a cross icon) and "Remote · Chile eligible" (`accentSoft`, `accentText`, with a check icon): 13 / 600, padding 6 / 12, gap 8, no wrap | card 1 example | d390 | d1440 | dDark | pass |
| 26 | Card 2: illustrative job card: title 14 / 700, meta 12 `muted`, mono tag "via Greenhouse" (11, dashed `line` border, radius 6, padding 4 / 8, `muted`), and a "View posting" link (12 / 600 `accentText`, 1 px `line` border, radius 8, padding 4 / 10, arrow icon). The tag and the link row wrap and centre | card 2 example | d390 | d1440 | dDark d390D | pass (content: A1, A2; tap area: A3) |
| 27 | Card 3: struck-through "CV.pdf" chip (`panel`, `line` border, radius 8, file icon), arrow, "Profile" pill (`accentSoft`, lock icon), and "Contact details stay on your device" at 12 `muted` | card 3 example | d390 | d1440 | dDark | pass |
| 28 | Card 4: four rows, label 72 px `muted`, bar 8 high on `chip` with `accent` fill radius 4, value 38 px right-aligned 600: Skills 80% 24/30, Seniority 100% 15/15, Salary 100% 10/10, Languages 60% 6/10. The figures are the design's illustrative ones and belong to no job | card 4 example | d390 | d1440 | dDark | pass |
| 29 | Countries (MainBg.dc.html): heading column, gap 12, max-width 640, subtitle 18 / 1.55 `muted`; no "All countries" link; a last "+ [N] more countries →" card, dashed 1 px `line`, transparent, 16 / 600 `accentText`; faint dot map at right 2%, top 6%, height 88%, hidden at 640 px and below. Grid `repeat(auto-fill, minmax(220px,1fr))`, gap 12. Card `surface`, 1 px `line`, radius 12, padding 18, min-height 60, name 16 / 600 `ink`, count 13 `muted` ("[N] jobs →" with a real aggregate). Measured card 230 x 60 at 1440 | `#countries` | d390 | d1440 | dDark d390D | pass (data: A4; the fixture has four published countries, the design shows eight) |
| 30 | FAQ: column max 820 content-box, gap 20; each `<details>` has a 1 px `line` bottom border and padding 18 / 0; summary 17 / 600, pointer, min-height 28, no marker; answer margin 10 / 0 / 0. Measured details 65 high (28 + 36 + 1), 820 wide at x=310 | `#faq` | d390 f390 | d1440 f1440 | dDark fDark | pass (tap area: A3) (round 2: faqOpen images regenerated with the scroll back to the top, opened next to default: header only at the top, the only difference is the open answer; see the evidence note below) |
| 31 | Final CTA: `accent` card, white text, radius 18, padding 56 / 40, flex wrap, gap 24, space-between, clipped; five concentric white rings (r 45–225 around 230,150 of a 300 viewBox) at 0.22 opacity pinned to the right, full height; h2 `.tl-h2`, p; white button with `accentDeep` text, radius 12, padding 15 / 22, min-height 52, 16 / 700. Measured card 1200 x 240 at 1440 | CTA band | d390 | d1440 | dDark | pass |
| 32 | The CTA button is `#FFFFFF` with `accentDeep` text in **both** themes (contrast about 10:1). The first build used `surface` for it, which in the dark theme is `#181E28`: 1.72:1 | `background:#FFFFFF; color:{{accentDeep}}` | d390 | d1440 | dDark d390D | pass (`bg-on-accent`; test below, shown failing at 1.72 with `bg-surface`) |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 33 | Band tokens: `inverse` (`#14161A`, dark `#05070A`), `inversePanel` (`#1D2026`, dark `#10141B`), `inverseLine` (`#2E3440`), `inverseInk` (`#F3F4F6`), `inverseMuted` (`#A7AFBC`), `accentOnInverse` (`#34D399`) = `bg-inverse`, `bg-inverse-panel`, `border-inverse-border` / `bg-inverse-border`, `text-inverse-text`, `text-inverse-muted`, `text-accent-on-inverse`. No colour literal is used (`check:colors`) | `renderVals()` | d390 | d1440 | dDark d390D | pass |
| 34 | `patternLine` (`#E6E2D9`, dark `#202734`) = `--color-pattern-line`; `chip` for the muted pills and bar tracks; `accentSoft` for the positive pills; `radius` 12 / `radiusSm` 8 / `radiusLg` 18 as arbitrary radii | `renderVals()` | d390 | d1440 | dDark | pass |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 35 | The sections have no `<sc-if>` state. The only states are the four native `<details>`, shown as `default` (all closed) and `faqOpen` (first item open: answer visible, 10 px below the question) | `details` | d390 f390 | d1440 f1440 | dDark fDark | pass (round 2: faqOpen images regenerated with the scroll back to the top, opened next to default: header only at the top, the only difference is the open answer; see the evidence note below) |
| 36 | `hint-placeholder-count="8"` country cards | `sc-for list="{{countries}}"` | d390 | d1440 | dDark | pass (up to 8, from the published countries) |
| 36a | `live`: a newer live answer redraws the country cards in place (up to 8, by eligible jobs, a country with no page as a plain card with no link); the end card reads "+ N more countries", with the singular "+ 1 more country" for one; the band, subtitle and map decoration stay as built | `sc-for list="{{countries}}"`, the "+N more" card; the render has no live state | l390 | l1440 | lDark | pass (opened at 390 and 1440, light and dark; `live-lists.spec.ts` and `landing-countries.test.tsx` cover the singular) |
| 36b | `liveNoNumbers`: an answer with no country figures removes the whole countries band (the `panel` section with its heading, cards and map); the sections around it close up with their own padding, no empty gap | the countries `<section>` | n390 | n1440 | nDark | pass (opened at 390 and 1440, light and dark; the shift is 0 and the page keeps no horizontal scroll) |

## Round 2 note: faqOpen evidence

The four faqOpen images were regenerated after the prepare scrolls back to the top (asserted: `window.scrollY` is 0 before capture, shown failing without the scroll-back: 5396 at 390, 2629 at 1440). Opened next to default at 390 and 1440, light and dark: the header is only at the top; the pixels above the first FAQ answer are identical to default (first differing row 3109 at 1440, 5848 at 390); the only difference is the open answer (page 34 px taller at 1440, 58 px at 390).

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 37 | Each FAQ item opens and closes on click; the answer shows and hides; items open independently; Enter and Space on the focused summary toggle | `details` | n/a | n/a | n/a | pass (test "FAQ details", 5 tests, both widths; `mut`: `<details open>` fails the closed-state step and the keyboard test in every item. The Enter / Space steps themselves are native browser behaviour and were only read, not mutated) |
| 38 | The summary shows no disclosure marker | `details summary{list-style:none}` | f390 | f1440 | fDark | pass (`mut`: removing `list-none` fails "no disclosure marker") (round 2: faqOpen images regenerated with the scroll back to the top, opened next to default: header only at the top, the only difference is the open answer; see the evidence note below) |
| 39 | `[id]{scroll-margin-top:84px}`: `#how`, `#ai`, `#countries`, `#faq` land 84 px or more below the top after a jump from the URL and from the header link | `[id]` rule, header anchors | n/a | n/a | n/a | pass (8 tests, both widths; `mut`: `scroll-mt-20` on `#faq` fails both `#faq` tests) |
| 40 | CTAs navigate: "How we credit them" to Sources, "Connect your AI" to Connect, "View posting" to Sign in, the "+N more countries" card to Countries, a country card to that country, "Get started free" to Sign in | the links | n/a | n/a | n/a | pass (`mut`: a wrong Connect href, a job-shaped View posting href, a card without its count each fail their test) |
| 41 | The source defines no hover or focus style for these sections | `<style>` | n/a | n/a | n/a | pass (nothing to build; links keep the browser's focus ring) |
| 42 | Every link and summary below the hero is a 44 px target (see A3) | NFR-003 | n/a | n/a | n/a | pass (`mut`: removing the summary's `min-h-11` fails the test) |
| 43 | Text contrast at least 4.5:1 in both themes on the sign-in link, the final CTA heading, the Connect your AI button, heading and eyebrow, the chat command, "How we credit them", the How it works eyebrow, the "+N more countries" card, a country count, a FAQ question and "View posting" | WCAG 1.4.3 | n/a | n/a | n/a | pass (test "text contrast", both themes and widths; `mut`: `bg-surface` on the sign-in link fails in the dark theme at 1.72) |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 44 | None below the hero (the keyframes belong to the hero stage) | `<style>` | n/a | n/a | n/a | pass |

## Allowed differences

- **A1: illustrative content (FR-012, maintainer decision 2026-12-04).** The chat card's jobs are "Backend role" and "Data role" (the hero's wording) instead of "Senior Backend Engineer" and "Tech Lead"; the companies stay the design's own "Company A" and "Company H"; the scores 82 and 79 and "missing: Kubernetes" stay as designed and belong to no job; the source line reads "retrieved today" where the design has the `[time]` placeholder. The "Every source shown" card shows "Backend role" and "Company A · Remote · LATAM". The source platform name "Greenhouse" stays. In all three locales. The public-page scanners fail when a real title or a data-sample company is put into any of these slots (`landing-sections.test.tsx`).
- **A2: "View posting" goes to Sign in** (maintainer decision 2026-12-04), with the design's look and no job link (F19).
- **A3: tap areas.** Where the design draws a control under 44 px the look is the design's and the box is 44 px, with negative margins giving the space back. Measured: sources "How we credit them" box 44 tall vs 17 drawn (margins -14); "All countries" 44 vs 18 drawn (-14); "View posting" box 44 vs 25 drawn, the bordered 25 px chip is inside it (-10); FAQ summary 44 vs 28 drawn (-8, padding 8, so the text sits where the design puts it and the row is 65 high, as in the design). The strip is 63 high and the card and FAQ rows keep the design's height. Controls drawn at 44 or more match exactly: "Connect your AI" 48 min, "Get started free" 52 min, country cards 60.
- **A4: country cards use real data.** The design's eight names with "[N] jobs →" become the published countries (up to 8, ordered like the countries index) with their aggregate eligible-jobs figure and a link to each country's page (the design links every card to the Country page). The fixture has four published countries, so four cards show at this build; the layout is the design's grid.
- **A5: "Connect your AI" goes to `/{locale}/connect`**, the route the spec's screen table gives for `ConnectAI.dc.html`. The previous link went to `/connect-ai`, which does not exist. Two other pages (the country CTA card and "How it works") link to `/connect-ai` too; they are not in this WP.
- **A6: maintainer decision 2026-12-04: count matches the two listed jobs.** The design source's chat lead says "Three new jobs match your profile" but lists two; the built lead says "Two new jobs match your profile" (es "Dos empleos nuevos coinciden con tu perfil:", pt "Duas vagas novas combinam com o seu perfil:"). A unit test fails when the lead's count word differs from the number of jobs listed, in all three locales (`landing-connect-ai.test.tsx`).
- **A7: out-of-map file.** `web/src/components/public/landing-sections.test.tsx` (new, test only) holds the job-text and source-tag tests for the sections; it sits next to the owned test file because the owned list has no file for tests that span several sections.

## Open

- `closed (WP15): WP02's shell is in the integrated build`: rows 1 and 2 (header anchors are re-checked after consolidate).
- `closed (WP15): fonts load, v0-10 merged`: rows 9–12, 14, 15, 21 (WP15).
- `open: token (WP10)`: none needed.

# techlatam

Tech jobs you can actually take from Latin America. techlatam is a calm, trustworthy job feed: it explains itself, shows its sources and stays out of the way. The design is warm neutral paper with one green accent, generous spacing, borders instead of shadows, and Space Grotesk headings over Inter text. Every screen works from 360 px phones to desktop, in light and dark.

## Content fundamentals

- **Voice:** plain, direct, honest. Short sentences. Say what happens ("We never store your CV file"), not what we "strive" for.
- **Address the reader as "you".** We say "we" for the service.
- **No hype, no exclamation marks, no emoji.** Numbers are real or a placeholder like `[N]`; never invented.
- **Every job shows its source** with the mono source tag: `via Greenhouse · checked 2 h ago`.
- **Scores are explained:** a ring with the number, then a breakdown and a one-line reason ("Matches 5/6 required skills (missing: Kubernetes)").
- Languages: English, Spanish and Portuguese (Brazilian). Leave room for Spanish and Portuguese strings, which run ~20–30% longer.

## Visual foundations

**Color.** Use the semantic tokens only; in code they live in one file (`web/src/styles/colors.css`), never as literals.
- Grounds: `bg` for the page, `panel` for section bands and card media areas, `surface` for cards, inputs, menus and dialogs.
- Text: `ink` for main text, `muted` for secondary text. Both pass AA on `bg`, `panel` and `surface` in both themes.
- Borders: `line` (1 px). Cards use a border, not a shadow; `shadow-menu` is only for open menus and dialogs.
- Accent: `accent` fills primary buttons, active tabs and score rings, always with white text. Use `accent-text` for accent-colored text on light grounds, and `accent-soft` behind positive pills ("Chile eligible", "Profile").
- States: `danger` / `danger-soft` for destructive actions and errors; `warning` / `warning-soft` for waitlist, limits and paused states. Pair each state color with an icon or a word, never color alone.
- Dark feature band: `inverse`, `inverse-panel`, `inverse-line`, `inverse-ink`, `inverse-muted`, `accent-on-inverse`.
- `pattern-line` draws decorative patterns (dots, diagonals, grid, rings) only around content, never under text.

**Type.** `display` (Space Grotesk, 700) for headings: `hero` 60 px on the landing (38 px on phones), `h1` 40, `h2` 28, `h3` 20. `sans` (Inter) for everything else: `lead` 19, `body` 16, `body-sm` 14, `label` 13/600, `caption` 12. `eyebrow` is 13 px, 700, uppercase, letter-spacing 0.08em, in `accent-text`. `mono` (JetBrains Mono) only for source tags and commands.

**Spacing and shape.** Sections use `space-8` (88 px) vertical padding on desktop and `space-7` (56 px) on phones; page gutters `space-5` (24 px, 16 px on phones). Radii: `radius-sm` 8 px for header controls and inputs, `radius` 12 px for buttons and inner cards, `radius-lg` 18 px for cards, panels and dialogs, `radius-pill` for pills and tags. Touch targets are at least 44 px.

**Layout.** Content max width 1200 px. Desktop shows two columns where it helps (text and visual); phones stack, with the visual first on the landing. Card rows use CSS grid with `auto-fill` so items keep one cell each. The header is sticky.

## Components (in the website code)

- **Buttons:** primary (`accent` fill, white text, `radius`), secondary (`surface` fill, `line` border, `ink` text), quiet text links in `accent-text`. Header buttons use `radius-sm`.
- **Pills:** neutral (`chip` + `muted`), positive (`accent-soft` + `accent-text`), crossed-out for ineligible ("Remote · US only").
- **Job card:** title, company · work mode · location, pills, the reason line, the mono source tag, a score ring (`accent` on `chip`).
- **Score breakdown:** labelled bars (`accent` on `chip`) with `n/max` values.
- **Source tag:** mono, 11–12 px, dashed `line` border.
- **Tabs and segmented controls:** active tab in `ink` fill with `surface` text, or underline in `accent`.
- **Phone tab bar:** Today, Applications, Profile, Connect AI, fixed to the bottom; everything else is in the header's Menu (maintainer, 2026-12-10; the page renders still draw a fifth Menu tab).
- **Dropdowns:** native `select` with `appearance: none`, `surface` fill, `line` border, `radius-sm`, 40 px right padding and a stroke chevron icon. The language menu is a custom menu on desktop (like the account menu) and the native select on phones.
- **Multi-value fields** (titles, languages, domains, exclusions): tag inputs; Enter or a comma adds a value, each tag has its own remove button.
- **Dialogs:** `surface`, `radius-lg`, `shadow-menu` over a scrim; full screen on phones. A dialog that shows a secret once (the new token) has no close button, only "Done, I copied it".
- **Lists that grow** (Today) load more on scroll, with a skeleton card and a "Loading more jobs…" status; no "Load more" button.
- **Scrollbars:** thin, `chip` thumb on a transparent track, darker on hover.

## Logo

A wordmark only, no icon, all lowercase to match the favicon (maintainer, 2026-12-05; the page renders show "techlatam"): "tech" in `ink` and "latam" in `accent-text`, Space Grotesk 700, 22 px in the header. It's live text inside the home link, never an image. The favicon and app icons are a separate mark, "tl" on a dark tile: see [icons.md](icons.md).

## Iconography

Simple stroke icons (24 px grid, 2 px stroke, round caps) drawn in `currentColor`, so they take the text color. No emoji, no filled illustration icons, no logos of job boards unless their terms allow it (Remote OK forbids its logo).

## Motion

Short and functional: 0.35–0.6 s ease-out entrances, the hero demo's 5-second scenes. Everything stops under `prefers-reduced-motion`, and the demo has a pause button.

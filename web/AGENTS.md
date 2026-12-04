# AGENTS.md — website (`web/`)

Rules for the Next.js website. They add to the root [AGENTS.md](../AGENTS.md), which still applies.

## Commands
| Command | What it does |
|---|---|
| `npm ci` | Install from the lockfile |
| `npm run dev` | Local dev server |
| `npm run build` | Static export |
| `npm run fmt` | Applies Prettier formatting |
| `npm run lint` | `eslint . --max-warnings=0`, `stylelint "**/*.css" --max-warnings=0`, `prettier --check .`, `tsc --noEmit`, `npm run check:colors`, `npm run check:locales` |
| `npm test` | Unit tests |
| `npm run test:watch` | Unit tests in watch mode |

## Linting and formatting
- `eslint.config.mjs`: typescript-eslint strict type-checked, Next core-web-vitals, sonarjs, security, sorted imports. Limits: complexity ≤ 10, cognitive ≤ 15, functions ≤ 50 lines (≤ 80 for React components), max depth 4, max params 4, files ≤ 400 lines.
- Prettier (`.prettierrc.json`, 120 columns) and strict `tsconfig.json`.
- `.stylelintrc.json`: `stylelint-config-standard` plus the color rules below.

## Rules
- **The design is binding (mandated).** The renders in `docs/design/pages/*.dc.html` define the design, the responsive layout and the UI behaviour: interactions, states, navigation and animation. Anything new that no render shows (a field, a control such as the admin "Refresh configuration" button) uses the same design system, tokens and component styles, so it looks native to the designs. Backend behaviour comes from the spec, unless it blocks a render's UI or UX (a missing field, an API that can't support a state or interaction): then stop and ask the maintainer, who approves any change to either side. **Build every screen from it** in [`docs/design/`](../docs/design/README.md): read the page file and `design-system.md` before writing a component; `colors.css` takes its values from `docs/design/tokens.json`. Layout, typography (the design's fonts, self-hosted), spacing, cards, header and footer, states and animation all match the page's `.dc.html` at 390 px and 1440 px. If the design and the PRD disagree, follow the PRD and flag it. When a rule here forbids something the design shows (a third-party font, a real job on a public page), keep the look with an allowed equivalent (self-hosted font, illustrative content) and record it in `docs/DECISIONS.md`; never drop it.
- **A UI change is done only with screenshot evidence:** the built page and its rendered `.dc.html`, side by side, at 390 px and 1440 px, for every state the WP touches. Tests that check text or behaviour don't show that a screen matches its design.
- **Responsive is mandatory:** build mobile-first; every page must work from 360 px to desktop width with no horizontal page scroll; on phones use the bottom tab bar and menu, stacked cards instead of wide tables, full-screen dialogs; touch targets ≥ 44 px, except the "Inline" exception WCAG 2.2 Success Criterion 2.5.8 Target Size (Minimum) (Level AA) states in its own words: "The target is in a sentence or its size is otherwise constrained by the line-height of non-target text" (amended 2026-12-02 — the original unconditional wording here was stricter than the standard it derives from; see `docs/DECISIONS.md`); never hide an action behind hover only. Playwright tests run each page at phone and desktop sizes.
- **Static export only:** no server components that need a running server, no API routes; all data comes from the TechLatam API.
- **Types come from the contract:** use the types generated from `/api/openapi.yaml` (`make generate`); never hand-write API types.
- **No third-party scripts, fonts or analytics.** The strict Content Security Policy must keep working.
- **A deploy build needs the three addresses.** With `DEPLOY_BUILD=1`, `npm run build` stops unless `NEXT_PUBLIC_API_BASE_URL`, `NEXT_PUBLIC_SITE_URL` and `NEXT_PUBLIC_MCP_URL` are all set (MCP's ends in `/mcp`). The deploy workflows set `DEPLOY_BUILD=1` and take the three from `scripts/deploy/addresses.sh`; a local build needs none of this.
- **The build moves inline scripts into files.** After `next build`, `npm run move:inline-scripts` moves every executable inline script to `_next/static/inline/<hash>.js`, so the strict Content Security Policy needs no list of script hashes. Do not add an inline script, and do not add a policy exception for one. Non-executable blocks such as JSON-LD stay inline.
- **Job text is untrusted:** render it as text only; never use `dangerouslySetInnerHTML`.
- **Contact details from the CV stay in the browser** (IndexedDB, encrypted) and are never sent to the API; tailored CV files are generated client-side (ARCHITECTURE §14.3–14.4).
- **Public pages show only aggregates** (country pages, F19): never job titles, descriptions or job links.
- **Every UI string goes in the translation files** (en, es, pt; all three complete before merge). Language selection follows ARCHITECTURE §12 (account setting → localStorage → browser → country → English); never ask for location permission, never redirect localized URLs.
- **All colors live in one file: `src/styles/colors.css` (strict, no exceptions).**
  - It's the only file that may contain a color value: hex, named colors, `rgb()`, `hsl()`, `oklch()` or any other color function. Each color is a CSS variable with a semantic name (`--color-bg`, `--color-surface`, `--color-text`, `--color-muted`, `--color-border`, `--color-accent`, `--color-accent-soft`, `--color-accent-text`, `--color-danger`, …), defined once for the light theme (`:root`) and once for dark (`.dark`).
  - Everywhere else, colors come only from those variables: Tailwind utilities mapped to them (`bg-surface`, `text-muted`, `border-border`) or `var(--color-…)` in CSS. Tailwind's default palette is switched off (`@theme { --color-*: initial; }`), so classes like `bg-red-500` don't exist.
  - Never outside `colors.css`: color literals in CSS, Tailwind arbitrary colors (`bg-[#fff]`, `text-[rgb(0_0_0)]`), colors in inline `style` props or in TS/TSX strings, colors inside SVGs (use `currentColor` or a variable), or a new color made by adding opacity to a literal.
  - Need a new color? Add a semantic variable to `colors.css` for both themes, with WCAG AA contrast checked, in the same PR. Don't name variables after the color itself (`--green-600`); name them after their use.
  - Code that needs raw values (Open Graph images generated at build time, the `theme-color` meta tag) imports them from `src/styles/colors.generated.ts`, generated from `colors.css` by `npm run gen:colors` and never edited by hand; CI fails if it's out of date.
  - **Enforced in CI, and these rules can't be disabled, not even with a reason:** Stylelint (`color-no-hex`, `color-named: "never"`, `function-disallowed-list` for every color function) on every CSS file except `colors.css`; an ESLint `no-restricted-syntax` rule that flags color literals in TS/TSX strings and arbitrary Tailwind color classes; and `npm run check:colors`, which scans `src/` and `public/**/*.svg` for color literals outside `colors.css` and fails the build.
- **Brand:** the logo is a wordmark only, no icon: "Tech" in `--color-text` and "Latam" in `--color-accent-text`, in the display font (Space Grotesk, 700). It's live text inside the home link (`aria-label="TechLatam home"`), never an image, so it follows the theme. The favicon and app icons are still to be designed (they need a small mark; the wordmark doesn't fit at 16 px).
- **Third-party logos keep their official colors.** The only one is Google's "G" on the "Continue with Google" button (Google's sign-in branding rules forbid recoloring it). It lives unchanged in `public/third-party/google/`, the one folder `check:colors` skips; nothing else may go there, and the button around it still uses our color variables.
- **Light and dark themes:** both defined in `colors.css`; check both for WCAG AA contrast; the default follows the system (ARCHITECTURE §12).
- **Accessibility:** keyboard navigable, WCAG AA contrast, labelled form controls.

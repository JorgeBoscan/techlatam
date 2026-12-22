# Admin service reviews

Source: `docs/design/pages/AdminReviews.dc.html`, read as source. Built at `/en/admin/reviews` (`web/src/app/[locale]/(app)/admin/reviews/admin-reviews.tsx`, inside the admin frame `admin-frame.tsx`). Evidence: `web/e2e/design/out/admin-reviews/<state>-<width>[-dark].png` (`default`, `empty`). Reference images: `docs/design/screenshots/*/AdminReviews.png`. Interactions: `web/e2e/specs/admin-reviews.spec.ts`. The render's "1 stars" is a typo: the built page says "1 star" (maintainer-approved). The empty state has no render: the same tiles and cards with zero figures and one line.

## Layout

| # | Item | Source | 390 | 1440 | Result |
|---|------|--------|-----|------|--------|
| 1 | Admin menu left (stacked above on a phone): "Service reviews" after "Job reports", the current one on `panel` | `nav aria-label=Admin` | `default-390` | `default-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 2 | H1 "Service reviews", Space Grotesk 700, 32 px (30 on a phone), line 1.1, -0.02em | `h1.tl-h1` | `default-390` | `default-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 3 | Three tiles in one row (12 px gap, wrap), each `flex: 1 1 200px`: eyebrow 12 / 700 uppercase `accent-text` (Average, This month, With comments), value 28 px Space Grotesk "N / 5" and "N%", note 13 px `muted` "N reviews" | `.tl-card` x3 | `default-390` | `default-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes); since v1-42 the eyebrow line is pinned at 15 px (`leading-[15px]`) and the value box at 36 px (`leading-[36px]`) in the shared `Tile` (`admin/admin-card.tsx`); the render leaves both at `normal`, which gives 15 px and 36 px with the served fonts, checked by `interactions/admin-reviews.spec.ts` |
| 4 | Two cards side by side (16 px gap, wrap, top aligned): Distribution `1 1 360px`, Latest comments `1 1 420px`; radius 18, 1px `line`, padding 24 (16 on a phone), H2 18 px | `.tl-card` x2 | `default-390` | `default-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 5 | Distribution rows 5 to 1: label 60 px ("5 stars" ... "1 star"), 12 px track on `panel` radius 4 with an `accent` fill sized by share, count 40 px right-aligned `muted`; 14 px, 12 px gap, 10 px between rows | `div` rows | `default-390` | `default-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 6 | Latest comments: "N stars · date" 13 px `muted`, then the text 14 px / 1.6 `ink`; rows 12 px padding with a 1px bottom border | `ul` | `default-390` | `default-1440` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 7 | Dark: tiles, tracks and borders from the dark tokens | renderVals | `default-390-dark` | `default-1440-dark` | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |

## States and interactions

| # | Item | Source | Result |
|---|------|--------|--------|
| 8 | Empty: zero figures ("0.0 / 5", "0 reviews", "0%"), empty bars, the line "No reviews yet." in the comments card | no render | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 9 | Comment text is plain text, never markup; no author, id or email anywhere on the page | spec FR-005 | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |
| 10 | A user session gets the not-found page; a failure shows an alert with "Try again" | spec FR-006 | pass: screenshots opened; built from the same classes as the source (radius, padding, gaps, sizes) |

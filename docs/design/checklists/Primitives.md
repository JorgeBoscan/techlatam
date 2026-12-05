# Primitives (dialog, inputs, select, tags, switch, tabs, menus)

Sources, read as text only: `docs/design/pages/TokenCreate.dc.html`, `DiscardDialog.dc.html`, `TokenRevoke.dc.html` (dialog shell), `OnboardingPrefs.dc.html` and `Onboarding.dc.html` (inputs, selects, tag input), `Settings.dc.html` (switch, language and theme selects), `Today.dc.html` (pill tabs, language listbox), `Applications.dc.html` (List/Board switch), `TokenShown.dc.html` (assistant tabs), plus `design-system.md` ("Components"). The built code is `web/src/components/ui/`.

There is no gallery route. The primitives are judged on the pages that use them, through the states of `web/e2e/design/rows/primitives.ts`; evidence is in `web/e2e/design/out/primitives/`. Reference image: `docs/design/screenshots/{desktop,phone}-{light,dark}/Settings.png` (the row's `reference`; the dialog is compared with `TokenCreate.png`).

Evidence names (all are `out/primitives/<state>-<width>[-dark].png`): `def` = `default` (Settings: selects), `dlg` = `dialog`, `dlgF` = `dialogFocus`, `tags` = `tags` (Profile: tag inputs, selects, inputs, switches), `sw` = `switchOn`, `inF` = `inputFocus`, `tabs` = `tabs` (Today), `seg` = `segmented` (Applications, desktop only), `menu` = `menuOpen` (account menu, desktop only). Each exists at 390, 1440 and 1440-dark (and 390-dark). Mutation-tested items (a change that breaks the item makes a test fail) say `mut` in the result.

Judged against the built page at the head of WP03 with the fallback fonts. Typography items say `closed (WP15): fonts load, v0-10 merged` where the face (Space Grotesk, Inter) is not yet self-hosted; they are re-checked in WP15 after v0-10 merges. The `Dark` column holds the dark capture at 1440 (or at 390 where the item is phone only).

## Shell

Nothing: the primitives have no header or footer. The shell is WP02.

## Dialog

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 1 | Backdrop is the `scrim`: `rgba(20,22,26,.45)` light, `rgba(0,0,0,.6)` dark | `.tl-dlg-wrap` `background:{{scrim}}`, script `scrim` | n/a | dlg | dlg-dark | closed (WP15): the `scrim` token exists (WP10); light is exact (`inverse` at 45%); dark is `inverse` at 45%, lighter than black at 60%. Maintainer 2026-12-04 (Q3): the `scrim` token comes from the sources in WP10 |
| 2 | Card: `surface` fill, 1 px `line` border, radius 18, menu shadow, padding 28 | `.tl-dlg` `border:1px solid {{line}}; border-radius:18px; box-shadow:0 8px 24px; padding:28px` | n/a | dlg | dlg-dark | pass (mut: radius, border, padding, shadow read from the computed style in `primitives.spec.ts`) |
| 3 | Panel sits 72 px from the top and 24 px from the sides (top-aligned, not centred) | `.tl-dlg-wrap` `padding:72px 24px; align-items:flex-start` | n/a | dlg | dlg-dark | pass (mut: `top` 72) |
| 4 | Max width comes from a prop: 480, 520 or 720. Without the prop the panel keeps the base `sm:max-w-md` and the caller's own width class | `max-width:480px` (Discard), `520px` (TokenCreate), `720px` (TokenShown) | n/a | dlg | n/a | pass (unit tests: three widths, and a caller without `maxWidth` keeps its class; review 1 found the old default overrode callers). Call sites (WP10): Create dialog passes `maxWidth={520}`; TokenShown (create-dialog.tsx) and the setup-steps dialog (tokens-section.tsx) pass `maxWidth={720}` and drop their `sm:max-w-2xl`. Until then they render 448 px at 1440 (measured: the setup-steps dialog, the Create dialog's naming phase and TokenShown). Without `maxWidth` the panel carries `sm:max-w-md` and the caller's `sm:max-w-2xl`, and `sm:max-w-md` comes later in the built CSS, so it wins. Same on the mission base before WP03, so no regression. The WP10 follow-up stays: 520 for Create, 720 for TokenShown and setup-steps |
| 5 | Column of children with a gap of 18 | `.tl-dlg` `display:flex; flex-direction:column; gap:18px` | dlg | dlg | dlg-dark | pass for the primitive (gap 18). open: the Create dialog's help text sits 6 px under the input; the design has the 18 px dialog gap between them (call site, WP10) |
| 6 | Title: Space Grotesk 700, 24 px, letter-spacing -0.01em, `ink` | `h2#dlg-title` | dlg | dlg | dlg-dark | closed (WP15): fonts load, v0-10 merged. Size, weight and tracking pass. The Create dialog's call site sets `text-xl`, which overrides the 24 px (WP10) |
| 7 | Body text: 15 px (14 px on Discard), line height 1.6, `muted` | `p` under the title | dlg | dlg | dlg-dark | pass |
| 8 | Title row: title left, close button right, gap 12, centred | `div` with `justify-content:space-between; align-items:center; gap:12px` | n/a | n/a | n/a | pass (`DialogHeader`, unit test). open: no call site uses it yet, so the built dialogs show no close button (WP10 for Create and Revoke; the discard dialog's owner) |
| 9 | Close button: 44 x 44, radius 10, 1 px `line` border, `surface` fill, 18 px x with stroke 2.2 | `button aria-label="Close"` | n/a | n/a | n/a | pass (`DialogCloseButton`; unit test and `a11y.test.tsx`: 44 px class, focus ring). No evidence image until a call site uses it |
| 10 | Footer: Cancel first, then the primary or danger action, right-aligned, gap 12, wraps | last `div` `display:flex; gap:12px; justify-content:flex-end` | dlg | dlg | dlg-dark | pass (`DialogFooter`; the built Create dialog uses its own row with the same result) |
| 11 | Buttons in the footer: radius 12, 15 / 600, padding 13/20, min height 48, 44 px floor | Cancel and primary `a`/`button` styles | dlg | dlg | dlg-dark | fail: built 44, drawn 48. The Create dialog's footer buttons measure 44; `TokenCreate.dc.html` draws them at `min-height:48px`, and anything drawn at 44 or more must match exactly. Not a primitive: the fix is `app/tokens/button-classes.ts` (WP10) |
| 12 | Phone (640 px and below): full screen, `surface` fill, no radius, border or shadow, padding 16 | `.tl-dlg-wrap{padding:0; background:surface}` `.tl-dlg{border:none; border-radius:0; box-shadow:none; padding:16px; min-height:100vh}` | dlg | n/a | dlg-dark (390) | pass (mut: `inset-0` removed fails the 390 x 844 box test) |
| 13 | Breakpoint is 640 px: 641 px and up is the panel | `@media (max-width:640px)` | dlg | dlg | n/a | pass (`min-[641px]` variants; unit test) |
| 14 | Opens from its trigger; closes with its button, Escape, and a click on the scrim | `closeMenus`, button handlers | dlg | dlg | n/a | pass (mut: Escape blocked, scrim blocked). The scrim click is desktop only: on a phone there is no scrim |
| 15 | Focus is trapped inside; returns to the trigger on close | `role="dialog" aria-modal="true"` | dlg | dlg | n/a | pass. Trap: read only (Radix; a Tab loop test passes, no mutation of Radix). Focus return: mut (`onCloseAutoFocus` blocked fails) |
| 16 | A dialog that shows a secret once has no close button and ignores a scrim click (`dismissible={false}`), still closes on Escape | `TokenShown.dc.html` | n/a | n/a | n/a | pass (existing unit tests; the scrim path is mut) |
| 17 | Name and title are linked: `aria-labelledby` title, `aria-modal` | `role="dialog" aria-labelledby="dlg-title"` | dlg | dlg | n/a | pass (Radix; `dialog.test.tsx` finds it by name) |

## Inputs, textarea, field

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 18 | Text input: radius 10, 1 px `line` border, `surface` fill, `ink` text, padding 11/12, 15 px, min height 46 | `input#ob-city`, `input#tok-name` | tags | tags | tags-dark | closed (WP15): fonts load, v0-10 merged (size and box pass). Radius, border and the 46 px minimum are mut in `primitives.spec.ts` |
| 19 | Label above the control, 13 px / 600, gap 6 | `label` + wrapping `div gap:6px` | tags | tags | tags-dark | pass |
| 20 | Help text: 13 px, `muted` (12 px under tag inputs) | `p` / `span#ob-excl-hint` | tags | tags | tags-dark | pass |
| 21 | Error text: `danger`, announced; the control has `aria-invalid` and a `danger` border | not drawn in any design (FR-015: same tokens) | n/a | n/a | n/a | pass (`a11y.test.tsx`; read for the colour contrast: `danger` on `surface` is 4.5:1 or more in both themes, mut on the contrast function) |
| 22 | Placeholder in `muted` | native placeholder | n/a | n/a | n/a | pass (read only) |
| 23 | Textarea: same look as the input | no design draws one (FR-015) | n/a | n/a | n/a | pass (`CONTROL_CLASSES` shared; mut: removing it fails two tests) |
| 24 | Focus ring on an input: 2 px, offset 2, `accent-text`, only for keyboard focus | the design draws the browser default only | inF | inF | inF-dark | pass (mut: outline 0 fails). AA: `accent-text` keeps 3:1 on `surface`, `bg` and `panel` in both themes (`a11y.test.tsx`, mut) |
| 25 | Number and text inputs sit in a grid of 200 px minimum columns | `grid-template-columns:repeat(auto-fit,minmax(200px,1fr))` | tags | tags | tags-dark | open: layout of the call site (WP12), not the primitive |
| 26 | Checkbox and radio: native, 18 x 18, `accent-color` accent | `input type=checkbox style="width:18px;height:18px"` | n/a | n/a | n/a | closed (WP15): not a primitive (no `ui/` file; screens use native inputs), checked in each screen's own checklist |

## Select

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 27 | Native `select`, `appearance:none`, radius 10, 1 px `line` border, `surface` fill, 44 px high, padding `0 40px 0 12px`, 14 / 500 | `select#ob-country` | def | def | def-dark | pass (mut: right padding; computed style asserts `SELECT`, `none`, 40 px, 44 px) |
| 28 | Chevron: 14 px, stroke 2.4, `muted`, 14 px from the right, centred vertically, ignores the pointer | `svg` after the select | def | def | def-dark | pass (the spec finds the visible svg next to the select) |
| 29 | Select takes the width of its content in a row and the column in a stacked field (`flex:1 1 auto; min-width:0`) | `span display:inline-flex` | def | def | def-dark | open: the primitive has `flex:1 1 auto; min-width:0`, but the Settings call site sets `min-w-[160px]` (settings-view.tsx:58 and :73), so those selects measure 160 px where the design sizes them to their content (about 124 and 104 px). In Profile the Country select fills the column, as designed. Follow-up: WP11 (Settings) and WP12 (Profile) |
| 30 | Focus ring as the input's | browser default in the source | n/a | n/a | n/a | pass (`a11y.test.tsx` mut) |

## Tag input

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 31 | One bordered box holds the tags and the draft input: radius 10, 1 px `line`, `surface`, padding 6/8, gap 6, wraps, min height 46 | `div display:flex; flex-wrap:wrap; gap:6px; padding:6px 8px; min-height:46px` | tags | tags | tags-dark | pass (mut: a one-row box is 46 px, with no tag and with one; it was 48 in review 1). The 44 px draft input uses `-my-[7px]`, so it takes 30 px in the layout: 30 + 12 padding + 2 border = 44, lifted to 46 by the min height |
| 32 | Tag: pill (999), `panel` fill, 1 px `line` border, `ink` text, 13 / 500, padding 3/4/3/10, gap 4 | `span` with `border-radius:999px; background:{{panel}}` | tags | tags | tags-dark | pass (mut: radius). The WP text says `chip`; the source says `panel`, and the source wins |
| 33 | Remove button: the x is 12 px, stroke 2.6, `muted`; the pill around it keeps the drawn 22 px control | `button aria-label="Remove ..."` | tags | tags | tags-dark | pass (icon 12 px asserted; the pill keeps its size through a negative margin) |
| 34 | Remove button is built 44 x 44 (the draw is 22; the box overlaps the pill's padding and the text edge) and the draft input is 44 px high | maintainer: buttons at least 44 px; the repo's touch-target check measures the box | tags | tags | tags-dark | pass (mut: `size-11` and `min-h-11` removed fail; the 44 x 44 box is asserted in the spec). The hit area is a 44 px circle (`rounded-full`), not a 44 x 44 box. Approved known gap (maintainer 2026-12-04): the design's spacing stays, wrapped rows sit 36 px apart, and the overlap leaves about 36 px through the centre of each x at 390 (36.0 to 36.25; 34.75 to 36.0 across the x glyph), and 70 to 73% of the 44 px circle is hit at 390. At 1440 it is 44 to 45 px and 82%. Figures from the reviewer, accepted 2026-12-04; method: elementFromPoint in 0.25 px steps. Maintainer's standing rule (2026-12-04): where the design's spacing is tighter than 44 px, the design's look wins, with an invisible tap area as large as fits. Asserted in `primitives.spec.ts` (down 12 px hits; down 20 px hits only at 1440). See A3 |
| 35 | Draft input is borderless, transparent, 14 px, min width 120, grows (`flex:1 1 140px`) | `input#ob-titles` | tags | tags | tags-dark | pass |
| 36 | Enter or a comma adds a value; Backspace on an empty draft removes the last; each tag has its own remove button; paste splits on commas | `Press Enter after each word...` hint | tags | tags | n/a | pass (existing unit tests, kept; `primitives.spec.ts` adds and removes with the keyboard at both widths) |
| 37 | Hint under the box: 12 px, `muted` | `span#ob-titles-hint` | tags | tags | tags-dark | pass |
| 38 | Focus ring is drawn on the box when the draft input has keyboard focus | browser default in the source | tags | tags | tags-dark | pass (`a11y.test.tsx`, mut: ring colour) |

## Switch and switch row

WP15 verdict (provisional default, see DECISIONS): no built page renders `Switch` (Settings ships without the Email card, maintainer decision 2026-12-04), so there is no `switchOn` screenshot and the page-level switch rows and spec were removed. The primitive stays, pinned by `web/src/components/ui/switch.test.tsx` (40 x 22 track, 44 px hit area, click toggles, state classes). Rows 39 to 42 and 64 below were measured on the earlier host and are kept as that history; the first page that renders a `Switch` must restore the screenshot row.

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 39 | Control is a `switch` role, 40 x 22, does not shrink | `input#dig type=checkbox role=switch style="width:40px;height:22px;flex:none"` | sw | sw | sw-dark | pass (mut: width; 40 x 22 asserted). Maintainer answer 2026-12-04 (Q1): keep the 40 x 22 track and thumb (A6) |
| 40 | Off and on are told apart without colour alone: off has a `muted` border and thumb, on is `accent` with an `on-accent` thumb | not drawn (native) | sw | sw | sw-dark | pass (the `muted` border and `accent` fill keep 3:1 on `surface`, `a11y.test.tsx`) |
| 41 | Toggles with Space and with a click; `aria-checked` follows | native toggle | sw | sw | n/a | pass (mut: `pointer-events: none` fails; Space is exercised by `primitives.spec.ts`) |
| 42 | Touch target is 44 px high (drawn 22): a hit area on the bare switch, and the row label is 44 px | maintainer: controls at least 44 px; Q2 answered: an invisible 44 x 44 tap area is approved | sw | sw | sw-dark | pass (mut: hit-area class; hit tests at 20 px pass and at 26 px fail) |
| 43 | Row: label 15 / 600, description 13 / 1.6 `muted`, gap 4, top-aligned, padding 16 vertical; the whole row toggles | `div ... padding:16px 0; align-items:flex-start` with `label` and `p` | sw | sw | sw-dark | pass. The row's bottom border in the source is the call site's (Settings, WP11) |
| 44 | No transition | none in the source | n/a | n/a | n/a | pass (the transition classes were removed) |

## Tabs (pills)

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 45 | Pills: radius 999, 1 px border, padding 8/16, 14 / 600, gap 8, wrap; label may carry a count `New ([N])` | `div role=tablist` + `button role=tab` | tabs | tabs | tabs-dark | pass (mut: radius) |
| 46 | Active: `ink` fill and border, `bg` text (the WP text says `surface`; the source says `bg`) | `background:{{ink}}; color:{{bg}}` | tabs | tabs | tabs-dark | pass (the contrast of `bg` on `ink` is 4.5:1 or more in both themes) |
| 47 | Inactive: `surface` fill, `line` border, `ink` text | `background:{{surface}}; color:{{ink}}; border:1px solid {{line}}` | tabs | tabs | tabs-dark | pass |
| 48 | Height: drawn min 40, built 44 | maintainer decision | tabs | tabs | tabs-dark | pass: allowed difference A2 (`h >= 44` asserted) |
| 49 | Arrow keys move between tabs and select; `aria-selected` follows; roving tabindex | `role=tablist`, `aria-selected` | tabs | tabs | n/a | pass (mut: vertical orientation fails the spec) |
| 50 | Count text `New ([N])` | `New ([N])` | tabs | tabs | n/a | pass: the primitive shows what the caller passes (the call site is WP07) |

## Segmented control (List / Board) and assistant tabs

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 51 | Group: `panel` fill, 1 px `line` border, radius 12, padding 4, gap 2, inline | `div role=group aria-label=Layout` | n/a | seg | seg-dark | closed (WP15): the primitive has it (`variant="segmented"`, unit test) and the integrated Applications page passes it at 390 and 1440 (screenshots opened) |
| 52 | Segment: radius 8, 14 / 600, padding 0/12, `muted` text; active is `surface` with `ink` text and a 1 px shadow | `button aria-pressed` | n/a | seg | seg-dark | closed (WP15): same as 51 (unit test passes) |
| 53 | Segment height drawn 36, built 44 | maintainer decision | n/a | seg | seg-dark | pass: allowed difference A2 (`min-h-11`, unit test) |
| 54 | Assistant tabs (TokenShown): same group with equal-width segments, gap 4, 13 / 600, padding 6/8, wrap | `div role=tablist ... gap:4px; padding:4px` | n/a | n/a | n/a | closed (WP15): the primitive is `variant="segmentedFill"` (unit test passes) and the token-shown assistant tabs use it |

## Dropdown menu and popover

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 55 | Panel: `surface` fill, 1 px `line` border, radius 14, menu shadow, padding 6 | `div role=listbox style="border-radius:14px; box-shadow:0 8px 24px; padding:6px"` | n/a | menu | menu-dark | pass |
| 56 | Item: min height 44, padding 0/12, radius 10, 15 / 500, `ink` text; highlighted item `chip` | `button role=option style="min-height:44px; border-radius:10px; font-size:15px; font-weight:500"` | n/a | menu | menu-dark | pass. The highlight is not in the source (FR-015) |
| 57 | Selected item shows a check in `accent-text` (16 px, stroke 2.6) at the right | `svg` inside the item | n/a | menu | menu-dark | closed (WP15): the item lays out as a row with `justify-between` and the language menu (WP02) draws the check |
| 58 | Popover: the same panel, 288 px wide | no design draws one (FR-015) | n/a | n/a | n/a | pass (read; no page uses it in the built site) |
| 59 | Item keeps a visible focus ring | browser default | n/a | menu | menu-dark | pass (`a11y.test.tsx`) |

## Tokens

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 60 | Text with no inherited colour (dialog, menu, popover) uses `ink`; controls use `text` | maintainer decision | dlg | dlg | dlg-dark | pass |
| 61 | Only semantic colour utilities; no colour literals | web/AGENTS.md | n/a | n/a | n/a | pass (`npm run check:colors`) |
| 62 | Body and muted text meet 4.5:1 on `surface`, `bg`, `panel` and `chip` in both themes; error text 4.5:1 on `surface` | `design-system.md` | n/a | n/a | n/a | pass (`a11y.test.tsx`, mut on the helper) |

## States

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 63 | Dialog open and the field focused inside it | `Create a token` | dlgF | dlgF | dlgF-dark | pass |
| 64 | Switch on, after a click | Settings | sw | sw | sw-dark | pass |
| 65 | Input focused with the keyboard | Profile | inF | inF | inF-dark | pass |
| 66 | Tags added | Profile | tags | tags | tags-dark | pass |
| 67 | Menu open | account menu | n/a | menu | menu-dark | pass (desktop only: the phone has a drawer, WP02) |

## Interactions

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 68 | Dialog: open, close by its button, Escape and scrim; focus trap; focus return; full screen on phone | see rows 12 to 16 | dlg | dlg | n/a | pass: `interactions/primitives.spec.ts` (7 tests, both widths) |
| 69 | Tag input: add by Enter and comma, remove by keyboard | row 36 | tags | tags | n/a | pass: spec |
| 70 | Tabs: arrow keys switch | row 49 | tabs | tabs | n/a | pass: spec |
| 71 | Switch toggles | row 41 | sw | sw | n/a | pass: spec |

## Motion

| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
| 72 | No transitions or animations in the dialog, inputs, tabs or switch sources | no `transition` or `@keyframes` | n/a | n/a | n/a | pass |

## Allowed differences

| # | Difference | Tied to | Reason |
|---|------------|---------|--------|
| A1 | Source fonts load from Google Fonts | FR-012 | The site self-hosts them (v0-10); the fallback shows until it merges |
| A2 | Buttons drawn under 44 px are built at 44 px: tab pills (40), segments (36). The Create dialog's footer buttons are drawn at 48 and built at 44: not allowed, row 11 | Maintainer decision 2026-12-04 (buttons at least 44 px) | Touch-target size |
| A3 | The tag remove button has a 44 px circular hit area (`rounded-full`; the box is 44 x 44, the hit is the circle) around the design's 22 px control (negative margin). On wrapped rows (36 px apart at 390) the overlap leaves about 36 px through the centre at 390 (36.0 to 36.25; 34.75 to 36.0 across the x glyph): 70 to 73% of the circle is hit at 390, and 44 to 45 px and 82% at 1440 (reviewer's figures, elementFromPoint in 0.25 px steps, accepted 2026-12-04). Approved known gap (maintainer 2026-12-04): the design's spacing stays; standing rule: where the design's spacing is tighter than 44 px, the design's look wins, with an invisible tap area as large as fits. The bare switch (22 high) reaches 44 px through an invisible hit area, and its row (a label, 44 px min) is the measured target | Maintainer answers 2026-12-04: Q2, an invisible 44 x 44 tap area around a visually smaller control is approved, and the visible size follows the design; the wrapped-row overlap is an approved known gap | A 44 px tall pill or switch would change the drawn proportions |
| A4 | The focus ring is a 2 px `accent-text` outline with offset 2 | The source draws the browser default; AA contrast is required in both themes | The default ring is not guaranteed 3:1 on `surface` |
| A5 | Dark scrim is `inverse` at 45% | Maintainer answer 2026-12-04 (Q3): the `scrim` token comes from the sources in WP10 | No `scrim` token yet |
| A6 | The switch is a 40 x 22 track and thumb; the source is a native checkbox with `role=switch` | Maintainer answer 2026-12-04 (Q1): keep the track and thumb | A native checkbox drawn 40 x 22 is a stretched box in Chrome |

## Maintainer answers (2026-12-04)

1. Q1: keep the 40 x 22 track-and-thumb switch (A6).
2. Q2: an invisible 44 x 44 tap area around a visually smaller control is approved; the tap target is at least 44 px and the visible size follows the design (A3).
3. Q3: the `scrim` token comes from the sources, in WP10 (row 1, A5).

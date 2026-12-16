# Must-match checklists

One file per screen, `docs/design/checklists/<Screen>.md`, named like the design file it comes from (`NotFound.dc.html` gives `NotFound.md`). The checklist is the standard a reviewer judges the built page by; it is written from the design **source**, never from a render.

## Reading a `.dc.html` as source

The files in `docs/design/pages/` are read as text and **never opened, rendered or run** (not in a browser, not with the design tool's `support.js`). Everything needed is in the text (see also [../README.md](../README.md)):

- Inline `style="..."` attributes give sizes, spacing, radii, weights and line heights.
- Each `{{token}}` is a colour from the page's script; it maps to a `colors.css` variable (`ink` = text, `muted`, `line` = border, `surface`, `bg`, `accent`, `accentText`, ...). The script lists the light and the dark value of each.
- Breakpoints are in the `<style>` block: 640 px for every page, plus 820 and 1000 px on the landing. `tl-only-d` is desktop only (hidden at 640 px and below), `tl-only-p` is phone only. Rules marked `!important` inside `@media (max-width: 640px)` are the phone layout.
- Each `<sc-if value="{{name}}">` block is a state; the checklist has one States row per name. `<sc-for>` repeats an item.
- The state object in the script (`this.state = {...}`) and the handlers returned by `renderVals()` list the interactions: one Interactions row per action.
- Values such as `[N]` or `hint-placeholder-*` are placeholders for real data, not content to copy.

## Template

Copy this skeleton. Drop a section only if the screen has nothing for it; say so in one line.

1. **Shell:** header variant (desktop, phone), footer, what is and is not shown.
2. **Layout:** one table per breakpoint (390 and 1440): container widths, padding, gaps, alignment.
3. **Typography:** font family, size, weight, line height, letter spacing per text role, at each width.
4. **Components:** cards, buttons, pills, inputs: size, radius, border, padding, colours.
5. **Tokens:** which token each surface, text and border uses, in light and dark.
6. **States:** one row per `<sc-if>` name.
7. **Interactions:** one row per action in the state object (what opens, closes, navigates).
8. **Motion:** transitions and animations the source declares (or "none").
9. **Allowed differences:** each tied to an FR-012 decision or to placeholder data. Anything else that differs is a fail.

## Row format

Every table uses this header:

```
| # | Item | Source (element / inline style) | 390 | 1440 | Dark | Result |
|---|------|---------------------------------|-----|------|------|--------|
```

- `Item` says what must match, in the page's own words.
- `Source` names the element and the inline style or token it comes from, so the reviewer can find it.
- `390`, `1440` and `Dark` hold the image file the item was judged on (`out/<screen>/<state>-<width>.png`), or `n/a` when the item does not apply there.
- `Result` is `pass`, `fail` or `open: <reason>`. A `fail`, an `open`, or an item with no evidence file means CHANGES.

## Evidence

`cd web && npx playwright test -c e2e/design/design.config.ts` drives the built page into every state of the screen's row file and writes `web/e2e/design/out/<screen>/<state>-<width>.png` and `<state>-<width>-dark.png` (390 and 1440, light and dark). Open the images; text and behaviour checks alone do not count. Each row names its reference image (`reference`, a file name present in all four `docs/design/screenshots/{desktop,phone}-{light,dark}/` folders); compare the `default` images with it side by side. A difference is a fail or an allowed difference with its reason; where the reference and the source disagree, the source wins.

## The ask rule

If the source does not settle something, ask through the orchestrator. Never guess a value into a checklist.

Screens built from other screens' pieces, with no render of their own: [AdminSources.md](AdminSources.md) (admin Sources tab: `Admin.dc.html` and `AdminUsers.dc.html`).

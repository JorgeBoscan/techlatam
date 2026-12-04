# Design screenshots

Static captures of every screen in `../pages/`, for visual reference while building the UI. Taken 2026-12-04.

| Folder | Viewport | Theme |
|---|---|---|
| `desktop-light/`, `desktop-dark/` | 1440 px wide (full page) | Light / dark |
| `phone-light/`, `phone-dark/` | 390 px wide, 2x pixels (full page) | Light / dark |

- One PNG per page, named like its source file (`Today.png` ↔ `pages/Today.dc.html`).
- Each shows the page's default state (first tab, menus closed). Other states (tabs, open menus, dialog steps) are in the page source as `<sc-if>` blocks.
- The landing page's animated hero (WebGL) shows blank here; the source and the live design have it.
- Rendered outside the design tool, so fonts and small details can differ slightly. When the screenshot and the page source disagree, **the source wins**.

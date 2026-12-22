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

## Admin Usage (v1-47, delivered 2026-12-20)

Only `desktop-light/AdminUsage.png` shows the default state (Operations tab, 7 days): the delivery has no default-state capture at the other three widths and themes. The other three are the nearest delivered capture, standing in so the design check finds a reference in every folder. Each shows a **different state** (workspace decision, 2026-12-21):

| File | State it really shows | Delivered as |
|---|---|---|
| `desktop-light/AdminUsage.png` | Operations, 7 days (default) | `usage-ops-7d-desktop-light.png` |
| `phone-light/AdminUsage.png` | Operations with warnings | `usage-ops-warnings-phone-light.png` |
| `desktop-dark/AdminUsage.png` | Operations with warnings | `usage-ops-warnings-desktop-dark.png` |
| `phone-dark/AdminUsage.png` | Loading | `usage-loading-phone-dark.png` |

Compare each built state with its own delivered capture, not with these substitutes. Every delivered capture is in `admin-usage/`, under the designer's own names (`usage-<tab or state>[-<range>]-<desktop|phone>-<light|dark>.png`); the phone captures there are 390 px at 1x.

## Country x job type page (v1-52, delivered 2026-12-20)

`CountryRole.png` in the four folders stands in for the page's references, so the design check finds one in every folder. Each shows a **different state** (taken from the delivery, nothing re-rendered):

| File | State it really shows | Delivered as |
|---|---|---|
| `desktop-light/CountryRole.png` | Mexico x Design, salary ranges shown (default) | `country-role-desktop-light.png` |
| `phone-light/CountryRole.png` | Mexico x Design, salary ranges shown, 390 px at 1x | `country-role-phone-light.png` |
| `desktop-dark/CountryRole.png` | Salary ranges hidden ("Not enough salaries yet") | `country-role-salary-hidden-desktop-dark.png` |
| `phone-dark/CountryRole.png` | Salary ranges hidden, 390 px at 1x | `country-role-salary-hidden-phone-dark.png` |

Every delivered capture is in `country-role/`, under the designer's own names. The updated Country page (job type link rows and the "more job types" disclosure) is delivered only at 1280 px, light: `country/country-updated-role-links-desktop-light.png`. `desktop-light/Country.png` and the other three Country references are the earlier design and still show the old "By role family" bars; compare the role card with the delivered capture, and the rest of the page with either.

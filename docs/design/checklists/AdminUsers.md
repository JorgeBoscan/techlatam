# Admin users: what v1-01 adds

Source: `docs/design/pages/AdminUsers.dc.html`, read as source. Built at `/en/admin/users` (`web/src/app/[locale]/(app)/admin/users/`, inside the admin frame). This list covers only what mission v1-01 adds to the render's page: the created-today filter, the "AI granted" marker, the Grant / Revoke AI access actions in the User actions card and their reason dialog. The rest of the page (search, tabs, table, other actions) is checked in [Admin.md](Admin.md). Evidence: `web/e2e/design/out/admin-users-grant/<state>-<width>[-dark].png` (`default`, `filter-on`, `card-grant`, `dialog-grant`, `dialog-revoke`). Reference images: `docs/design/screenshots/*/AdminUsers.png`. Interactions: `web/e2e/design/interactions/admin-users-grant.spec.ts`. None of the additions is drawn by the render, so each is built from the render's own pieces (maintainer-approved 2026-12-10).

## Layout

| # | Item | Source | 390 | 1440 | Result |
|---|------|--------|-----|------|--------|
| 1 | "Created today" is one more tab-style button after the tabs, the same size and look as an unselected tab: `surface` fill, 1px `line` border, radius 8, padding 9/14, 14 px / 600, 44 px high built (the render's 40) | tab buttons, `AdminUsers:45` | `filter-on-390` | `filter-on-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 2 | Selected, it takes the render's selected-tab look (`accent` fill, `on-accent` text) | "All" button, `AdminUsers:45` | `filter-on-390` | `filter-on-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 3 | The filter buttons wrap under the search box on a phone with the render's 8 px gap, no horizontal page scroll | `AdminUsers:45` | `filter-on-390` | `filter-on-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 4 | "AI granted" marker on a row: the status pill's size and shape (radius, padding, 12 px / 600) beside the status, in the accent colours | status pill, `AdminUsers:45` | `default-390` | `default-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 5 | User actions card: "Grant AI access" / "Revoke AI access" are page buttons like the card's other actions (radius 8, padding 9/14, 14 px / 600, 44 px high built) | action buttons, `AdminUsers:46` | `card-grant-390` | `card-grant-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 6 | Dialog: the render's reason dialog frame (radius 12 buttons, 48 px high, 15 px / 600; title Space Grotesk 700), full screen on a phone | reason dialog, `AdminUsers` | `dialog-grant-390` | `dialog-grant-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 7 | Dialog title names the email; a long address breaks after "@" or "." and never mid-word at 390; a translated title without the email exactly once shows as plain text | `grant-dialog.tsx` (`titleWithEmail`) | `dialog-grant-390` | `dialog-grant-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 8 | Note field: label "Note (optional)", hint "Up to 200 characters. Saved in the audit log."; the render's input look (radius 10, 1px `line`, padding 11/12, 15 px) | search input, `AdminUsers:45` | `dialog-grant-390` | `dialog-grant-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 9 | Revoke dialog: same frame, title "Revoke AI access from {email}?", the same note field; confirm button "Revoke" | `AdminUsers` | `dialog-revoke-390` | `dialog-revoke-1440` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |
| 10 | Dark theme: the same pieces with the dark values of the tokens, text contrast AA | `renderVals()` | `*-390-dark` | `*-1440-dark` | pass: screenshots opened (390 and 1440, light and dark where listed), built from the render's own classes |

## States and interactions

| # | Item | Source | Result |
|---|------|--------|--------|
| 11 | Created today toggles the table to the accounts created today (UTC) and back | `admin-users-grant.spec.ts` | pass: exercised in the design run, 4 tests on both viewports |
| 12 | Grant AI access opens the dialog; Cancel closes it and grants nothing | `admin-users-grant.spec.ts` | pass: exercised in the design run, 4 tests on both viewports |
| 13 | Grant with a note confirms with the confirmation line "{email} can now run the AI ranking." | `admin-users-grant.spec.ts` | pass: exercised in the design run, 4 tests on both viewports |
| 14 | Revoke AI access asks first and names the email; its note field and Revoke confirm are the grant dialog's | `admin-users-grant.spec.ts` | pass: exercised in the design run, 4 tests on both viewports |

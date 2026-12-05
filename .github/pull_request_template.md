## What changed
<!-- One concern per PR. Link the spec or work package (e.g. kitty-specs/…/WP03). -->

## How it was tested
<!-- Tests added or changed; commands run. -->
- [ ] `make fmt`, `make lint` and `make test` pass locally
- [ ] UI changes match their page in `docs/design/pages/` on phone and desktop (or: no UI changes)

## Checks
- [ ] No product guardrail broken (AGENTS.md): sources on every job, no stored CV or contact data, no fetching a source's terms or robots.txt forbid, no auto-apply, AI only in F12/F22, no paid resource added
- [ ] No secrets, no colors outside `colors.css`, every new UI string in en, es and pt
- [ ] Migrations are backward compatible (or: no migrations)
- [ ] Docs updated if product or design changed (PRD, ARCHITECTURE, `docs/design/`)

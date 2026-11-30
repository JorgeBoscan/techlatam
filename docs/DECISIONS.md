# TechLatam — Decision log

Non-obvious decisions, newest last. Add a row for every new one (see `AGENTS.md`).

| Date | Decision | Reason |
|---|---|---|
| 2026-11-27 | Source policy as in PRD §8; terms reviewed that day | Use only sources whose terms allow it |
| 2026-11-27 | MCP-first; no server-side AI except F12 | Keep cost near zero; the user's own AI does the reasoning |
| 2026-11-27 | Deterministic parsing, eligibility and ranking | Explainable, testable, no AI cost |
| 2026-11-27 | Neon (Postgres, free plan) instead of RDS | RDS would cost ~US$12–15/month on its own |
| 2026-11-27 | Local first; AWS deployed last via Terraform | US$0 while building; AWS isolated behind interfaces |
| 2026-11-27 | Public code, private curated data | Showcase the engine without giving away the data |
| 2026-11-27 | Domain `techlatam.dev` at Porkbun | Cheapest renewal; DNS on Route 53 |
| 2026-11-27 | Spec Kitty 4.x (release candidate, pinned exact version) for spec-driven, parallel work | Worktrees, work-package lanes and review gates built in; upgrades done deliberately between features |
| 2026-11-28 | Public country pages with aggregate numbers only, rebuilt daily (F19) | Search traffic without republishing the sources' listings |
| 2026-11-28 | OpenAPI + JSON Schema as source of truth; generated Go and TS types | One contract for API, MCP, web and tests |
| 2026-11-28 | Backward-compatible migrations, run before code deploys | Zero-downtime deploys on Lambda; safe rollbacks |
| 2026-11-28 | `dev` and `prod` in one AWS account, separate state and prefixes; Neon branches | Isolation without a second account's overhead |
| 2026-11-28 | Standard `AGENTS.md` per repo (project rules first, shared conventions section copied between repos); decision log in `docs/DECISIONS.md` | Follows the AGENTS.md convention, so every coding tool finds the project rules in one file |
| 2026-11-28 | Two roles (user, admin) via a Cognito group; admin only through MFA web sessions, never personal tokens; admin actions audited | Least privilege; MCP clients can't escalate |
| 2026-11-28 | 1–5 star service review after the AI ranking, private to admins | Feedback at a moment of value, without public testimonials |
| 2026-11-28 | Website CV upload inside the monthly AI run: structured output (profile + CV content without personal fields + contact block), scrubber, CV discarded | Site users need CV-based ranking without the service storing CVs or contact details |
| 2026-11-28 | Contact details kept only in the user's browser; tailored CV files generated client-side | The finished CV with contact details never exists on the server |
| 2026-11-28 | Separate consents per purpose; CV statistics opt-in with groups of at least 20 | Valid consent under Ley 19.628/21.719; no one can be singled out |
| 2026-11-28 | Privacy center: every data right self-service; export and delete in v0 | No manual processes; legal deadlines met by design |
| 2026-11-28 | Ley 21.719 in force 2027-10-15 (Ley 21.855, published 2026-11-23); Ley 19.628 applies now | Postponed by law; design to 21.719 from day one anyway |
| 2026-11-28 | License FSL-1.1-ALv2 | Blocks competing products while allowing any other use; each version opens up as Apache 2.0 after two years |
| 2026-11-28 | Agent tooling: nested AGENTS.md, docs index, architecture skill, log-reader subagent, gotestsum, RTK hook (no tests/lint); CodeGraph enabled after the v0 release | Smaller context per session without lossy compression; measure before adding a code index |
| 2026-11-28 | English default; automatic language from browser, then country (CloudFront header); explicit choice saved in localStorage or account settings | Right language on first visit without location permission or third-party geolocation; SEO-safe URLs |
| 2026-11-28 | Light and dark themes, following the system by default; override saved like the language | User comfort; same storage rules everywhere |
| 2026-11-28 | Responsive web app is mandatory (360 px to desktop), tested at phone and desktop sizes in CI | Many users will check jobs on their phones |
| 2026-11-28 | English, Spanish and Portuguese (Brazilian) all in v0, including legal pages and country pages; CI fails on missing translation keys | Brazil is the largest tech market in the region; adding a language later means retrofitting every page |
| 2026-11-28 | All website colors live only in `web/src/styles/colors.css` as semantic variables for both themes; color literals anywhere else fail CI (Stylelint, ESLint, `check:colors`), with no way to disable the rule | One place to change the palette; both themes stay consistent and contrast-checked |
| 2026-11-28 | When the cost kill switch pauses the service, account settings, data export and account deletion stay available (allowlisted API routes, low reserved concurrency); the maintenance page keeps a header with only working options | Data rights must never pause, and users should be able to manage or leave their account during an outage |
| 2026-11-29 | AWS region split: `us-east-2` for regional services (Cognito, SSM, Lambda, SES), `us-east-1` only for ACM/CloudFront/Route 53/WAF | The account is on the "Sign up for AWS (new)" path, where an AWS-managed SCP (`UsEast1Partitional`) denies all regional services in `us-east-1`; `us-east-2` is the project's selected region |
| 2026-11-29 | stdlib `net/http`, not chi or echo | `ServeMux` has handled method+path patterns since Go 1.22; one less dependency to audit; an `http.Handler` is what a Lambda adapter wraps later |
| 2026-11-29 | The official `modelcontextprotocol/go-sdk`, pinned at v1.8.0 | The protocol's own publisher; `v1.9.0-pre.1` skipped because a pre-release is not a pin |
| 2026-11-29 | Postgres 17 while Neon defaults new projects to 18 | No code can enforce it: the Neon project and its `dev` branch must be created at 17 explicitly or they silently drift from local and CI |
| 2026-11-29 | The whole v0 HTTP surface declared up front with 501 stubs | Feature missions implement handlers instead of renegotiating paths; the cost is that some provisional bodies will change |
| 2026-11-29 | 501 from one shared helper for every unbuilt route | 501 means "does not support the functionality required"; 404 is indistinguishable from a wrong path and 503 collides with the kill switch |
| 2026-11-29 | Eight migrations grouped by domain cluster | Migrations are immutable after merge, so file granularity is permanent; clusters keep a §15 review tractable |
| 2026-11-29 | All ARCHITECTURE §15 tables in the v0 baseline | Later missions add columns, not tables, keeping expand/contract cheap |
| 2026-11-29 | FR-021 enforced at contract level only, not at runtime | Its own wording is "in the contract … before any handler exists"; a runtime shape check protects nothing and would mislead an auditor |
| 2026-11-29 | Per-locale country slugs on `gazetteer_countries` | §12.2's three localised route shapes need them; the design is a strict superset of one slug, so a single-slug loader sets all three equal |
| 2026-11-29 | The `techlatam_app` role enforcing `admin_audit` insert-only is local and CI only | In production the app may connect as the table owner, for whom the grant is irrelevant; the deployment mission must provision a real non-owner role |
| 2026-11-29 | Curated data loaded from a gitignored `./data` checkout | Private data reaches the working tree but never version control |
| 2026-11-29 | Three website pins corrected after implementation: `typescript` 6.0.3, `eslint` 9.39.5, `eslint-config-next` 15.5.29 | `typescript-eslint` peer-requires `<6.1.0` so 7.0.2 was wrong; Next's 16.x `eslint-config-next` is flat-config-only and crashes `FlatCompat`; a pin must be resolved against the repo's existing peer graph, not the registry's newest |
| 2026-11-29 | Next 16.4.6 rewrites `web/tsconfig.json` on every build | `writeConfigurationDefaults.js` sets `jsx: "react-jsx"` unconditionally; the committed file is Next's own output so a build is a no-op, otherwise the tree is permanently dirty |
| 2026-11-29 | Curated data schemas are not version-suffixed | `schemas/data/**` mirrors the data-file paths 1:1; unlike `profile.v1`/`source.v1` these are not versioned wire contracts |
| 2026-11-29 | The adversarial-evidence pass on dependency decisions was deferred, not performed | A deferral nobody records looks like an oversight later |
| 2026-11-29 | C-013: the backend, website and infrastructure missions start only after this mission (v0-01-local-foundations) merges | One settled base for every follow-on mission to build on; this constrains follow-on missions only, not Spec Kitty's own execution lanes, which this mission used freely and concurrently |
| 2026-11-29 | The v0 route list was derived from PRD §12.1 and approved during planning | The product document names capabilities, not paths; deriving and approving the 16 operations up front makes the contract a transcription of the PRD, not a design task |
| 2026-11-29 | `POST /v1/me/pause` and `GET /v1/admin/users` included in the v0 route list | Pause gives the ARCHITECTURE §16 kill-switch allowlist a real route to name; the one admin route gives "personal tokens never reach admin" something to apply to |
| 2026-11-29 | Postgres 18.7 locally and in CI, superseding the Postgres 17 decision recorded earlier the same day | 18 is Neon's default for new projects and is production-available on RDS (18.7), which removes the manual "create the Neon project at 17 explicitly" step that no repository code could enforce |

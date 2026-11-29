# TechLatam — Project Charter

Hand-authored companion to `.kittify/charter/charter.yaml`, which is the authoritative policy surface. This file explains *why*. Where this charter and `AGENTS.md`, `docs/PRD.md` or `docs/ARCHITECTURE.md` disagree, those documents win and this charter is the enforcement surface.

## What this project is

A free, non-commercial, **MCP-first job feed for people in Latin America**. A Go API and MCP server return ranked, deduplicated listings from allowed public sources; a static Next.js site is the human interface in English, Spanish and Brazilian Portuguese. It is privacy-first by construction: the least data that works, no stored CVs or contact details, every data right self-service.

## The two failures that outrank delivery speed

**A privacy breach** and **a breach of the source rules.** Everything below follows from those being the costliest outcomes — not from a general preference for process.

## Product guardrails — not amendable by an agent

Only the maintainer may change these. An agent that cannot finish a task without breaking one **stops and reports**; there is no exception path.

- **AI only in F12 (monthly AI run) and F22 (CV tailoring)**, both website-only, each checking the per-user limit and global monthly budget first. **MCP tools never call AI.**
- **No payments.** No billing, paid tiers or payment provider code.
- **Never store CV files, raw CV text or contact details** — not in the database, on disk, in S3, logs, traces, error reports or backups. CV files exist only in memory during a request; contact details are returned only to the browser.
- **No protected or sensitive attributes** in ranking, prompts or stored CV content.
- **One consent per purpose**, recorded, never pre-ticked, withdrawable; the service works without the optional ones.
- **Strict CSP, no third-party scripts** — so nothing can read the contact details held in the browser.
- **Only the sources in PRD §8.** Never scraping, LinkedIn or authenticated sites.
- **Never auto-apply.** No ATS application endpoints, no form-filling bots, no CAPTCHA bypass.
- **Always disclose the source** on every job returned anywhere.
- **Added jobs are private** to their owner — never in shared lists, coverage, public metrics or company discovery.
- **Never fetch user-provided URLs.** Outbound HTTP only in source adapters, to configured hosts.
- **Job text is untrusted** — sanitized, length-limited data fields only; never in tool descriptions or prompts.
- **Two roles, checked on the server.** Admin endpoints under `/v1/admin/*` behind the admin middleware; personal access tokens never get admin rights; every admin action writes `admin_audit`.
- **Reviews stay private** to admins. **Public pages show only aggregates.**
- **Never add a paid resource without asking the maintainer**, stating its expected monthly cost.

## How work is done

**Test-driven.** Tests come before the implementation. `make fmt`, `make lint` and `make test` pass before every commit, with zero warnings. 85% statement coverage on `internal/parse`, `internal/geo` and `internal/match` — configurable in CI, never lowered to get a PR through.

**Everything merges through a pull request**, one concern each, from its own worktree. Only one branch at a time changes migrations; only one changes `infra/`. Parallel work packages run through the `orchestrate` skill.

**Contracts first.** Change `/api/openapi.yaml` or `/schemas`, then `make generate`. Generated code is committed and never hand-edited.

**Nothing hardcoded that belongs in configuration or data.** Curated data lives only in data files; tests and local runs use `/data-sample`. No near-duplicate functions with numbered names.

**Local first.** Nothing needs AWS until the AWS deployment mission, and business logic never imports AWS SDKs — only `/internal/platform` adapters do, and CI enforces it.

## Cost

A hard ceiling of **US$10/month**. On reaching it the service pauses and shows a maintenance page — but account settings, data export and account deletion stay available, because **data rights must never pause**.

## Exceptions and amendments

A linter exception needs a reason on the same line. A known false-positive vulnerability is ignored only through the tool's ignore file, with a reason and an expiry date. Anything needing a forbidden thing, a paid resource, or a hard-to-undo decision **stops and asks the maintainer**.

Amendments run through `/spec-kitty.charter` and merge as a pull request, updating `docs/PRD.md` or `docs/ARCHITECTURE.md` when scope or design changes, and recording the date and reason in `docs/DECISIONS.md`.

## Known gap: Go doctrine is not active yet

`charter generate` detected the active language set as **typescript only**, because no `go.mod` exists yet — so Go-scoped doctrine is scope-filtered out. **Re-run `spec-kitty charter generate --from-interview` once `go.mod` lands**, so Go toolguides and conventions activate. Until then the Go rules above are enforced by `AGENTS.md` and CI rather than by doctrine.

No built-in paradigm or directive matched this project's privacy and source constraints, so `selected_paradigms` and `selected_directives` are deliberately empty and the policy is encoded directly in `charter.yaml`'s `governance.enforcement`. That is a doctrine gap, not an absence of policy.

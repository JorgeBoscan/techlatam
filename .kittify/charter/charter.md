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
- **Never fetch user-provided URLs.** Outbound HTTP only in source adapters, to configured source hosts, with ten exceptions, each fixed by configuration and never by a request or a token: (1) **settings refresh**: reading the one configured private data repo from `api.github.com`, read-only, with a token from AWS Parameter Store, following no redirects, with size and time limits; (2) **sign-in**: fetching Cognito's public signing keys from the one configured address; the keys are cached and size-limited, and a fetch failure refuses the request instead of letting it through; (3) **account deletion**: Cognito `AdminUserGlobalSignOut` and `AdminDeleteUser` on the one configured user pool, through `internal/platform/identity`, with the username taken from the verified sign-in token (maintainer-approved 2026-12-05), and an admin ban: `AdminUserGlobalSignOut` only, with the username the service recorded at that user's own sign-in; (4) **aws spend**: AWS Budgets `DescribeBudget`, read-only, on the one configured budget, through `internal/platform/budgets`, with the api role's and the sitestats role's own credentials (each reads the one configured budget; the sitestats widening is maintainer-approved 2026-12-22), never a request value and never a URL (maintainer-approved 2026-12-05); (5) **AI provider**: OpenRouter chat completions at the one configured base URL, through `internal/platform/openrouter`, with the key read from Parameter Store, `provider.zdr=true` and the model's host allowlist, only from the F12 website routes, the F22 tailoring route and the airank function (maintainer-approved 2026-12-10; F22 added 2026-12-18); (6) **ranking start**: async Lambda `Invoke` of the one configured airank function, through `internal/platform/invoke`, with the role's own credentials, payload only the ranking id (maintainer-approved 2026-12-10); (7) **source re-run**: async Lambda `Invoke` of the one configured ingest function, through `internal/platform/ingestrun`, with the role's own credentials, payload only the source name and, for a one-company check, its board id, both validated against the configured source list and the companies table, never a free value or a URL (maintainer-approved 2026-12-16; board id 2026-12-18); (8) **site-log summary**: S3 `ListObjectsV2` and `GetObject` on the one configured site-log bucket, read-only, through `internal/platform/blobstore`, with the sitestats function's role credentials, bucket and prefix fixed by configuration, never a request value or a URL (maintainer-approved 2026-12-16); (9) **exchange rates**: the one configured ECB daily reference file (`FX_SOURCE_URL`), a read-only GET through `internal/fx`, following no redirects, with a 64 KiB size limit and a 10 second time limit, made only by the scheduled daily ingest run and the developer's local `cmd/fx` command, same one configured address, same limits (never an admin re-run, never a request) and never from a request value or a URL (maintainer-approved 2026-12-23); (10) **traces**: X-Ray trace segments, sent as UDP datagrams, send-only, to the X-Ray daemon the Lambda runtime runs beside the function, at the loopback address the runtime itself sets in `AWS_XRAY_DAEMON_ADDRESS` (never a request value or a URL), through `internal/platform/tracing`, only when `TRACING_ENABLED` is on and within the monthly trace cap; a segment carries only fixed names and the allowlisted attributes (method, route pattern, status, tool, source, outcome, sqlc query name), each value checked against a fixed pattern and length and dropped otherwise; never a body, query string, raw path, header, user id, IP address, error text or SQL (maintainer-approved 2026-12-24). An admin-added board id is only ever a path segment on the adapter's fixed configured host (a Greenhouse, Lever, Ashby or Gem id matching the adapter's pattern), never a URL or a host, and no admin action adds a host to the fetch allowlist: an ATS whose company ids are hosts (Teamtailor, Workday) can only be switched off (v1-41).
  The ten exceptions and their wording are synced with AGENTS.md; maintainer acknowledged the sync, 2026-12-23; the tenth (traces) was approved 2026-12-24.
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

## Go doctrine: activated locally, because Spec Kitty ships none

Go **is** in the active language set — `Languages: go, typescript`. That took a
local artifact, not a regeneration, and the history is worth keeping because the
first two explanations were wrong.

An earlier note claimed Go was inactive because no `go.mod` existed, and told
the reader to re-run `spec-kitty charter generate --from-interview` once it
landed. `go.mod` landed with mission v0-01, the regeneration was run, and
nothing changed. The real cause, verified against Spec Kitty 4.0.0rc8: the
built-in detector recognises no Go token at all (`Go`, `Golang` and `golang`
each resolve to nothing), the doctrine-scoped vocabulary was `css, html, java,
javascript, jvm, php, python, twig, typescript`, and no Go toolguide ships.

The fix is `.kittify/charter-packs/toolguides/go-project-conventions.toolguide.yaml`,
a project-layer toolguide declaring `applies_to_languages: [go]`. One such
artifact puts `go` into the doctrine vocabulary, after which this project's
existing interview answer — which already says "Go for the API, MCP server and
ingestion" — resolves. No re-interview was needed. Verified before and after:
`typescript` alone, then `go, typescript`, with nothing else in the context
changing.

**What that buys, and what it does not.** It unlocks scope: any Go-scoped
doctrine, whether shipped upstream later, supplied by an org pack, or written
here, now resolves instead of being silently filtered out. It does **not** inject
that toolguide into agent context — with no paradigms or directives selected,
nothing pulls a toolguide into the rendered charter, so the artifact's own text
is not delivered to agents. That is deliberate: it names `AGENTS.md` and CI as
the authority instead of restating them, so policy keeps exactly one source of
truth. If the two ever disagree, `AGENTS.md` wins and the toolguide is the stale
one.

Go rules therefore remain enforced by `AGENTS.md` and CI rather than by
doctrine, which is a real constraint and not a formality: 131 Go tests,
`golangci-lint` at zero warnings, and the `scripts/ci/boundarycheck` import rule
all run on every pull request without doctrine involvement.

## Known gap: this charter's governance block never reaches agents

`charter context` reports `governance unavailable` with three validation errors:
`enforcement.product_guardrails`, `enforcement.engineering_rules` and
`enforcement.exceptions` are each a mapping where `GovernanceConfig` expects a
string. The block below is therefore parsed, rejected, and dropped with a
diagnostic, so the product guardrails it encodes are **not** delivered through
charter context.

Pre-existing and unrelated to the Go work — confirmed identical before and after
that change. The policy is not lost, because `AGENTS.md` carries the same
guardrails and agents read it directly; what is lost is this charter's claim to
encode them. Fixing it means either flattening those three keys to strings or
correcting the schema upstream, and it is tracked as a follow-up rather than
guessed at here.

No built-in paradigm or directive matched this project's privacy and source constraints, so `selected_paradigms` and `selected_directives` are deliberately empty and the policy is encoded directly in `charter.yaml`'s `governance.enforcement`. That is a doctrine gap, not an absence of policy.

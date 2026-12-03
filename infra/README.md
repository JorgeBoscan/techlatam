# infra/

Terraform for TechLatam's AWS infrastructure. Rules: [AGENTS.md](AGENTS.md).

## What's here

This folder now declares the mission's whole v0 shape: seven modules
(`site`, `api`, `ingest`, `auth`, `cost`, `deploy-identity`, `data`), two
environment roots that call all seven, the hygiene scripts that back
CI's `terraform` job, this folder's own offline-check runner, and the
maintainer-facing documents below.

- `envs/dev/`, `envs/prod/` — one Terraform root module per environment,
  structurally identical so a diff between them shows only intended
  differences (ARCHITECTURE §20.5; checked mechanically by
  `infra/envs/parity-check.sh`). Each has `versions.tf` (Terraform and
  provider pins, S3 backend partial configuration), `main.tf` (provider
  wiring and locals), `variables.tf` / `variables_limits.tf`,
  `outputs.tf`, and (prod only) `zone.tf` for the shared hosted zone.
- `modules/` — the seven reusable modules above, each called by both
  environment roots, each with its own `README.md`, `*.tftest.hcl` and
  `outputs.tf`.
- `scripts/` — `offline-checks.sh` (the whole offline verification suite
  in one command), `check-no-private-values.sh`, `check-no-forbidden-types.sh`
  and their fixtures; `infra/envs/parity-check.sh`.
- `example.tfvars` — fake values only. Real values live in the private
  data repository (`prod.tfvars`) or as GitHub Actions Variables, never
  in this public folder.
- `RUNBOOK.md` — the maintainer's day-6 procedure for turning this
  definition into running infrastructure, in order, with what to verify
  and how to undo each step.
- `COSTS.md` — the expected recurring cost per environment and in total,
  against the US$10 ceiling, naming every resource that is not free.

## What this folder declares

Every module and both environment roots declare real resources — Lambda
functions, an HTTP API, a Cognito user pool, an S3 bucket and CloudFront
distribution, budgets, IAM roles, a Route 53 hosted zone, and more —
listed in full in `COSTS.md`'s inventory. Nothing is applied from this
repository or by an agent (spec C-002); the maintainer applies this
definition by hand, following `RUNBOOK.md`.

## Real values and credentials

Nothing private lives in this folder: no AWS account id, no real domain, no
real alert email, no Neon project id. Real values live in `prod.tfvars` in
the private data repository, or as GitHub Actions Variables consumed by CI
and by the deploy workflows. The S3 state backend's bucket and key are
supplied at `terraform init` time (`-backend-config=...` or a local,
gitignored `backend.hcl`), never hardcoded here (ARCHITECTURE §20.1, §20.3;
`RUNBOOK.md` step 2).

## `terraform apply` is never run by an agent

Agents working in this folder run `terraform fmt`, `terraform validate
-backend=false`, `tflint`, `checkov`, `terraform test` (mocked providers,
no credentials, no state) and the three scripts under `scripts/` —
together, `infra/scripts/offline-checks.sh` runs most of that suite in
one command. `terraform apply` — and `terraform plan` or a real
`terraform init` against an account — needs the maintainer's explicit
request in that session (infra/AGENTS.md); this mission ships the
definition and never runs either (spec C-002, R1).

## Database version: Postgres 18.7, chosen when the Neon project was created

The Neon project and its `production`/`dev` branches already exist
(this mission adopts them by `import`, never creates them —
`infra/modules/data`). `docs/DECISIONS.md`'s 2026-11-29 entries record
the full version history, including the earlier same-day pin this one
superseded: the version actually in force is **Postgres 18.7**, which
is what local Docker Compose and CI both run today and what the
already-created Neon project runs. Nothing in this folder enforces
that pin — the version was chosen once, at project-creation time,
outside Terraform, and `infra/modules/data` adopts whatever the
project already is rather than asserting a version.

# infra/

Terraform for techlatam's AWS infrastructure. Rules: [AGENTS.md](AGENTS.md).

## What's here

This folder now declares the mission's whole v0 shape: eight modules
(`site`, `api`, `ingest`, `auth`, `cost`, `deploy-identity`, `data`, `sitelogs`), two
environment roots that call all eight, the hygiene scripts that back
CI's `terraform` job, this folder's own offline-check runner, and the
maintainer-facing documents below.

- `envs/dev/`, `envs/prod/` — one Terraform root module per environment,
  structurally identical so a diff between them shows only intended
  differences (ARCHITECTURE §20.5; checked mechanically by
  `infra/envs/parity-check.sh`). Each has `versions.tf` (Terraform and
  provider pins, S3 backend partial configuration), `main.tf` (provider
  wiring and locals), `variables.tf` / `variables_limits.tf`,
  `outputs.tf`, and (prod only) `zone.tf` for the shared hosted zone.
- `modules/` — the eight reusable modules above (`sitelogs`: the public site's
  visit counts from a private log bucket and a daily summary Lambda, nothing
  identifying a visitor stored), each called by both
  environment roots, each with its own `README.md`, `*.tftest.hcl` and
  `outputs.tf`.
- `scripts/` — `offline-checks.sh` (the whole offline verification suite
  in one command), `check-no-private-values.sh`, `check-no-forbidden-types.sh`
  and their fixtures; `infra/envs/parity-check.sh`. Also
  `check-no-secret-reads.sh` (fails if a Terraform file reads the value of
  an SSM parameter or a Secrets Manager secret; its own test is
  `check-no-secret-reads_test.sh`) and `run-env-tests.sh` (each
  environment root's `terraform test`). `check-no-secret-reads.sh` is a
  line-by-line scan with two written limits (see the top of the script):
  a read can hide behind a block comment closed earlier on a line that
  starts with `#` or `//`, or behind a comment between the words of a
  block header. It catches an accidental read; one hidden on purpose still
  needs a reviewer. CI's `terraform` job runs all three after both
  environments' `validate`, and runs `terraform init -backend=false` and
  `terraform test` for the `api`, `data` and `site` modules.
- `../scripts/deploy/` — what the deploy workflows run, not Terraform:
  `addresses.sh` (the website's three addresses from the API hostname
  variable), `upload-site.sh` (uploads the site; see `RUNBOOK.md` step 11)
  and `check-services.sh` (the deploy's last step: the API, MCP and the
  website must answer). Their tests use a pretend `aws` and local servers
  only.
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

Each environment has a free Neon project of its own (v1-77): prod's,
with its root branch `production`, and dev's, with its root branch
`dev`. Both already exist (Terraform adopts them by `import`, never
creates them — `infra/modules/data`); dev's is created by hand with the
same version and region as prod's (RUNBOOK, "v1-77"). `docs/DECISIONS.md`'s 2026-11-29 entries record
the full version history, including the earlier same-day pin this one
superseded: the version actually in force is **Postgres 18.7**, which
is what local Docker Compose and CI both run today and what the
already-created Neon project runs. Nothing in this folder enforces
that pin — the version was chosen once, at project-creation time,
outside Terraform, and `infra/modules/data` adopts whatever the
project already is rather than asserting a version.

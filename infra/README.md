# infra/

Terraform for TechLatam's AWS infrastructure. Rules: [AGENTS.md](AGENTS.md).

## What's here

- `envs/dev/`, `envs/prod/` — one Terraform root module per environment,
  structurally identical so a diff between them shows only intended
  differences (ARCHITECTURE §20.5). Each has `versions.tf` (Terraform and
  provider pins, S3 backend partial configuration), `main.tf` (provider
  wiring and locals), `variables.tf`, `outputs.tf`.
- `modules/` — reusable modules called from the environments above. Empty
  except for its own README: no module has a caller yet.
- `example.tfvars` — fake values only. Real values live in the private
  data repository (`prod.tfvars`) or as GitHub environment variables, never
  in this public folder.

## This folder declares no cloud resource yet

Every file here is provider configuration, variables, locals or comments —
there is no resource block (`resource` + a type and a name) anywhere under
`infra/`. That is deliberate: this work package's only job is a Terraform definition that
validates, lints and passes security scanning while creating nothing, so
the infrastructure mission's first commit is an actual resource rather than
days of bootstrap. A pinned provider version is not permission to create
something; the infrastructure mission adds resources (and modules under
`modules/`) deliberately, one at a time.

## Real values and credentials

Nothing private lives in this folder: no AWS account id, no real domain, no
real alert email, no Neon project id. Real values live in `prod.tfvars` in
the private data repository, or as GitHub environment variables consumed by
CI. The S3 state backend's bucket and key are supplied at `terraform init`
time (`-backend-config=...` or a local, gitignored `backend.hcl`), never
hardcoded here (ARCHITECTURE §20.1, §20.3).

## `terraform apply` is never run by an agent

Agents working in this folder run `terraform fmt`, `terraform validate`,
`tflint` and `checkov` only. `terraform apply` — and `terraform plan`
against a real account — needs the maintainer's explicit request in that
session (infra/AGENTS.md).

## Postgres version: pin 17 explicitly when the Neon project is created

Neon supports Postgres 14–19 and **defaults new projects to Postgres 18**.
This project pins Postgres **17** everywhere else (local Docker Compose,
CI) for parity, and RDS/schema compatibility (ARCHITECTURE §2,
`kitty-specs/.../research.md` R2). Because this work package creates no
cloud resource, nothing here enforces that pin.

**When the infrastructure mission creates the Neon project and its `dev`
branch (ARCHITECTURE §20.3, §20.5), it must select Postgres 17 explicitly.**
Accepting Neon's default silently produces a Postgres 18 project that
drifts from local and CI, with no Terraform diff to flag it — the version
is chosen at project-creation time, not something a later `terraform plan`
would show as changed.

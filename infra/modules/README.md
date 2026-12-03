# infra/modules

Reusable Terraform modules, one directory per module, called from
`infra/envs/dev` and `infra/envs/prod` (infra/AGENTS.md). This file states
the convention every module in this directory follows. Where it overlaps
with `infra/AGENTS.md` or the root `AGENTS.md`, those files are
authoritative — this one only adds what is specific to writing a module
here.

## File layout

Every module directory contains exactly these files, nothing else. (The
`infra/scripts/testdata/unreachable-module/modules/orphan/` fixture is the
one exception in this repository: it has no `README.md` because the coverage
rule below is all it exists to exercise — it is a test fixture, not a
template to copy.)

- `main.tf` — the resources. One concern per module (NFR-008): if a module
  starts doing two unrelated things, it is split into two modules, not
  reviewed as one.
- `variables.tf` — every input with a `type` and a `description` (FR-022,
  NFR-007), and a `validation` block wherever a wrong value would otherwise
  fail confusingly at apply time (see `infra/envs/dev/variables.tf` for the
  pattern).
- `outputs.tf` — every output with a `description`. **Never output a
  secret or a connection string** (C-006) — if a caller needs one, it reads
  the same parameter the module read, it does not receive it as an output.
- `README.md` — what the module manages, what it deliberately does not,
  and anything the maintainer must know before applying it.
- `<name>.tftest.hcl` — the module's assertions, using `mock_provider`
  (research.md R2). Required, not optional: a module with no test file
  fails `infra/scripts/offline-checks.sh`, the same as one with no caller.

## Naming

Every resource name begins with the `name_prefix` input (`tl-dev-*`,
`tl-prod-*`). A resource without it is a defect, not a style choice — the
prefix is the only thing separating the two environments inside one AWS
account (spec C-003).

## Tagging

Every taggable resource takes a `tags` map input, carrying at minimum the
environment and the mission that created it.

## Region

Regional resources use the default `aws` provider. Only ACM certificates
for CloudFront, CloudFront itself, Route 53, and WAF use the
`aws.us_east_1` aliased provider that the environment root passes in. This
is not a style preference: an AWS-managed SCP (`UsEast1Partitional`) denies
regional services in `us-east-1` on this account type (spec C-009), so
getting the split wrong fails at apply time with a permissions error that
looks unrelated to the real cause. Do not "simplify" this to one provider.

## Size

One concern per module, and no definition file over 200 lines (NFR-008). A
file past that line count is split into more files or more modules, not
reviewed as one.

## Tests

Each module's `<name>.tftest.hcl` uses `mock_provider` and asserts the
properties its work package's requirements actually name — a restricted
bucket policy, reserved concurrency, a throttle value, a `lifecycle` block
ignoring the right attribute — not merely that the HCL parses. `terraform
validate` already proves syntax; the test file is what proves behaviour
with no credential and no state (research.md R2).

## Coverage

`infra/scripts/offline-checks.sh` fails if a module directory exists that
no environment root references. A module is added together with the
`source = "../../modules/<name>"` block that calls it, not in a separate
commit.

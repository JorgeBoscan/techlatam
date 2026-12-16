# infra/modules/data

Adopts the Neon project and parameters that already exist; never creates
any of them (C-006, C-011).

## What this module adopts

- The one Neon project (`neon_project`), the `production` branch for
  prod or the `dev` branch for dev (`neon_branch`), and that branch's
  primary compute endpoint (`neon_endpoint`), all three by `import` block
  (`imports.tf`). No `terraform apply` or `terraform plan` has run against
  a real account — that is the first time an import block in this module
  is actually exercised (C-002).
- Four SSM parameters, by **name only**: the Neon API key, the pooled Neon
  connection string, the direct (unpooled) Neon connection string, and the
  model provider (OpenRouter) API key. This module builds each ARN from the
  looked-up region, the looked-up account id and the parameter's name
  (`arn:aws:ssm:<region>:<account>:parameter/<name>`; a leading slash on the
  name is not doubled) and exposes only those **ARNs**, so WP08's deploy role
  and the function roles can be granted read access to exactly these
  parameters. It never reads a parameter, so no value, connection string,
  host or password can reach Terraform state or an output. The account id is
  looked up with the provider's own credentials and written in no file.

## What this module deliberately does not manage

- **The non-owner application database role.** Outside Terraform, by
  decision (research.md R6): a Terraform-managed role would need a
  password, which Terraform would then have to hand to Parameter Store —
  contradicting "Terraform reads secrets and never creates them" and
  putting a connection string in state and plausibly in a file. **This
  produces no drift**: if the role is dropped or changed by hand, no plan
  from this module will ever show it, because no resource here represents
  it. Creating the role is a runbook step (WP12), and it is an accepted
  blind spot, not an oversight.
- **The pooled and direct connection strings, and the Neon API key.**
  Created and stored by the maintainer in Parameter Store before this
  module's first apply; named here, never read or written by Terraform and
  never re-exposed in an output. Rotating one is optional and needs no
  apply: Terraform holds no value, and the application reads the current
  value itself when a function starts. The direct string (`/techlatam/<env>/database_url_direct`,
  research.md R7) exists because pooled connections run in
  transaction-pooling mode, where session-scoped state — including
  goose's advisory locks — does not survive between statements, exactly
  the workload migrations break on.

## The contradiction with docs/DECISIONS.md

`docs/DECISIONS.md` (2026-11-29) says "the deployment mission must
provision a real non-owner role." This module deliberately does not do
that (see above) — the decision is not satisfied here, and this README
does not pretend otherwise. The line needs amending by the maintainer, who
owns that file; this work package does not edit it.

## Pre-apply check (lift into the runbook, WP12)

Before anyone applies a plan that includes this module, **the plan must
show the Neon project, branch and endpoint as `import`, never `create`**.
A `create` means one of `neon_project_id`, `neon_branch_id` or
`neon_endpoint_id` is wrong, and applying it produces a second, empty Neon
project rather than adopting the existing one. This cannot be verified
offline (research.md R6) — `data.tftest.hcl` asserts that the identifiers
this module plumbs into its resources track its own inputs rather than a
hardcoded literal, which is as close as an offline test can get; it does
not and cannot prove that a real plan will resolve those identifiers to
the intended objects. The same file compares each of the four ARNs whole,
for dev and prod, with the account and region replaced by fake values.

## The beta provider

`neondatabase/neon` was still beta as of November 2026 (ARCHITECTURE
§20.1). Its pin (`0.19.0-beta.4`) is not this module's to change — an
upgrade needs a changelog read, not just a version bump, because a beta
provider can change behaviour between "patch" releases without the usual
semver guarantees.

## Inputs

| Name | Type | Description |
|---|---|---|
| `neon_project_id` | `string` | Existing Neon project id; the project import target. |
| `neon_branch_name` | `string` | `"production"` or `"dev"`; validated. |
| `neon_branch_id` | `string` | Existing branch id; part of the branch and endpoint import targets. |
| `neon_endpoint_id` | `string` | Existing primary compute endpoint id; part of the endpoint import target. |
| `env` | `string` | `"dev"` or `"prod"`; composes the `/techlatam/<env>/...` parameter paths (distinct from `neon_branch_name`, whose prod value is `"production"`). |
| `neon_api_key_parameter_name` | `string` | Overrides the default `/techlatam/<env>/neon_api_key` path. Usually left `null`. |
| `database_url_parameter_name` | `string` | Overrides the default `/techlatam/<env>/database_url` path (pooled, runtime). Usually left `null`. |
| `database_url_direct_parameter_name` | `string` | Overrides the default `/techlatam/<env>/database_url_direct` path (direct, migrations only). Usually left `null`. |
| `model_provider_api_key_parameter_name` | `string` | Overrides the default `/techlatam/<env>/openrouter_api_key` path. Usually left `null`. |
| `admin_totp_key_parameter_name` | `string` | Overrides the default `/techlatam/<env>/admin_totp_key` path (the key that seals each admin's TOTP secret). Usually left `null`. |
| `ai_subject_key_secret_parameter_name` | `string` | Overrides the default `/techlatam/<env>/ai_subject_key_secret` path (the key that counts AI runs per person). Usually left `null`. |
| `name_prefix` | `string` | Part of every module's call signature (modules/README.md); unused here — no Neon resource type accepts a prefixed name. |
| `tags` | `map(string)` | Part of every module's call signature; unused here — no Neon resource type accepts a `tags` argument. |

## Outputs

| Name | Description |
|---|---|
| `neon_branch_id` | Identifier of the adopted branch. |
| `neon_api_key_parameter_arn` | ARN of the Neon API key parameter. |
| `database_url_parameter_arn` | ARN of the pooled connection string parameter, for the runtime. |
| `database_url_direct_parameter_arn` | ARN of the direct (unpooled) connection string parameter, for migrations only. Never grant this to a Lambda execution role; only the deploy role (`infra/modules/deploy-identity`) may read it. |
| `model_provider_api_key_parameter_arn` | ARN of the model provider API key parameter. |
| `admin_totp_key_parameter_arn` | ARN of the admin second-factor sealing key parameter (admin-totp 1.4.0). |
| `ai_subject_key_secret_parameter_arn` | ARN of the AI subject-key secret parameter (v0-42). |

No output carries a parameter value, a connection string, a host or a
password (C-006).

## No read, by design

An earlier version read the four parameters with `data "aws_ssm_parameter"`
only to get their ARNs, which wrote every decrypted value into state.
Nothing here reads a parameter now, whatever the `with_decryption` setting,
and `infra/scripts/check-no-secret-reads.sh` fails if anything under
`infra/modules` or `infra/envs` does (a data source, an ephemeral resource,
the by-path form, Secrets Manager, or an `aws_ssm_parameter` resource), with
the two Google sign-in data sources in `modules/auth/idp.tf` as the only
named exceptions.

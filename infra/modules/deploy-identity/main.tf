# main.tf — the deploy role's trust policy (T034): WHO may assume the
# role, not what it may do once assumed. The role's PERMISSIONS live in
# iam.tf (NFR-008: one concern per file, same split as
# infra/modules/api's main.tf/functions.tf/iam.tf) — this file is the
# security boundary this module exists for. The GitHub OIDC identity
# provider and the create-or-consume switch (T033) live in oidc.tf,
# split out only to stay under this module's 200-line ceiling.
#
# Pins match infra/envs/*/versions.tf exactly (NFR-006; not this work
# package's to change). Declared via required_providers only — no
# `provider` block — because the environment root configures providers
# and passes them into every module it calls (infra/modules/README.md).
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot
    }
  }
}

# --- The subject condition (T034) -------------------------------------------
#
# GitHub's OIDC token can produce the "sub" claim in exactly two shapes
# (GitHub docs, "About security hardening with OpenID Connect" — example
# subject claims), and the two are mutually exclusive — a token is never
# both at once:
#
#   - a job with no `environment:` key:   repo:<owner>/<repo>:ref:<full-ref>
#   - a job WITH an `environment:` key:   repo:<owner>/<repo>:environment:<name>
#
# Dev's deploy workflow (merge to the main line, no environment gate —
# FR-014, WP10) gets the first shape, so its subject pins the exact ref
# via var.deploy_ref. Prod's deploy workflow targets a protected GitHub
# Environment with required approval, so its token's sub claim switches
# to the second shape — which is exactly what T034 step 2 asks for: the
# approval gate becomes part of the IDENTITY (the sub claim itself), not
# only something the workflow YAML happens to do. A subject built from
# the tag pattern alone, with no environment segment, would let any tag
# push assume the role with no approval gate at all.
#
# Losing the second shape for prod — e.g. pinning only a tag-ref subject
# and dropping var.github_environment — is the one-line change that lets
# any tag pushed by anyone with write access deploy production with no
# approval: that is this module's whole security boundary, which is why
# variables.tf enforces the two inputs travel together (T034 step 2).
#
# Either shape's token ALSO carries the ref as its own standalone claim
# (token.actions.githubusercontent.com:ref), independent of which sub
# shape was produced — so prod's trust policy can pin BOTH the
# environment (via sub, StringEquals) AND the tag pattern (via the
# separate ref claim, StringLike) in the same Condition block, rather
# than having to choose one or the other.
locals {
  # coalesce(..., "unset") rather than interpolating var.github_environment
  # / var.deploy_ref directly: both default to null (variables.tf), and
  # tflint's aws ruleset statically evaluates this expression against
  # those defaults regardless of which branch would actually be chosen
  # — interpolating a null straight into a string template fails that
  # static check even though the branch that would do so is never the
  # one actually selected at either real call site (dev always sets
  # deploy_ref, prod always sets github_environment; variables.tf's
  # cross-field validation enforces exactly one of the two is set). The
  # literal "unset" fallback is unreachable at any real call: it is only
  # what tflint's static defaults-only evaluation of this expression
  # sees, never a value either real trust policy is built from.
  deploy_subject = (
    var.github_environment != null
    ? "repo:${var.github_repository}:environment:${coalesce(var.github_environment, "unset")}"
    : "repo:${var.github_repository}:ref:${coalesce(var.deploy_ref, "unset")}"
  )
}

# --- The deploy role (T034) -------------------------------------------------
#
# Built with plain `jsonencode`, not `data "aws_iam_policy_document"`:
# under `mock_provider "aws" {}` (deploy-identity.tftest.hcl), that data
# source is itself mocked, so its `.json` output would be a mock
# placeholder rather than the real rendered policy, and
# `assume_role_policy` then fails the provider's own "must be valid
# JSON" validation (infra/modules/api/iam.tf's comment; WP03 hit this
# first). `jsonencode` is a core Terraform function, unaffected by
# provider mocking, so the real document is what both `terraform
# validate` and `terraform test` see.
resource "aws_iam_role" "deploy" {
  name = "${var.name_prefix}-deploy"

  # A deploy takes minutes, not hours (T034 step 4) — but
  # aws_iam_role.max_session_duration has an AWS-enforced floor of 3600
  # seconds (one hour); there is no way to set the ROLE's own ceiling
  # below that. var.max_session_duration therefore defaults to that
  # floor, which is the shortest this layer can express. The actual,
  # genuinely-short session a deploy gets is a workflow-level choice
  # (WP10's configure-aws-credentials step passing a smaller
  # role-duration-seconds, e.g. 900) requesting less than this ceiling —
  # this role only bounds how much the workflow could ever ask for.
  max_session_duration = var.max_session_duration

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid       = "GitHubOIDC"
      Effect    = "Allow"
      Action    = "sts:AssumeRoleWithWebIdentity"
      Principal = { Federated = local.oidc_provider_arn }

      # StringEquals on both the audience and the subject (never
      # StringLike) pins the federated principal to exactly this
      # repository and exactly this environment's allowed identity. A
      # fork's `pull_request` run can never reach this condition at all —
      # GitHub denies `id-token: write` to any `pull_request` trigger
      # from a fork outright, so no token exists to evaluate. What this
      # StringEquals DOES exclude is a workflow run inside the fork's own
      # repository (e.g. triggered by `push` on the fork), whose token's
      # "sub" claim carries the FORK's own repository
      # (repo:<fork-owner>/<fork-repo>:...), never this one (README.md's
      # "Workflow runs inside a fork" section). WP10's workflow-level
      # guard (no deploy job on pull_request) is the second, independent
      # layer.
      #
      # var.allowed_tag_ref_pattern is the one StringLike in this
      # module, added only for prod (merged in only when non-null) — see
      # that variable's description in variables.tf for the concrete
      # matching/non-matching examples a reviewer can check without
      # reasoning about wildcards in the abstract.
      Condition = merge(
        {
          StringEquals = {
            "token.actions.githubusercontent.com:aud" = "sts.amazonaws.com"
            "token.actions.githubusercontent.com:sub" = local.deploy_subject
          }
        },
        var.allowed_tag_ref_pattern != null ? {
          StringLike = {
            "token.actions.githubusercontent.com:ref" = var.allowed_tag_ref_pattern
          }
        } : {},
      )
    }]
  })

  tags = var.tags

  # No IAM user and no IAM access key resource anywhere in this module —
  # §16 ("no long-lived access keys"). This role exists so the pipeline
  # never holds one.
}

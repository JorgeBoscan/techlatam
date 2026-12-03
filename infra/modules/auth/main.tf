# main.tf — the auth module: the Cognito user pool itself, its password
# and account-recovery policy, and the admin group (T019). Google sign-in
# (the identity provider) lives in idp.tf; the hosted domain and its
# certificate live in domain.tf; the app client lives in client.tf — four
# files, not one, to stay under NFR-008's 200-line ceiling, the same way
# infra/modules/api splits across main.tf/functions.tf/iam.tf/domain.tf
# (infra/modules/README.md's Size section sanctions the split).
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

      # The default (regional) provider covers every resource in this
      # module except one: domain.tf's ACM certificate for prod's Cognito
      # custom domain, which must be issued in us-east-1 because a
      # Cognito custom domain is CloudFront-backed (research R5,
      # superseded 2026-11-30; see domain.tf for why that differs from
      # WP03's regional api./mcp. certificate). infra/modules/README.md's
      # Region section reserves this alias for exactly that class of
      # resource; declaring the alias here, and using it only on that one
      # certificate, is what makes the exception visible instead of
      # implicit. The environment root passes the alias in (its own
      # `provider "aws" { alias = "us_east_1" }` block, e.g.
      # infra/envs/prod/main.tf).
      configuration_aliases = [aws.us_east_1]
    }
  }
}

locals {
  parameter_prefix = "/techlatam/${var.env}"
}

# --- User pool (T019 step 1) ------------------------------------------------
#
# aws_cognito_user_pool has no `name_prefix` meta-argument (unlike, say,
# an IAM role) — only a required `name`. Composed from var.name_prefix
# directly, so the pool still begins with it (infra/modules/README.md's
# Naming convention), even though Terraform's own name_prefix mechanism
# is not available here.
resource "aws_cognito_user_pool" "this" {
  name = "${var.name_prefix}-users"

  # Email is the sign-in identifier; PRD §12.1 names Google sign-in, and
  # §20.3's attribute mapping (idp.tf) lands Google's email claim here.
  username_attributes      = ["email"]
  auto_verified_attributes = ["email"]

  # Explicit, not a provider default (T019 step 1): a security-relevant
  # setting left to whatever Cognito happens to default to is not
  # reviewable by reading this file. Same character-class floor in dev
  # and prod — a security minimum, not a per-environment tuning knob.
  password_policy {
    minimum_length                   = var.password_minimum_length
    require_lowercase                = true
    require_uppercase                = true
    require_numbers                  = true
    require_symbols                  = true
    temporary_password_validity_days = 7
  }

  # Verified email only (T019 step 4) — no SMS recovery mechanism, which
  # would need a phone number this product never collects.
  account_recovery_setting {
    recovery_mechanism {
      name     = "verified_email"
      priority = 1
    }
  }

  # --- MFA: deliberately not configured here (FR-006, ARCHITECTURE §16) ---
  #
  # No `mfa_configuration` argument and no `software_token_mfa_configuration`
  # block. This was tried (`mfa_configuration = "ON"`) and reverted on the
  # maintainer's ruling, for a reason specific to this pool, not a general
  # objection to MFA:
  #
  # `mfa_configuration` is POOL-WIDE (OFF / OPTIONAL / ON) — Cognito has no
  # "MFA for group X" argument on this resource or on
  # aws_cognito_user_group. But the setting only gates the pool's own
  # native sign-in challenges (SRP / USER_PASSWORD_AUTH). PRD §12.1 and
  # this module's supported_identity_providers (client.tf) mean every
  # sign-in — admin or not — is through Google: a federated user never
  # presents a password or a second factor to the Cognito pool itself,
  # because Cognito trusts Google's own authentication assertion and
  # issues tokens directly. "ON" would therefore be inert for every
  # sign-in this pool will ever see, for every user, not a weaker partial
  # protection — setting it would document a guardrail that does not
  # exist rather than disclose its absence, which is worse than leaving
  # it unset. Do not re-add it, and do not substitute an emailed
  # verification code either: that code would land in the inbox of the
  # same Google account that just authenticated — the same factor
  # presented twice, not a second one. Both were tried and reverted.
  #
  # Where the requirement actually sits: on the account, not the pool.
  # Each admin's Google account must have 2-Step Verification enabled —
  # a policy this service cannot verify from Terraform or from the
  # application, accepted while the only admin is the maintainer
  # (README.md's "MFA: where it actually lives" section). The service
  # gains its own second factor later — TOTP enrolled per admin, required
  # on every admin session — with the admin area (PRD §12.2); that is
  # application code landing in a later mission, and explicitly not this
  # one (C-001).
  #
  # Advanced security features (adaptive authentication, compromised-
  # credential checks) are a paid add-on above a small free allowance at
  # this pool's expected size (C-007: no paid resource without the
  # maintainer's approval). Explicitly OFF, not left to the provider
  # default, so the decision is visible rather than implied.
  user_pool_add_ons {
    advanced_security_mode = "OFF"
  }

  # A destroyed user pool is an unrecoverable loss of every account in
  # it — there is no backup to restore from, Cognito does not version
  # pools. Deletion protection is ACTIVE in both dev and prod on purpose:
  # dev is the environment most likely to be destroyed deliberately (a
  # `terraform destroy` meant for some other resource), and "it's only
  # dev" is exactly the moment this protection earns its keep.
  deletion_protection = "ACTIVE"

  tags = var.tags
}

# --- Admin group (T019 step 2) ----------------------------------------------
#
# The source of truth for the admin role (ARCHITECTURE §16): the
# application checks the `cognito:groups` claim for "admin" membership,
# not a database flag (C-001 — that check is application code, not this
# module's). This resource declares the GROUP only.
#
# No group membership is declared anywhere in this module, and none ever
# should be: adding an admin is a maintainer action (`admin grant-admin
# <email>`) that also writes a row to `admin_audit` in the same
# transaction (§16) — Terraform has no business holding that list, and a
# membership block here would let an admin be granted with no audit row
# at all.
resource "aws_cognito_user_group" "admin" {
  name         = "admin"
  user_pool_id = aws_cognito_user_pool.this.id
  description  = "Source of truth for the admin role (ARCHITECTURE §16). Membership is granted only by the maintainer's admin CLI (`admin grant-admin <email>`), which also writes an admin_audit row — never by Terraform. This resource declares the group; it declares no member."
}

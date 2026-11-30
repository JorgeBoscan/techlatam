# versions.tf — Terraform and provider version pins (prod environment)
#
# Pinning a provider version here is NOT the same as declaring a resource:
# this file only states which Terraform and provider versions this
# environment is allowed to use. No resource block (`resource` + a type and
# a name) exists anywhere in this module (see main.tf). Upgrades to these
# pins come from Dependabot PRs only (infra/AGENTS.md), never a manual bump.

terraform {
  # Terraform version in local use and in CI (kitty-specs research.md R1).
  # Pins the minor so a later patch release can't silently change behaviour.
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot
    }

    # The official Neon provider was still in beta as of November 2026
    # (ARCHITECTURE §20.1). Beta providers can change behaviour between
    # "patch" releases without the usual semver guarantees, so this pin
    # deserves a changelog read on every upgrade, not just a version bump.
    neon = {
      source  = "neondatabase/neon"
      version = "0.19.0-beta.4"
    }
  }

  # Terraform state lives in a private, encrypted, versioned S3 bucket that
  # this work package does not create (ARCHITECTURE §20.1 keeps state
  # private; §20.3 lists bootstrapping the bucket as a one-time manual
  # step). The bucket and key are partial configuration: supplied at
  # `terraform init` time with `-backend-config=...` flags or a local,
  # gitignored `backend.hcl` file, never hardcoded and never committed here.
  backend "s3" {}
}

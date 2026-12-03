# oidc.tf — the GitHub OIDC identity provider and the create-or-consume
# switch (T033). Split out of main.tf (which carries the terraform{}
# block and the deploy role's trust policy) only to stay under this
# module's 200-line ceiling as the file grew; same module, same
# resources, no behavior change.
#
# GitHub's OIDC issuer is account-wide in IAM: aws_iam_openid_connect_provider
# is keyed by its `url`, not by environment, and both dev and prod live in
# one AWS account (spec C-003). If both environments' calls to this module
# declared the resource, the second apply would fail outright
# ("EntityAlreadyExists") — the same single-account collision
# infra/modules/site's hosted-zone input resolves at the environment-root
# level (infra/modules/site/dns.tf's header comment). This module resolves
# it one level lower, inside the module itself, because unlike the hosted
# zone this module is also the one that must create the resource the
# first time: create_oidc_provider picks whether THIS call creates it
# (prod, in this mission's layout — see variables.tf) or looks the
# existing one up by its well-known url (dev).
#
# Apply-order consequence for WP12's runbook: prod's root module must
# apply before dev's, the one time this resource is created from
# scratch. Every other apply order between the two environments is safe
# — this is the only resource in the whole mission where order matters
# at all, which is exactly why it is called out here and in README.md.
locals {
  github_oidc_issuer_url = "https://token.actions.githubusercontent.com"
}

resource "aws_iam_openid_connect_provider" "github" {
  count = var.create_oidc_provider ? 1 : 0

  url            = local.github_oidc_issuer_url
  client_id_list = ["sts.amazonaws.com"] # the one audience GitHub's token issues for AWS

  # No thumbprint_list: as of provider v5.40, aws_iam_openid_connect_provider
  # manages GitHub's certificate thumbprint automatically when this
  # argument is left unset (this module pins 6.74.0, well past that
  # floor). Pinning a literal thumbprint here would rot silently the day
  # GitHub rotates its TLS certificate — explicitly left to the provider
  # rather than hand-copied from a one-time lookup (T033 step 3).
  tags = var.tags
}

data "aws_iam_openid_connect_provider" "github" {
  count = var.create_oidc_provider ? 0 : 1

  url = local.github_oidc_issuer_url
}

locals {
  oidc_provider_arn = (
    var.create_oidc_provider
    ? aws_iam_openid_connect_provider.github[0].arn
    : data.aws_iam_openid_connect_provider.github[0].arn
  )
}

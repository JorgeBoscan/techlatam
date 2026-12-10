# domain.tf — the pool's hosted sign-in endpoint: a free Cognito PREFIX
# domain in dev, a CUSTOM domain (auth.<domain>) in prod (ARCHITECTURE
# §20, line 298; research R5, superseded 2026-11-30). One resource graph
# serves both shapes, driven entirely by var.custom_domain_name (null in
# dev, set in prod) — not two near-duplicate blocks selected by var.env.
#
# --- Why this certificate needs aws.us_east_1, unlike WP03's regional one -
#
# WP03's api./mcp. certificate (infra/modules/api/domain.tf) is REGIONAL:
# a regional API Gateway custom domain needs its certificate issued in
# the API's own region (us-east-2), so that module's terraform block
# never even declares a configuration_aliases entry for us_east_1.
#
# A Cognito custom domain is not regional the same way. Cognito puts a
# custom domain behind a CloudFront distribution it manages itself — this
# resource's own `cloudfront_distribution` / `cloudfront_distribution_zone_id`
# attributes below are the proof; there is no such attribute on a
# regional resource. Every ACM certificate behind CloudFront must be
# issued in us-east-1 regardless of which region the rest of the stack
# runs in (infra/modules/README.md's Region section), so this
# certificate — and only this certificate in this module — uses the
# aws.us_east_1 alias declared in main.tf's terraform block. Do not
# "fix" this to match WP03's regional certificate: the two certificates
# sit in front of two different AWS services with two different
# certificate-region rules, not the same rule applied inconsistently.
resource "aws_acm_certificate" "custom_domain" {
  count    = var.custom_domain_name != null ? 1 : 0
  provider = aws.us_east_1

  domain_name       = var.custom_domain_name
  validation_method = "DNS"
  tags              = var.tags

  # Same reasoning as WP03's domain.tf: issue the replacement before
  # destroying the one in use, so a rotation never leaves a window with
  # no valid certificate attached to the pool domain below.
  lifecycle {
    create_before_destroy = true
  }
}

# Blocks `apply` until ACM reports ISSUED — the same reason WP03's
# domain.tf waits on its own certificate rather than passing the
# certificate's own (possibly PENDING_VALIDATION) arn straight to the
# resource that consumes it. This module creates no DNS record for the
# validation itself: the CNAME records this produces are the
# custom_domain_certificate_validation_records output below, for WP06's
# site/DNS module (which already owns the shared zone) to create.
resource "aws_acm_certificate_validation" "custom_domain" {
  count    = var.custom_domain_name != null ? 1 : 0
  provider = aws.us_east_1

  certificate_arn = aws_acm_certificate.custom_domain[0].arn
  validation_record_fqdns = [
    for dvo in aws_acm_certificate.custom_domain[0].domain_validation_options : dvo.resource_record_name
  ]

  timeouts {
    create = "10m"
  }
}

# --- Hosted domain (T021 step 1; prod custom domain decision) --------------
#
# domain = the custom hostname in prod, the free name_prefix-based prefix
# in dev; certificate_arn is set only alongside the custom domain (a
# prefix domain takes none). Nothing else in this module branches on
# var.env directly for this decision — only on whether
# var.custom_domain_name is set, which is what keeps this one resource
# instead of two.
#
# --- Ordering: the custom domain waits for the apex A record ---------------
#
# Cognito refuses to create a custom domain unless an A record already
# exists for the PARENT domain (the apex, e.g. "techlatam.dev"), which the
# site module owns (its site_a alias record). This module cannot see that
# record, so the environment root passes a value that exists only after it
# (var.parent_domain_ready, the record's fqdn) and the precondition below
# reads it: a reference in a precondition is an ordering edge in
# Terraform's graph, so the apply creates the apex record first, then this
# domain, with no depends_on between the two module calls (which would be a
# cycle, since the site module consumes this module's outputs). The edge is
# site_a -> this domain; the site distribution's CSP reads only
# hosted_domain (outputs.tf), which is composed from inputs and so does not
# wait for this resource. The precondition also fails the plan when a
# custom domain is set without the input, so the ordering cannot be dropped
# by accident. It adds no resource, and changes no attribute of this one.
#
# Before this, prod's first apply failed here: hosted_domain read this
# resource, the distribution's CSP read hosted_domain, and the apex record
# aliases the distribution, so this domain always ran first and Cognito
# answered that it could not resolve an A record for the parent domain.
resource "aws_cognito_user_pool_domain" "this" {
  domain       = var.custom_domain_name != null ? var.custom_domain_name : "${var.name_prefix}-auth"
  user_pool_id = aws_cognito_user_pool.this.id
  certificate_arn = (
    var.custom_domain_name != null
    ? aws_acm_certificate_validation.custom_domain[0].certificate_arn
    : null
  )

  lifecycle {
    precondition {
      condition     = var.custom_domain_name == null || var.parent_domain_ready != null
      error_message = "custom_domain_name is set but parent_domain_ready is null: pass the site module's apex record fqdn so the Cognito domain is created after the parent domain's A record (Cognito refuses it otherwise)."
    }
  }
}

# --- Why `terraform validate` cannot pass on this module standing alone ---
#
# This is a genuine Terraform limitation, confirmed by hand (a minimal
# repro with a hardcoded `count = 0` and no variable at all behaves
# identically), not a defect in this file: any module that declares a
# `configuration_aliases` entry (main.tf's terraform block, for
# aws.us_east_1 above) requires a provider configuration for that alias
# to exist in the SAME module being evaluated — regardless of count,
# and regardless of whether `var.custom_domain_name` is null. Running
# `terraform validate` directly on this directory (as its own root, with
# no caller) always errors "Provider configuration not present", because
# this module deliberately has no `provider` block of its own — adding
# one would let this module validate alone, but would also make it
# reject the real caller's attempt to pass aws.us_east_1 in (confirmed by
# hand: "Cannot override provider configuration"), breaking exactly the
# composability infra/modules/README.md's Region section and this
# module's own main.tf require. There is no way to have both.
#
# `terraform test` (research R2's actual behavioural check) is
# unaffected: each run in auth.tftest.hcl resolves aws.us_east_1 against
# this file's own `mock_provider "aws" { alias = "us_east_1" }` block,
# which `terraform test` matches per run rather than checking once
# against the bare module config the way `validate` does — confirmed by
# hand with and without an explicit `providers = {...}` block on the run
# (neither is required; the alias mock is matched automatically). Once
# this module is actually called from an environment root that declares
# and passes its own aws.us_east_1 provider (envs/prod/main.tf already
# does — WP09's wiring), `terraform validate` on THAT root succeeds,
# because the root satisfies the requirement this module cannot satisfy
# by itself. README.md names this limitation for whoever next edits
# infra/scripts/offline-checks.sh's per-module validate loop, which
# currently runs a bare `validate` with no such wiring.

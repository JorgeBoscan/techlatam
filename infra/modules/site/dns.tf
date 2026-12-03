# dns.tf — every Route 53 record this module owns (T028, and research
# R5's ownership note: "the Route 53 alias records live in the
# site/DNS module (WP06), which already owns records and takes the zone
# as an input"). Four groups, all on the aws.us_east_1 alias
# (infra/modules/README.md's Region section: Route 53 itself, not just
# the certificates behind CloudFront, uses this alias):
#
#   1. this environment's own site hostname -> the distribution (T028).
#   2. api.<domain> / mcp.<domain> -> WP03's regional gateway targets
#      (research R5 rewrite: plain DNS aliases, no CloudFront behaviour).
#   3. the DNS validation records WP03's regional certificate needs
#      (WP03 creates no record itself — its README's ownership section
#      and this module's brief both name this module as the owner).
#   4. prod only: auth.<domain> -> WP05's Cognito-managed distribution,
#      and that certificate's validation records.
#
# Not here, and never added (T028 step 2, ARCHITECTURE §16): a
# aws_route53_zone resource, or a wildcard record. Both absences are
# structural, not something a terraform test run can hold — the native
# test framework plans this module's own known, fixed set of resources;
# it cannot search "is there a resource of this type anywhere in the
# configuration", which is what proving either absence would require.
# The actual backstop is the grep this module's Test Strategy names
# (`grep -rn 'aws_route53_zone"\|aws_wafv2\|dnssec' infra/modules/site`)
# and a reviewer reading this file — not a run in site.tftest.hcl.
# site.tftest.hcl does assert that each SPECIFIC record this module
# declares is not a wildcard name, which is a different, narrower, and
# genuinely testable claim about the fixed set of records below — see
# that file's header for why the two are not the same guarantee.

# --- 1. The environment hostname -> the distribution (T028) ----------------
#
# A and AAAA, both aliases, both because aws_cloudfront_distribution.site
# sets is_ipv6_enabled = true (cloudfront.tf) — keeping the two
# consistent, as T028 step 4 asks.
resource "aws_route53_record" "site_a" {
  provider = aws.us_east_1

  zone_id = var.hosted_zone_id
  name    = var.public_hostname
  type    = "A"

  alias {
    name                   = aws_cloudfront_distribution.site.domain_name
    zone_id                = aws_cloudfront_distribution.site.hosted_zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "site_aaaa" {
  provider = aws.us_east_1

  zone_id = var.hosted_zone_id
  name    = var.public_hostname
  type    = "AAAA"

  alias {
    name                   = aws_cloudfront_distribution.site.domain_name
    zone_id                = aws_cloudfront_distribution.site.hosted_zone_id
    evaluate_target_health = false
  }
}

# The site certificate's own validation records (T025 step 3) — created
# here, waited on by aws_acm_certificate_validation.site in cloudfront.tf
# (same module, so Terraform's graph orders the two correctly; see that
# resource's comment).
resource "aws_route53_record" "site_certificate_validation" {
  provider = aws.us_east_1

  for_each = { for dvo in aws_acm_certificate.site.domain_validation_options : dvo.domain_name => dvo }

  zone_id = var.hosted_zone_id
  name    = each.value.resource_record_name
  type    = each.value.resource_record_type
  records = [each.value.resource_record_value]
  ttl     = 300
}

# --- 2. api./mcp. -> WP03's regional gateway targets (research R5) --------
#
# Plain aliases, A only. No AAAA: unlike the distribution above, this
# module does not create the API Gateway regional target and has no
# Terraform-visible attribute confirming it is dual-stack from here —
# adding AAAA on an unconfirmed assumption would be the kind of guess
# this mission's standards ask not to make silently. If WP09 or WP12
# confirms the regional target supports IPv6, add it there deliberately;
# noted, not resolved, here.
resource "aws_route53_record" "api_a" {
  provider = aws.us_east_1

  zone_id = var.hosted_zone_id
  name    = var.api_domain_name
  type    = "A"

  alias {
    name                   = var.api_target_domain_name
    zone_id                = var.api_target_hosted_zone_id
    evaluate_target_health = false
  }
}

resource "aws_route53_record" "mcp_a" {
  provider = aws.us_east_1

  zone_id = var.hosted_zone_id
  name    = var.mcp_domain_name
  type    = "A"

  alias {
    name                   = var.mcp_target_domain_name
    zone_id                = var.mcp_target_hosted_zone_id
    evaluate_target_health = false
  }
}

# --- 3. WP03's regional certificate: validation records only ---------------
#
# WP03's api module creates no record itself and outputs
# certificate_validation_records keyed by domain name for exactly this
# for_each (infra/modules/api/outputs.tf's comment on that output).
# WP03's own aws_acm_certificate_validation resource waits on these
# records existing, but nothing in Terraform's graph makes it wait for
# THIS resource to create them first — see README.md's "WP03's
# certificate wait" section; this module can only expose the FQDNs
# (outputs.tf) for WP09 to wire the missing ordering edge explicitly.
resource "aws_route53_record" "api_certificate_validation" {
  provider = aws.us_east_1

  for_each = var.api_certificate_validation_records

  zone_id = var.hosted_zone_id
  name    = each.value.name
  type    = each.value.type
  records = [each.value.record]
  ttl     = 300
}

# --- 4. Prod only: auth.<domain> -> WP05's Cognito-managed distribution ---
#
# var.auth_domain_name is null in dev (variables.tf's validation keeps
# the three auth_* inputs null or non-null together) — dev's Cognito
# pool uses the default prefix domain and needs no record here at all.
# One A record each, for_each over a conditional set rather than count,
# so adding the auth hostname later never means recreating these by
# index. No AAAA for the same unconfirmed-dual-stack reason as the
# api./mcp. aliases above: this module does not create WP05's
# CloudFront distribution and has no Terraform-visible confirmation of
# its IPv6 setting from here.
resource "aws_route53_record" "auth_a" {
  provider = aws.us_east_1

  for_each = var.auth_domain_name != null ? toset(["auth"]) : toset([])

  zone_id = var.hosted_zone_id
  name    = var.auth_domain_name
  type    = "A"

  alias {
    name                   = var.auth_target_domain_name
    zone_id                = var.auth_target_hosted_zone_id
    evaluate_target_health = false
  }
}

# Cognito refuses to create the custom domain unless an A record already
# exists for the PARENT domain — site_a above, not this one — so this
# resource (and site_a) must apply before WP05's domain.tf does. That is
# a WP09 ordering decision (an explicit depends_on between the two
# module calls), not something this module's own graph can express
# across module boundaries. README.md's "Day 6" section states this for
# WP12 to lift into the runbook.
resource "aws_route53_record" "auth_certificate_validation" {
  provider = aws.us_east_1

  for_each = var.auth_certificate_validation_records

  zone_id = var.hosted_zone_id
  name    = each.value.name
  type    = each.value.type
  records = [each.value.record]
  ttl     = 300
}

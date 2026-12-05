# cloudfront.tf — the site's own certificate (T025) and the distribution
# itself (T026). The response-headers policy carrying the CSP (T027)
# lives in headers.tf, split out once this file reached NFR-008's
# 200-line ceiling. Every resource below uses the aws.us_east_1 alias
# main.tf's terraform block declares a configuration_aliases entry for:
# a distribution can only use a certificate issued in us-east-1, and
# infra/modules/README.md's Region section reserves that same alias for
# CloudFront itself and for Route 53 (dns.tf). This is the one place in
# this module where the edge region is mandatory rather than incidental
# — see main.tf's terraform block for the SCP reason the split matters
# at all.

# --- The site's own certificate (T025) --------------------------------------
#
# One name only: var.public_hostname. No "www" alternative name — PRD
# §12.1 names no www-prefixed route anywhere in this product, so adding
# one would be a certificate (and later a redirect) for a hostname
# nobody serves. If that ever changes, add the SAN here deliberately,
# not as a reflexive default.
resource "aws_acm_certificate" "site" {
  provider = aws.us_east_1

  domain_name       = var.public_hostname
  validation_method = "DNS"
  tags              = var.tags

  # Issuing the replacement before destroying the one in use means a
  # future hostname or SAN change never leaves the distribution briefly
  # without a valid certificate.
  lifecycle {
    create_before_destroy = true
  }
}

# This module both creates these validation records (dns.tf) and waits
# on them (below) in the same module, so Terraform's own graph orders
# them correctly — unlike WP03's and WP05's certificates, whose waits
# this module's records race against (see README.md's "WP03's
# certificate wait" section for why that is a WP09 wiring problem, not
# one this module can fix for another module's resource).
resource "aws_acm_certificate_validation" "site" {
  provider = aws.us_east_1

  certificate_arn         = aws_acm_certificate.site.arn
  validation_record_fqdns = [for r in aws_route53_record.site_certificate_validation : r.fqdn]

  # Nameservers not yet delegated to var.hosted_zone_id (dev, before the
  # domain's registrar points at Route 53): these records cannot resolve
  # yet, so this wait legitimately times out rather than hanging forever
  # — the apply WAITS here, which looks like a stall, not a failure.
  # README.md's "Day 6" section states this for WP12 to lift into the
  # runbook; this comment is not a short-timeout workaround, it is the
  # explanation for the timeout already set below.
  timeouts {
    create = "10m"
  }
}

# The response-headers policy carrying the CSP (T027) lives in
# headers.tf, split out once this file reached NFR-008's 200-line
# ceiling (infra/modules/README.md's Size section sanctions the split).
# It is attached below as aws_cloudfront_response_headers_policy.site.

# --- Trailing slash (WP14, FR-007) ------------------------------------------
#
# Pages are stored under short keys (en/faq), so /en/faq/ names no object.
# This viewer-request function drops one trailing slash. CloudFront
# Functions are free at this volume (no paid resource).
resource "aws_cloudfront_function" "trailing_slash" {
  provider = aws.us_east_1

  name    = "${var.name_prefix}-trailing-slash"
  comment = "Drop one trailing slash so /en/faq/ finds the object en/faq"
  runtime = "cloudfront-js-2.0"
  publish = true
  code    = file("${path.module}/functions/trailing-slash.js")
}

# --- The distribution: one origin, the bucket (T026, research R5 rewrite) --
#
# CloudFront is not in front of the API or MCP surfaces. The original
# design here path-routed /v1/* and /mcp to the gateway through this
# same distribution; the maintainer superseded that on 2026-11-30
# because disable_execute_api_endpoint makes API Gateway reject any
# request whose Host is the execute-api hostname, and that is exactly
# the Host CloudFront sends to a custom origin with no way to override
# it — the distribution would have received 403 on every API request
# (research.md R5; infra/modules/api/README.md tells the same story from
# WP03's side). This distribution exists for the static site only, with
# exactly one origin: the bucket, reached only through the origin access
# control main.tf declares.
resource "aws_cloudfront_distribution" "site" {
  provider = aws.us_east_1

  enabled             = true
  is_ipv6_enabled     = true
  comment             = "${var.name_prefix} static site"
  default_root_object = "index.html"
  aliases             = [var.public_hostname]

  # Cheapest class that still reaches Latin America: PriceClass_100
  # covers only the US, Canada and Europe edge locations, with none in
  # South America at all; PriceClass_200 adds South America (plus Asia,
  # the Middle East and Africa) for less than PriceClass_All, which adds
  # only Australia and New Zealand on top — not this product's audience.
  # Cost is a first-class constraint here (ARCHITECTURE §20.7's ~$2-6
  # budget), so this is PriceClass_200, not the provider's default
  # (PriceClass_All).
  price_class = "PriceClass_200"

  origin {
    domain_name              = aws_s3_bucket.site.bucket_regional_domain_name
    origin_id                = "site-bucket"
    origin_access_control_id = aws_cloudfront_origin_access_control.site.id
  }

  default_cache_behavior {
    allowed_methods            = ["GET", "HEAD"]
    cached_methods             = ["GET", "HEAD"]
    target_origin_id           = "site-bucket"
    viewer_protocol_policy     = "redirect-to-https"
    compress                   = true
    response_headers_policy_id = aws_cloudfront_response_headers_policy.site.id

    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.trailing_slash.arn
    }

    # A static export has no query-string-driven content and no cookies
    # to vary on; forwarding neither keeps the cache key as small (and
    # the hit rate as high) as this content allows.
    forwarded_values {
      query_string = false
      cookies {
        forward = "none"
      }
    }
  }

  # The static export's own 404 page (web/AGENTS.md: this module serves
  # files, it does not build them). Scoped to this distribution's only
  # behaviour, which is the bucket — there is no gateway behaviour for a
  # custom_error_response to accidentally also cover, so the old concern
  # ("a 401 from the API rewritten into an HTML page") cannot arise in
  # this module's shape at all (research R5 rewrite, see above).
  #
  # response_code stays 404, not rewritten to 200: this is a Next.js
  # static export, which emits a real page per route, not an SPA where
  # every path needs the same index shell. Rewriting to 200 here would
  # be a soft 404 — search engines and uptime/broken-link monitoring
  # would stop seeing the error — for a case (SPA client-side routing)
  # that does not apply to this module's content.
  custom_error_response {
    error_code         = 404
    response_code      = 404
    response_page_path = "/404.html"
  }

  # Behind origin access control S3 answers 403, not 404, for a missing
  # object (research R-05), so map it too. Same safety as above: only the
  # bucket sits behind this distribution, so no API error can become HTML.
  custom_error_response {
    error_code         = 403
    response_code      = 404
    response_page_path = "/404.html"
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  viewer_certificate {
    acm_certificate_arn      = aws_acm_certificate_validation.site.certificate_arn
    ssl_support_method       = "sni-only"
    minimum_protocol_version = "TLSv1.2_2021"
  }

  tags = var.tags

  # No WAF (web_acl_id left unset): paid WAF rules need the maintainer's
  # approval, not spent here (C-007). Shield Standard applies to every
  # CloudFront distribution automatically and at no cost (ARCHITECTURE
  # §16) — no Terraform resource represents that; it is simply already
  # true of this one.
  # checkov:skip=CKV_AWS_68:no paid WAF without the maintainer's approval (C-007, ARCHITECTURE §16). Review by 2027-05-30.
  # No standard logging: it needs its own S3 destination bucket, which
  # is a second bucket this budget (~$2-6/month, ARCHITECTURE §20.7) has
  # no room for at this scale, and CloudWatch/S3 access logs are not
  # named by any requirement this module covers (C-007).
  # checkov:skip=CKV_AWS_86:no access-logging destination bucket provisioned in this mission; not effectively free at this scale, and not named by any requirement (C-007). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_310:no origin failover — this distribution has exactly one origin by design (research R5 rewrite removed the second); failover needs a second origin group member, which would reintroduce the complexity this module deliberately does not have. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_374:no geo restriction — the product serves Latin America broadly with no country-level allow/deny list named by any requirement (PRD §8); restrictions.geo_restriction.restriction_type is explicitly "none", not left to a provider default. Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_47:this check asks for a WAFv2 managed rule group covering Log4j — moot with no WAF attached at all (see the CKV_AWS_68 skip above, same reason, C-007). Review by 2027-05-30.
}

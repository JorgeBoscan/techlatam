# cloudfront.tf — the site's own certificate (T025) and the distribution (T026). The response-headers policy
# (T027) is in headers.tf. Every resource uses the aws.us_east_1 alias main.tf declares: a distribution can only use a
# certificate issued in us-east-1, and infra/modules/README.md's Region section reserves that alias for CloudFront and
# Route 53 (dns.tf).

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

# This module both creates these validation records (dns.tf) and waits on them (below), so Terraform's graph orders
# them correctly (README.md's "WP03's certificate wait" explains the other certificates' race).
resource "aws_acm_certificate_validation" "site" {
  provider = aws.us_east_1

  certificate_arn         = aws_acm_certificate.site.arn
  validation_record_fqdns = [for r in aws_route53_record.site_certificate_validation : r.fqdn]

  # Nameservers not yet delegated to var.hosted_zone_id (dev, before the registrar points at Route 53): the records
  # cannot resolve yet, so this wait legitimately times out; the apply WAITS here, which looks like a stall
  # (README.md's "Day 6" section).
  timeouts {
    create = "10m"
  }
}

# The response-headers policy carrying the CSP (T027) is in headers.tf.

# --- The distribution: the bucket, and one API path (T026, research R5 rewrite; v1-64) --
#
# CloudFront is not in front of the API or MCP surfaces. The original design here path-routed /v1/* and /mcp to the
# gateway through this same distribution; the maintainer superseded that on 2026-11-30 because the default execute-api
# endpoint is disabled, and a custom origin got that hostname as Host (research.md R5). The one exception (v1-64) is
# api_origin.tf: GET /v1/public/countries and /v1/public/coverage, cached for hours, reaches the API's custom domain
# api.<domain>, whose own name CloudFront sends as Host. The static site is still the default behavior, from the bucket, reached only through
# the origin access control main.tf declares.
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

  dynamic "origin" {
    for_each = local.api_origins
    content {
      domain_name = origin.value
      origin_id   = origin.key

      custom_origin_config {
        http_port              = 80
        https_port             = 443
        origin_protocol_policy = "https-only"
        origin_ssl_protocols   = ["TLSv1.2"]
      }
    }
  }

  # The public countries and coverage figures, one behavior per exact path: GET and HEAD only, cached per the origin's
  # max-age, no origin request policy. The viewer-request function is the one the default behavior uses, so on dev the
  # password gate covers these paths too.
  dynamic "ordered_cache_behavior" {
    for_each = local.api_behaviors
    content {
      path_pattern               = ordered_cache_behavior.key
      allowed_methods            = ["GET", "HEAD"]
      cached_methods             = ["GET", "HEAD"]
      target_origin_id           = ordered_cache_behavior.value
      viewer_protocol_policy     = "redirect-to-https"
      compress                   = true
      cache_policy_id            = data.aws_cloudfront_cache_policy.caching_optimized.id
      response_headers_policy_id = aws_cloudfront_response_headers_policy.site.id

      function_association {
        event_type   = "viewer-request"
        function_arn = aws_cloudfront_function.trailing_slash.arn
      }
    }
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

  # The static export's own 404 page (web/AGENTS.md: this module serves files, it does not build them). It also covers
  # the API path, where a 403 or 404 from the API becomes this HTML page: the browser treats a non-JSON answer as a
  # failure and keeps the numbers the page was built with (v1-64).
  #
  # response_code stays 404, not rewritten to 200: this is a Next.js static export, which emits a real page per route,
  # not an SPA, and rewriting to 200 would be a soft 404 for search engines and broken-link monitoring.
  custom_error_response {
    error_code         = 404
    response_code      = 404
    response_page_path = "/404.html"
  }

  # Behind origin access control S3 answers 403, not 404, for a missing object (research R-05), so map it too.
  custom_error_response {
    error_code         = 403
    response_code      = 404
    response_page_path = "/404.html"
  }

  # An API failure is never kept: with no response page the error passes through and its caching time is 0 (the site's
  # own pages come from S3 and answer none of these).
  dynamic "custom_error_response" {
    for_each = local.api_error_codes
    content {
      error_code            = custom_error_response.value
      error_caching_min_ttl = 0
    }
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
  # No logging_config block (legacy logging): access logs are delivered by
  # standard logging v2 in infra/modules/sitelogs (v1-24, gate 1 approved
  # 2026-12-16), a separate resource CKV_AWS_86 does not look at, so the check
  # still fires here.
  # checkov:skip=CKV_AWS_86:access logs are delivered by standard logging v2 (infra/modules/sitelogs, approved 2026-12-16), not by this resource's legacy logging_config, which would need ACLs on a bucket. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_310:no origin failover — this distribution has exactly one origin by design (research R5 rewrite removed the second); failover needs a second origin group member, which would reintroduce the complexity this module deliberately does not have. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_374:no geo restriction — the product serves Latin America broadly with no country-level allow/deny list named by any requirement (PRD §8); restrictions.geo_restriction.restriction_type is explicitly "none", not left to a provider default. Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_47:this check asks for a WAFv2 managed rule group covering Log4j — moot with no WAF attached at all (see the CKV_AWS_68 skip above, same reason, C-007). Review by 2027-05-30.
}

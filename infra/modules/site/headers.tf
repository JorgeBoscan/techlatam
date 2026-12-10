# headers.tf — the response-headers policy carrying the CSP (T027), split
# out of cloudfront.tf once that file reached NFR-008's 200-line ceiling
# (infra/modules/README.md's Size section). Attached to
# cloudfront.tf's default (and only) behaviour via
# aws_cloudfront_response_headers_policy.site.id.
#
# The charter's "strict CSP, no third-party scripts" is a security
# control enforced here, for the whole site: ARCHITECTURE §16 and the
# charter guardrail both name the reason — nothing else can read the
# contact details the browser holds (ARCHITECTURE §14.4). A host added
# to this policy for convenience, or a directive loosened "to make
# something work", is a product-guardrail change, not a configuration
# tweak — raise it with the maintainer, do not fold it into a routine PR.
resource "aws_cloudfront_response_headers_policy" "site" {
  provider = aws.us_east_1

  name = "${var.name_prefix}-site-security-headers"

  security_headers_config {
    content_security_policy {
      content_security_policy = local.content_security_policy
      override                = true
    }

    # 2 years, including subdomains — long enough that a browser which
    # has ever seen this site will not downgrade to plaintext HTTP.
    strict_transport_security {
      access_control_max_age_sec = 63072000
      include_subdomains         = true
      preload                    = true
      override                   = true
    }

    content_type_options {
      override = true
    }

    referrer_policy {
      referrer_policy = "strict-origin-when-cross-origin"
      override        = true
    }

    # Denies ever being framed by another origin — equivalent to
    # frame-ancestors 'none', belt-and-suspenders with the CSP directive
    # of the same name already in the default CSP (variables.tf's
    # default_content_security_policy local).
    frame_options {
      frame_option = "DENY"
      override     = true
    }
  }

  # Dev gate only (var.basic_auth): tell crawlers not to index anything that
  # gets past the gate. No block at all when the gate is off, so prod's
  # policy is unchanged.
  dynamic "custom_headers_config" {
    for_each = local.dev_gate ? [1] : []
    content {
      items {
        header   = "X-Robots-Tag"
        value    = "noindex, nofollow"
        override = true
      }
    }
  }
}

# This policy is attached only to the default behaviour (cloudfront.tf).
# There is no second (gateway) behaviour to decide about: research R5's
# rewrite removed CloudFront from the API's path entirely (api.<domain>
# and mcp.<domain> are plain Route 53 aliases to WP03's regional
# gateway, dns.tf) — so the "CSP on a JSON response is harmless but
# pointless" question T027 anticipated does not arise in this module's
# shape at all.

output "content_security_policy" {
  description = "The Content-Security-Policy value the response-headers policy attaches to every site response. Consumer: the environment roots' tests, which assert its connect-src carries the auth module's hosted_domain and no wildcard."
  value       = local.content_security_policy
}

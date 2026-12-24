# site.tftest.hcl — behavioural assertions with no credential and no
# state (research.md R2), covering the properties T029 names:
#
#   1. No public access path to the bucket (FR-002): all four
#      public-access-block settings on, object ownership disabling ACLs,
#      and the bucket policy carrying exactly one statement whose
#      Principal is the CloudFront service principal and nothing else.
#      "exactly one statement, never a second" cannot be driven by a
#      same-fixture variable override here: the policy's statement list
#      is a literal structure in main.tf, not sourced from any variable
#      — the same limitation auth.tftest.hcl records for
#      generate_secret, confirmed by hand the same way (override_resource
#      replaces only a mocked provider's COMPUTED values; it cannot make
#      a config-set literal plan to something else, so no run here can
#      fake a second statement appearing). The actual positive control
#      is the hand-edit experiment this work package's Review Guidance
#      requires: add a second (public-read, "Principal": "*") statement
#      to aws_s3_bucket_policy.site.policy in main.tf, run
#      `terraform test`, confirm dev_fixture's statement-count and
#      Principal assertions below both go red, then revert. That
#      experiment was performed for real while writing this file — its
#      output is recorded in this work package's handover note, not
#      simulated by a run in this file.
#   2. Exactly one origin (the bucket, via origin access control) on the
#      distribution — research R5's rewrite: CloudFront is not in front
#      of the API or MCP surfaces at all, so there is no second origin
#      to assert about, and no cache-behaviour-based control for one
#      either (the old "/v1/* caching enabled turns the test red"
#      experiment the superseded design asked for does not apply to this
#      module's shape).
#   3. The api./mcp. Route 53 aliases point at WP03's regional targets,
#      and the auth. alias (prod only) points at WP05's — each paired
#      with a follows-the-input control (prod_fixture_control uses
#      different target values than dev_fixture; a hardcoded target
#      would make exactly one of the two runs' assertions fail).
#   4. A non-empty CSP is present on the response-headers policy, built
#      from this run's own hostnames (not a literal), overridable by an
#      explicit input, and an empty string is rejected outright.
#   5. Region split (C-009): this file cannot observe which provider
#      alias actually created a resource — the native test framework
#      exposes no such attribute on any resource. The best available
#      proxy, the same one auth.tftest.hcl and api.tftest.hcl already
#      rely on for their own provider-alias concerns: this file's SECOND
#      mock_provider block (aws.us_east_1) is required for every run
#      below to plan at all, because main.tf's terraform block declares
#      a configuration_aliases entry for it and every resource in
#      cloudfront.tf, headers.tf and dns.tf names `provider =
#      aws.us_east_1` explicitly. Removing that mock_provider block was
#      tried by hand while writing this file: every run below failed
#      before any assertion ran, with "Provider configuration not
#      present" — confirmed, then the block was restored. That failure
#      mode is the evidence that the aliased provider is actually wired
#      through every edge resource, not a hardcoded constant.
#   6. "No wildcard record" (ARCHITECTURE §16) has a stronger guarantee
#      available than inspecting one record's name at runtime: every
#      hostname variable (public_hostname, api_domain_name,
#      mcp_domain_name, auth_domain_name) is validated against
#      local.hostname_regex (variables.tf), which contains no "*" in its
#      character class at all — a wildcard hostname cannot be accepted
#      as an input in the first place. wildcard_hostname_rejected below
#      exercises that rejection directly, which is a materially stronger
#      claim than "this module's own records happen not to be
#      wildcards" would be. "No aws_route53_zone resource" has no such
#      test-expressible form at all (the native framework plans this
#      module's own known resources; it cannot search "does a resource
#      of this type exist anywhere in the configuration") — that
#      absence is not asserted here; see dns.tf's header for the actual
#      backstop (a grep, named in this module's Test Strategy, and
#      review).
#
# Mocked values are obviously fake (reserved example domains and AWS
# account ids, placeholder zone ids) so this file carries nothing
# private (C-005).

mock_provider "aws" {}
mock_provider "aws" {
  alias = "us_east_1"
}

# --- dev: representative inputs, no prod custom domain --------------------
run "dev_fixture" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    tags            = { environment = "dev", mission = "v0-07-aws-deployment" }
    public_hostname = "dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    api_domain_name           = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "tl-dev-auth.auth.us-east-2.amazoncognito.com"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {
      "api.dev.techlatam.dev" = {
        domain_name = "api.dev.techlatam.dev"
        name        = "_fixture-api.dev.techlatam.dev."
        type        = "CNAME"
        record      = "_fixture-target.acm-validations.aws."
      }
      "mcp.dev.techlatam.dev" = {
        domain_name = "mcp.dev.techlatam.dev"
        name        = "_fixture-mcp.dev.techlatam.dev."
        type        = "CNAME"
        record      = "_fixture-target.acm-validations.aws."
      }
    }
    # auth_domain_name / auth_target_* / auth_certificate_validation_records
    # left at their defaults (null / {}) — dev has no Cognito custom
    # domain (research R5).
  }

  # The site certificate's own domain_validation_options is fully
  # computed (ACM-assigned); under mock_provider with no override it
  # defaults to an empty set, which would make this module's own
  # for_each-driven validation records (dns.tf) plan to zero instances —
  # overridden here so the assertions below exercise a populated, known
  # value instead (the same reason WP05's auth.tftest.hcl overrides its
  # own custom_domain certificate's domain_validation_options).
  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/11111111-1111-1111-1111-111111111111"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  # The bucket policy's Condition references aws_cloudfront_distribution.site.arn,
  # and the default behaviour's response_headers_policy_id references
  # aws_cloudfront_response_headers_policy.site.id — both computed, both
  # unknown under mock_provider during a plan-only run unless overridden
  # (confirmed by hand: without these, Terraform reports "Unknown
  # condition value" on every assertion that reads through them, the
  # same reason WP03's api.tftest.hcl overrides aws_acm_certificate.gateway's
  # arn before asserting through it). Overridden here so those
  # assertions below compare against known values instead.
  override_resource {
    target          = aws_s3_bucket.site
    override_during = plan
    values = {
      id                          = "tl-dev-site-fixture"
      arn                         = "arn:aws:s3:::tl-dev-site-fixture"
      bucket_regional_domain_name = "tl-dev-site-fixture.s3.us-east-2.amazonaws.com"
    }
  }
  override_resource {
    target          = aws_cloudfront_origin_access_control.site
    override_during = plan
    values = {
      id = "E1FIXTUREOAC"
    }
  }
  override_resource {
    target          = aws_cloudfront_response_headers_policy.site
    override_during = plan
    values = {
      id = "FIXTURE-RESPONSE-HEADERS-POLICY"
    }
  }
  override_resource {
    target          = aws_cloudfront_distribution.site
    override_during = plan
    values = {
      arn            = "arn:aws:cloudfront::000000000000:distribution/E1FIXTUREDISTDEV"
      id             = "E1FIXTUREDISTDEV"
      domain_name    = "d1fixturedev.cloudfront.net"
      hosted_zone_id = "Z2FDTNDATAQYW2"
    }
  }

  # --- Group 1: no public access path to the bucket (FR-002) ------------
  assert {
    condition     = aws_s3_bucket_public_access_block.site.block_public_acls == true
    error_message = "block_public_acls must be true"
  }
  assert {
    condition     = aws_s3_bucket_public_access_block.site.block_public_policy == true
    error_message = "block_public_policy must be true"
  }
  assert {
    condition     = aws_s3_bucket_public_access_block.site.ignore_public_acls == true
    error_message = "ignore_public_acls must be true"
  }
  assert {
    condition     = aws_s3_bucket_public_access_block.site.restrict_public_buckets == true
    error_message = "restrict_public_buckets must be true"
  }
  assert {
    condition     = aws_s3_bucket_ownership_controls.site.rule[0].object_ownership == "BucketOwnerEnforced"
    error_message = "object ownership must be BucketOwnerEnforced, disabling every ACL-based read path"
  }
  assert {
    condition     = length(jsondecode(aws_s3_bucket_policy.site.policy).Statement) == 1
    error_message = "the bucket policy must have exactly one statement — counted, not merely found, so a second cannot slip in unnoticed"
  }
  assert {
    condition     = jsondecode(aws_s3_bucket_policy.site.policy).Statement[0].Principal == { Service = "cloudfront.amazonaws.com" }
    error_message = "the one statement's Principal must be exactly the CloudFront service principal, never \"*\" and never any other principal"
  }
  assert {
    condition     = jsondecode(aws_s3_bucket_policy.site.policy).Statement[0].Condition.StringEquals["AWS:SourceArn"] == aws_cloudfront_distribution.site.arn
    error_message = "the statement must be conditioned on THIS environment's own distribution ARN, not a literal or a different resource"
  }
  assert {
    condition     = aws_s3_bucket_versioning.site.versioning_configuration[0].status == "Enabled"
    error_message = "versioning must be enabled, so a bad deploy is recoverable without a rebuild"
  }

  # --- Group 2: exactly one origin, via origin access control (T026) ----
  assert {
    condition     = length(aws_cloudfront_distribution.site.origin) == 1
    error_message = "the distribution must declare exactly one origin — research R5's rewrite removed the second (gateway) origin entirely"
  }
  assert {
    # "origin" is a set block (no addressable index) — tolist() is safe
    # with exactly one element, which the assertion above already pins down.
    condition     = tolist(aws_cloudfront_distribution.site.origin)[0].origin_access_control_id == "E1FIXTUREOAC"
    error_message = "the one origin must be reached through this module's own origin access control, not a public endpoint"
  }
  assert {
    condition     = aws_cloudfront_distribution.site.default_cache_behavior[0].response_headers_policy_id == "FIXTURE-RESPONSE-HEADERS-POLICY"
    error_message = "the default behaviour must carry this module's response-headers policy"
  }

  # --- Group 2a: trailing slashes and missing pages (WP14, FR-007) ------
  assert {
    condition     = aws_cloudfront_function.trailing_slash.runtime == "cloudfront-js-2.0" && aws_cloudfront_function.trailing_slash.publish
    error_message = "the trailing-slash function must be published on cloudfront-js-2.0"
  }
  assert {
    condition     = aws_cloudfront_function.trailing_slash.code == file("${path.module}/functions/trailing-slash.js")
    error_message = "the function's code must be functions/trailing-slash.js, the file the Node test exercises"
  }
  assert {
    condition = (
      length(aws_cloudfront_distribution.site.default_cache_behavior[0].function_association) == 1 &&
      tolist(aws_cloudfront_distribution.site.default_cache_behavior[0].function_association)[0].event_type == "viewer-request"
    )
    error_message = "the default behaviour must run the trailing-slash function at viewer-request, and only it"
  }
  assert {
    condition = alltrue([
      for code in [403, 404] : anytrue([
        for r in aws_cloudfront_distribution.site.custom_error_response :
        r.error_code == code && r.response_code == 404 && r.response_page_path == "/404.html"
      ])
    ])
    error_message = "both 403 (a missing object behind origin access control) and 404 must answer 404 with /404.html"
  }

  # --- Group 2b: the site's own alias records point at the distribution -
  assert {
    condition     = aws_route53_record.site_a.name == "dev.techlatam.dev"
    error_message = "the site A record's name must come from var.public_hostname"
  }
  assert {
    condition     = aws_route53_record.site_a.zone_id == "Z1EXAMPLE00000A"
    error_message = "the site A record must be created in var.hosted_zone_id"
  }
  assert {
    condition     = aws_route53_record.site_a.alias[0].name == "d1fixturedev.cloudfront.net"
    error_message = "the site A record must alias to this distribution's own domain_name"
  }
  assert {
    condition     = aws_route53_record.site_aaaa.alias[0].name == "d1fixturedev.cloudfront.net"
    error_message = "the site AAAA record must alias to the same distribution, matching is_ipv6_enabled = true"
  }

  # --- Group 3: api./mcp. alias records follow WP03's targets -----------
  assert {
    condition     = aws_route53_record.api_a.name == "api.dev.techlatam.dev"
    error_message = "the api. record's name must come from var.api_domain_name"
  }
  assert {
    condition     = aws_route53_record.api_a.zone_id == "Z1EXAMPLE00000A"
    error_message = "the api. record must be created in the shared zone (var.hosted_zone_id), not WP03's target zone"
  }
  assert {
    condition     = aws_route53_record.api_a.alias[0].name == "d-devfixture.execute-api.us-east-2.amazonaws.com"
    error_message = "the api. alias target must come from var.api_target_domain_name, never a literal"
  }
  assert {
    condition     = aws_route53_record.api_a.alias[0].zone_id == "Z1EXAMPLEREGIONAL1"
    error_message = "the api. alias target zone must come from var.api_target_hosted_zone_id"
  }
  assert {
    condition     = aws_route53_record.mcp_a.alias[0].name == "d-devfixture.execute-api.us-east-2.amazonaws.com"
    error_message = "the mcp. alias target must come from var.mcp_target_domain_name"
  }
  assert {
    condition     = length(aws_route53_record.api_certificate_validation) == 2
    error_message = "one validation record per entry in var.api_certificate_validation_records"
  }

  # --- Group 4: no prod-only resources appear in dev ---------------------
  assert {
    condition     = length(aws_route53_record.auth_a) == 0
    error_message = "dev must create no auth. record — it has no custom Cognito domain (research R5)"
  }
  assert {
    condition     = length(aws_acm_certificate.site.subject_alternative_names) == 0
    error_message = "no \"www\" (or any other) subject alternative name — PRD §12.1 names no such route"
  }

  # --- Group 5: CSP present, non-empty, built from this run's inputs -----
  assert {
    condition     = length(aws_cloudfront_response_headers_policy.site.security_headers_config[0].content_security_policy[0].content_security_policy) > 0
    error_message = "the response-headers policy must carry a non-empty Content-Security-Policy"
  }
  assert {
    condition     = strcontains(aws_cloudfront_response_headers_policy.site.security_headers_config[0].content_security_policy[0].content_security_policy, "api.dev.techlatam.dev")
    error_message = "the default CSP's connect-src must allow this run's own api. hostname, built from var.api_domain_name, not a literal"
  }
  # The Cognito host is allowed exactly: the whole connect-src directive
  # is compared, so a wildcard (https://*.amazoncognito.com), a second
  # host or any other host changes it and fails here.
  assert {
    condition     = one([for d in split("; ", aws_cloudfront_response_headers_policy.site.security_headers_config[0].content_security_policy[0].content_security_policy) : d if startswith(d, "connect-src ")]) == "connect-src 'self' https://api.dev.techlatam.dev https://mcp.dev.techlatam.dev https://tl-dev-auth.auth.us-east-2.amazoncognito.com"
    error_message = "connect-src must be exactly 'self' plus the api, mcp and configured Cognito hosts, nothing else"
  }
  assert {
    condition     = !strcontains(aws_cloudfront_response_headers_policy.site.security_headers_config[0].content_security_policy[0].content_security_policy, "*")
    error_message = "the default CSP must contain no wildcard anywhere"
  }
  assert {
    condition     = aws_cloudfront_response_headers_policy.site.security_headers_config[0].strict_transport_security[0].include_subdomains == true
    error_message = "HSTS must include subdomains"
  }
  assert {
    condition     = aws_cloudfront_response_headers_policy.site.security_headers_config[0].frame_options[0].frame_option == "DENY"
    error_message = "frame-ancestors denial must be present"
  }
}

# --- prod: a custom auth. domain, and different target values throughout,
# the inverse control for groups 3 and 5 ------------------------------------
run "prod_fixture_control" {
  command = plan

  variables {
    name_prefix     = "tl-prod"
    tags            = { environment = "prod", mission = "v0-07-aws-deployment" }
    public_hostname = "techlatam.dev"
    hosted_zone_id  = "Z2EXAMPLE00000B"

    api_domain_name           = "api.techlatam.dev"
    api_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"
    mcp_domain_name           = "mcp.techlatam.dev"
    cognito_domain_name       = "auth.techlatam.dev"
    mcp_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"

    api_certificate_validation_records = {
      "api.techlatam.dev" = {
        domain_name = "api.techlatam.dev"
        name        = "_fixture-api.techlatam.dev."
        type        = "CNAME"
        record      = "_fixture-target.acm-validations.aws."
      }
      "mcp.techlatam.dev" = {
        domain_name = "mcp.techlatam.dev"
        name        = "_fixture-mcp.techlatam.dev."
        type        = "CNAME"
        record      = "_fixture-target.acm-validations.aws."
      }
    }

    auth_domain_name           = "auth.techlatam.dev"
    auth_target_domain_name    = "d111111fixture.cloudfront.net"
    auth_target_hosted_zone_id = "Z2FDTNDATAQYW2" # CloudFront's own (public, constant) hosted zone id
    auth_certificate_validation_records = {
      "auth.techlatam.dev" = {
        name   = "_fixture-auth.techlatam.dev."
        type   = "CNAME"
        record = "_fixture-target.acm-validations.aws."
      }
    }
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/22222222-2222-2222-2222-222222222222"
      domain_validation_options = [{
        domain_name           = "techlatam.dev"
        resource_record_name  = "_fixture-site.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  # Group 3, inverse of dev_fixture's — different target values prove the
  # alias records follow the input rather than a hardcoded (or
  # dev-fixture-shaped) constant.
  assert {
    condition     = aws_route53_record.api_a.alias[0].name == "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    error_message = "a hardcoded api. alias target would fail this control (different fixture, different expected value)"
  }
  assert {
    condition     = aws_route53_record.mcp_a.alias[0].name == "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    error_message = "a hardcoded mcp. alias target would fail this control"
  }

  # Prod-only auth. record and its certificate validation record, absent
  # in dev_fixture — the paired control for Group 4 above.
  assert {
    condition     = length(aws_route53_record.auth_a) == 1
    error_message = "prod must create exactly one auth. record, aliased to WP05's distribution"
  }
  assert {
    condition     = aws_route53_record.auth_a["auth"].name == "auth.techlatam.dev"
    error_message = "the auth. record's name must come from var.auth_domain_name"
  }
  assert {
    condition     = aws_route53_record.auth_a["auth"].alias[0].name == "d111111fixture.cloudfront.net"
    error_message = "the auth. alias target must come from var.auth_target_domain_name"
  }
  assert {
    condition     = length(aws_route53_record.auth_certificate_validation) == 1
    error_message = "one validation record per entry in var.auth_certificate_validation_records"
  }
  assert {
    condition     = length(output.auth_certificate_validation_record_fqdns) == 1
    error_message = "the auth validation FQDNs output must mirror the records actually created, for WP09's depends_on wiring"
  }

  # Group 5, inverse of dev_fixture's — a different api. hostname proves
  # the default CSP is built from this run's own inputs, not a literal.
  assert {
    condition     = strcontains(aws_cloudfront_response_headers_policy.site.security_headers_config[0].content_security_policy[0].content_security_policy, "api.techlatam.dev")
    error_message = "a hardcoded (or dev-shaped) CSP connect-src would fail this control"
  }
  assert {
    condition     = one([for d in split("; ", aws_cloudfront_response_headers_policy.site.security_headers_config[0].content_security_policy[0].content_security_policy) : d if startswith(d, "connect-src ")]) == "connect-src 'self' https://api.techlatam.dev https://mcp.techlatam.dev https://auth.techlatam.dev"
    error_message = "prod's connect-src must carry prod's own Cognito host, not dev's, and no wildcard"
  }
}

# --- The CSP input: overridable, and never silently empty (T027, T029) ---

run "csp_override_honoured" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    public_hostname = "dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    content_security_policy = "default-src 'none'"

    api_domain_name           = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "tl-dev-auth.auth.us-east-2.amazoncognito.com"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {}
  }

  # domain_validation_options is a set of object known only after apply
  # under mock_provider (research R2's framework, confirmed by hand
  # while writing dev_fixture above) — dns.tf's for_each over it needs a
  # known set of keys even in runs that assert nothing about the
  # resulting records, or the plan itself errors before any assertion.
  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/33333333-3333-3333-3333-333333333333"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  assert {
    condition     = aws_cloudfront_response_headers_policy.site.security_headers_config[0].content_security_policy[0].content_security_policy == "default-src 'none'"
    error_message = "an explicit content_security_policy must override this module's strict default, so the website mission can tighten it without changing this module (T027 step 1)"
  }
}

run "csp_empty_rejected" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    public_hostname = "dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    content_security_policy = ""

    api_domain_name           = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "tl-dev-auth.auth.us-east-2.amazoncognito.com"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {}
  }

  # Same reason as csp_override_honoured above: dns.tf's for_each needs
  # a known set of keys even on a run expected to fail on an unrelated
  # variable's validation — variable validation and resource planning
  # are not two separate phases here, both run in the same plan.
  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/44444444-4444-4444-4444-444444444444"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  expect_failures = [
    var.content_security_policy,
  ]
}

# --- No wildcard hostname can be accepted as an input (ARCHITECTURE §16) --
#
# The stronger guarantee this file's header describes: local.hostname_regex
# (variables.tf) contains no "*" at all, so a wildcard is rejected at the
# variable boundary, before any record would ever be created from it.

run "wildcard_hostname_rejected" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    public_hostname = "*.dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    api_domain_name           = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "tl-dev-auth.auth.us-east-2.amazoncognito.com"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/55555555-5555-5555-5555-555555555555"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  expect_failures = [
    var.public_hostname,
  ]
}

run "cognito_wildcard_rejected" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    public_hostname = "dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    api_domain_name           = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "*.amazoncognito.com"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/55555555-5555-5555-5555-555555555555"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  expect_failures = [
    var.cognito_domain_name,
  ]
}

run "cognito_scheme_rejected" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    public_hostname = "dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    api_domain_name           = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "https://auth.example-fixture.test"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/55555555-5555-5555-5555-555555555555"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  expect_failures = [
    var.cognito_domain_name,
  ]
}

# --- Both auth_target_* inputs must travel with auth_domain_name ----------

run "auth_inputs_must_travel_together" {
  command = plan

  variables {
    name_prefix     = "tl-prod"
    public_hostname = "techlatam.dev"
    hosted_zone_id  = "Z2EXAMPLE00000B"

    api_domain_name           = "api.techlatam.dev"
    api_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"
    mcp_domain_name           = "mcp.techlatam.dev"
    cognito_domain_name       = "auth.techlatam.dev"
    mcp_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"

    api_certificate_validation_records = {}

    # auth_domain_name and auth_target_domain_name set, but
    # auth_target_hosted_zone_id left null — exactly the inconsistent
    # shape variables.tf's validation blocks exist to catch. Only that
    # one variable's validation is left to fail, so expect_failures
    # names exactly one target.
    auth_domain_name        = "auth.techlatam.dev"
    auth_target_domain_name = "d111111fixture.cloudfront.net"
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/66666666-6666-6666-6666-666666666666"
      domain_validation_options = [{
        domain_name           = "techlatam.dev"
        resource_record_name  = "_fixture-site.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  expect_failures = [
    var.auth_target_hosted_zone_id,
  ]
}

# --- Dev gate (v0-39): off by default, on only when basic_auth is set -------
#
# The off path is prod's: the function code must be the original file
# byte for byte, the comment unchanged and no custom headers, so prod's plan
# shows no change. The on path holds the hash of the credential and never the
# password.

run "gate_off_is_prod_unchanged" {
  command = plan

  variables {
    name_prefix     = "tl-prod"
    public_hostname = "techlatam.dev"
    hosted_zone_id  = "Z2EXAMPLE00000B"

    api_domain_name           = "api.techlatam.dev"
    api_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"
    mcp_domain_name           = "mcp.techlatam.dev"
    cognito_domain_name       = "auth.techlatam.dev"
    mcp_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/77777777-7777-7777-7777-777777777777"
      domain_validation_options = [{
        domain_name           = "techlatam.dev"
        resource_record_name  = "_fixture-site.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  assert {
    condition     = aws_cloudfront_function.trailing_slash.code == file("${path.module}/functions/trailing-slash.js")
    error_message = "with the gate off the function code must be trailing-slash.js byte for byte, or prod's plan changes"
  }
  assert {
    condition     = aws_cloudfront_function.trailing_slash.comment == "Drop one trailing slash so /en/faq/ finds the object en/faq"
    error_message = "with the gate off the function comment must be today's, or prod's plan changes"
  }
  assert {
    condition     = length(aws_cloudfront_response_headers_policy.site.custom_headers_config) == 0
    error_message = "with the gate off the headers policy must carry no custom headers"
  }
}

run "gate_on_hash_only_and_noindex" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    public_hostname = "dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    basic_auth = {
      username = "techlatam"
      password = "example-fake-password-for-tests"
    }

    api_domain_name           = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "tl-dev-auth.auth.us-east-2.amazoncognito.com"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/88888888-8888-8888-8888-888888888888"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  assert {
    condition     = strcontains(aws_cloudfront_function.trailing_slash.code, sha256("Basic ${base64encode("techlatam:example-fake-password-for-tests")}"))
    error_message = "the function code must hold the SHA-256 of the expected Authorization header value"
  }
  assert {
    condition     = !strcontains(aws_cloudfront_function.trailing_slash.code, "example-fake-password-for-tests")
    error_message = "the function code must never contain the password"
  }
  assert {
    condition     = !strcontains(aws_cloudfront_function.trailing_slash.code, base64encode("techlatam:example-fake-password-for-tests"))
    error_message = "the function code must never contain the base64 credential"
  }
  assert {
    condition     = strcontains(aws_cloudfront_function.trailing_slash.code, "trailingSlash(")
    error_message = "the gate must compose the trailing-slash rule, not drop it"
  }
  assert {
    condition     = length(aws_cloudfront_function.trailing_slash.comment) <= 128
    error_message = "a CloudFront Function comment is at most 128 characters"
  }
  assert {
    condition     = one(one(aws_cloudfront_response_headers_policy.site.custom_headers_config).items).header == "X-Robots-Tag"
    error_message = "the gate must add the X-Robots-Tag header"
  }
  assert {
    condition     = one(one(aws_cloudfront_response_headers_policy.site.custom_headers_config).items).value == "noindex, nofollow"
    error_message = "the X-Robots-Tag value must be noindex, nofollow"
  }
}

run "gate_username_with_colon_rejected" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    public_hostname = "dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    basic_auth = {
      username = "tech:latam"
      password = "example-fake-password-for-tests"
    }

    api_domain_name           = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "tl-dev-auth.auth.us-east-2.amazoncognito.com"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/99999999-9999-9999-9999-999999999999"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  expect_failures = [
    var.basic_auth,
  ]
}

# --- The two API paths on the distribution (v1-64, v1-67) -------------------
# GET /v1/public/countries and GET /v1/public/coverage reach api.<domain> through one origin and one ordered behavior
# each (exact paths only), cached per the origin's max-age, GET and HEAD only, with the same viewer-request function as
# the default behavior (the dev gate when basic_auth is set), no origin request policy (Host is the origin's own name, no viewer header is forwarded) and no
# origin shield. With api_origin_domain null there is neither origin nor behavior, and API errors are never cached.

run "api_path_has_its_origin_and_behavior" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    public_hostname = "dev.techlatam.dev"
    hosted_zone_id  = "Z1EXAMPLE00000A"

    api_domain_name           = "api.dev.techlatam.dev"
    api_origin_domain         = "api.dev.techlatam.dev"
    api_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"
    mcp_domain_name           = "mcp.dev.techlatam.dev"
    cognito_domain_name       = "tl-dev-auth.auth.us-east-2.amazoncognito.com"
    mcp_target_domain_name    = "d-devfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z1EXAMPLEREGIONAL1"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/88888888-8888-8888-8888-888888888888"
      domain_validation_options = [{
        domain_name           = "dev.techlatam.dev"
        resource_record_name  = "_fixture-site.dev.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  override_resource {
    target          = aws_cloudfront_function.trailing_slash
    override_during = plan
    values          = { arn = "arn:aws:cloudfront::000000000000:function/tl-dev-trailing-slash" }
  }

  assert {
    condition     = length(aws_cloudfront_distribution.site.ordered_cache_behavior) == 2
    error_message = "exactly two ordered cache behaviors must exist: the public countries path and the public coverage path"
  }
  assert {
    condition     = toset([for b in aws_cloudfront_distribution.site.ordered_cache_behavior : b.path_pattern]) == toset(["/v1/public/countries", "/v1/public/coverage"])
    error_message = "the ordered behaviors must be for exactly /v1/public/countries and /v1/public/coverage, never a wildcard or a wider /v1/* path"
  }
  assert {
    condition     = alltrue([for b in aws_cloudfront_distribution.site.ordered_cache_behavior : b.target_origin_id == "api"])
    error_message = "both behaviors must go to the api origin"
  }
  assert {
    condition     = one([for o in aws_cloudfront_distribution.site.origin : o.domain_name if o.origin_id == "api"]) == "api.dev.techlatam.dev"
    error_message = "the api origin must be the API's custom domain, not the default execute-api endpoint"
  }
  assert {
    condition     = one([for o in aws_cloudfront_distribution.site.origin : one(o.custom_origin_config).origin_protocol_policy if o.origin_id == "api"]) == "https-only"
    error_message = "the api origin must be https-only"
  }
  assert {
    condition     = one([for o in aws_cloudfront_distribution.site.origin : one(o.custom_origin_config).origin_ssl_protocols if o.origin_id == "api"]) == toset(["TLSv1.2"])
    error_message = "the api origin must speak TLSv1.2 only"
  }
  assert {
    condition     = toset([for o in aws_cloudfront_distribution.site.origin : o.origin_id]) == toset(["site-bucket", "api"])
    error_message = "the distribution must have exactly two origins: the bucket and the api"
  }
  assert {
    condition     = data.aws_cloudfront_cache_policy.caching_optimized.name == "Managed-CachingOptimized" && alltrue([for b in aws_cloudfront_distribution.site.ordered_cache_behavior : b.cache_policy_id == data.aws_cloudfront_cache_policy.caching_optimized.id])
    error_message = "the behavior must use AWS's managed CachingOptimized policy"
  }
  assert {
    condition     = alltrue([for b in aws_cloudfront_distribution.site.ordered_cache_behavior : b.allowed_methods == toset(["GET", "HEAD"]) && b.viewer_protocol_policy == "redirect-to-https"])
    error_message = "the behavior must allow GET and HEAD only and redirect to https"
  }
  assert {
    condition     = alltrue([for b in aws_cloudfront_distribution.site.ordered_cache_behavior : try(b.origin_request_policy_id, null) == null])
    error_message = "no origin request policy: forwarding viewer headers would send the dev gate's Authorization to the API and break Host"
  }
  assert {
    condition     = length(flatten([for o in aws_cloudfront_distribution.site.origin : o.origin_shield if o.origin_id == "api"])) == 0
    error_message = "no origin shield: it is a paid feature"
  }
  assert {
    condition     = alltrue([for b in aws_cloudfront_distribution.site.ordered_cache_behavior : one(b.function_association).function_arn == aws_cloudfront_function.trailing_slash.arn])
    error_message = "the behavior must carry the same viewer-request function as the site (the dev gate when basic_auth is set)"
  }
  assert {
    condition     = toset([for e in aws_cloudfront_distribution.site.custom_error_response : tostring(e.error_code) if e.error_caching_min_ttl == 0]) == toset(["500", "502", "503", "504"])
    error_message = "500, 502, 503 and 504 must have an error caching time of 0, so a failed API answer is never kept"
  }
  assert {
    condition     = length(regexall("connect-src 'self' https://api.dev.techlatam.dev https://mcp.dev.techlatam.dev https://tl-dev-auth.auth.us-east-2.amazoncognito.com;", aws_cloudfront_response_headers_policy.site.security_headers_config[0].content_security_policy[0].content_security_policy)) == 1
    error_message = "the CSP connect-src must be unchanged: the page calls its own address, so no new origin is allowed"
  }
}

run "no_api_origin_means_no_behavior_and_no_origin" {
  command = plan

  variables {
    name_prefix     = "tl-prod"
    public_hostname = "techlatam.dev"
    hosted_zone_id  = "Z2EXAMPLE00000B"

    api_domain_name           = "api.techlatam.dev"
    api_origin_domain         = null
    api_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"
    mcp_domain_name           = "mcp.techlatam.dev"
    cognito_domain_name       = "auth.techlatam.dev"
    mcp_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/99999999-9999-9999-9999-999999999999"
      domain_validation_options = [{
        domain_name           = "techlatam.dev"
        resource_record_name  = "_fixture-site.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  assert {
    condition     = length(aws_cloudfront_distribution.site.ordered_cache_behavior) == 0 && toset([for o in aws_cloudfront_distribution.site.origin : o.origin_id]) == toset(["site-bucket"])
    error_message = "with api_origin_domain null the distribution must be the bucket alone: no ordered behavior, one origin"
  }
  assert {
    condition     = length([for e in aws_cloudfront_distribution.site.custom_error_response : e if e.error_code >= 500]) == 0
    error_message = "with no api origin there are no 5xx error responses"
  }
}

run "api_origin_must_be_a_hostname" {
  command = plan

  variables {
    name_prefix     = "tl-prod"
    public_hostname = "techlatam.dev"
    hosted_zone_id  = "Z2EXAMPLE00000B"

    api_domain_name           = "api.techlatam.dev"
    api_origin_domain         = "https://api.techlatam.dev/v1"
    api_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    api_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"
    mcp_domain_name           = "mcp.techlatam.dev"
    cognito_domain_name       = "auth.techlatam.dev"
    mcp_target_domain_name    = "d-prodfixture.execute-api.us-east-2.amazonaws.com"
    mcp_target_hosted_zone_id = "Z2EXAMPLEREGIONAL2"

    api_certificate_validation_records = {}
  }

  override_resource {
    target          = aws_acm_certificate.site
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/66666666-6666-6666-6666-666666666666"
      domain_validation_options = [{
        domain_name           = "techlatam.dev"
        resource_record_name  = "_fixture-site.techlatam.dev."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  expect_failures = [var.api_origin_domain]
}

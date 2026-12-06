# site_csp.tftest.hcl — the site's Content-Security-Policy names this
# environment's Cognito hosted domain, proved with mocked providers and
# `command = plan` only: no credential, no state, no AWS or Neon call.
#
# connect-src must end with https://<module.auth.hosted_domain> (the auth
# module's output, never a literal) and the policy must hold no wildcard.
# The mocks and fake ids are the same ones root.tftest.hcl uses.
# Setup: `terraform init -backend=false`, then `terraform test`.

mock_provider "aws" {}
mock_provider "aws" {
  alias = "us_east_1"
}
mock_provider "neon" {}

variables {
  public_hostname   = "dev.example.test"
  hosted_zone_id    = "ZEXAMPLE"
  alert_email       = "alerts@example.test"
  neon_project_id   = "example-project-00000000"
  neon_branch_id    = "example-branch-00000000"
  neon_endpoint_id  = "example-endpoint-00000000"
  github_repository = "example-owner/example-repo"
  settings_repo     = "example-owner/example-settings"
}

override_resource {
  target = module.data.neon_project.this
  values = { id = "example-project-00000000" }
}
override_resource {
  target = module.data.neon_branch.this
  values = { id = "example-branch-00000000" }
}
override_resource {
  target = module.data.neon_endpoint.this
  values = { id = "example-endpoint-00000000" }
}
override_data {
  target = module.data.data.aws_caller_identity.current
  values = { account_id = "000000000000" }
}
override_data {
  target = module.data.data.aws_region.current
  values = { region = "us-east-2" }
}
override_resource {
  target          = module.site.aws_acm_certificate.site
  override_during = plan
  values = {
    arn = "arn:aws:acm:us-east-2:000000000000:certificate/00000000-0000-0000-0000-00000000000a"
    domain_validation_options = [
      {
        domain_name           = "dev.example.test"
        resource_record_name  = "_a.dev.example.test."
        resource_record_type  = "CNAME"
        resource_record_value = "_b.example.test."
      },
    ]
  }
}
override_resource {
  target          = module.api.aws_acm_certificate.gateway
  override_during = plan
  values = {
    arn = "arn:aws:acm:us-east-2:000000000000:certificate/00000000-0000-0000-0000-00000000000b"
    domain_validation_options = [
      {
        domain_name           = "api.dev.example.test"
        resource_record_name  = "_a.api.dev.example.test."
        resource_record_type  = "CNAME"
        resource_record_value = "_b.example.test."
      },
      {
        domain_name           = "mcp.dev.example.test"
        resource_record_name  = "_a.mcp.dev.example.test."
        resource_record_type  = "CNAME"
        resource_record_value = "_b.example.test."
      },
    ]
  }
}
override_resource {
  target          = module.api.aws_cloudwatch_log_group.api
  override_during = plan
  values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
}
override_resource {
  target          = module.api.aws_cloudwatch_log_group.mcp
  override_during = plan
  values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
}

# Fake Cognito ids, known at plan time, so the api settings can be compared
# against the auth module's outputs (never a real pool or client id).
override_resource {
  target          = module.auth.aws_cognito_user_pool.this
  override_during = plan
  values = {
    id  = "us-east-2_ExamplePooldev"
    arn = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/us-east-2_ExamplePooldev"
  }
}
override_resource {
  target          = module.auth.aws_cognito_user_pool_client.web
  override_during = plan
  values          = { id = "example-client-id-dev" }
}

run "site_csp" {
  command = plan

  assert {
    condition     = endswith(one([for d in split("; ", module.site.content_security_policy) : d if startswith(d, "connect-src ")]), " https://${module.auth.hosted_domain}") && module.auth.hosted_domain != ""
    error_message = "the site CSP connect-src must end with https://<module.auth.hosted_domain>"
  }

  assert {
    condition     = !strcontains(module.site.content_security_policy, "*")
    error_message = "the site CSP must contain no wildcard"
  }
}

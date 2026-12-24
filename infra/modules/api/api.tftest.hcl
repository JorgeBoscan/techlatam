# api.tftest.hcl — behavioural assertions with no credential and no real
# AWS state (research.md R2): throttling, concurrency, the ignore_changes
# scope, the layer publisher check, the no-VPC absence, the per-route
# throttle's dynamic block, the access-log format's forbidden keys, the
# environment-variable merge precedence, the regional certificate and its
# provider, the two custom domains and their API mappings, the default
# endpoint's input/default, and the CORS configuration (research R5,
# superseded 2026-11-30) — covering what this module's requirements name
# and what no offline command otherwise catches (T014).
#
# Mocked values are obviously fake (reserved example AWS account ids, a
# made-up VPC/subnet/security-group id) so this file carries nothing
# private (C-005). `mock_provider "aws" {}` mocks every AWS call; the
# `hashicorp/archive` provider is NOT mocked — data.archive_file.placeholder
# really zips the committed placeholder/bootstrap file on disk, which
# needs no credential and touches no network (research R2 still holds).

mock_provider "aws" {}

# A base fixture shared (by copy) across most runs below, representative
# of dev-sized inputs.
variables {
  name_prefix                        = "tl-dev"
  tags                               = { environment = "dev", mission = "v0-07-aws-deployment" }
  throttling_rate_limit              = 10
  throttling_burst_limit             = 5
  mcp_route_throttling_rate_limit    = null
  mcp_route_throttling_burst_limit   = null
  access_log_retention_in_days       = 14
  web_adapter_layer_arn              = "arn:aws:lambda:us-east-2:753240598075:layer:LambdaAdapterLayerArm64:30"
  api_port                           = 8080
  api_memory_size                    = 256
  api_timeout                        = 10
  api_reserved_concurrent_executions = 2
  api_log_retention_in_days          = 14
  api_parameter_arns                 = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
  api_kms_key_arn                    = null
  api_environment_variables          = { ENVIRONMENT = "dev" }
  mcp_port                           = 8081
  mcp_memory_size                    = 256
  mcp_timeout                        = 10
  mcp_reserved_concurrent_executions = 1
  mcp_log_retention_in_days          = 14
  mcp_parameter_arns                 = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
  mcp_kms_key_arn                    = null
  mcp_environment_variables          = { ENVIRONMENT = "dev" }
  disable_default_endpoint           = false
  cors_allowed_origins               = ["https://dev.techlatam.example"]
  cors_allow_credentials             = false
  cors_allowed_methods               = ["GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"]
  cors_allowed_headers               = ["authorization", "content-type"]
  api_domain_name                    = "api.dev.techlatam.example"
  mcp_domain_name                    = "mcp.dev.techlatam.example"
  settings_repo                      = "example-owner/example-settings"
  settings_ref                       = "main"
  settings_token_parameter_name      = "/techlatam/dev/settings/github_token"
  cognito_user_pool_arn              = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/us-east-2_EXAMPLE"
  ingest_function_arn                = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest"
  ingest_function_name               = "tl-dev-ingest"
}

# --- Throttling (FR-003, NFR-003) -----------------------------------------
# Group 1: dev-sized fixture. Group 2 (below) repeats with entirely
# different numbers, proving the assertion reads the input, not a constant
# that happens to match this one fixture (acceptance-criteria-non-vacuity).

run "dev_fixture" {
  command = plan

  assert {
    condition     = aws_apigatewayv2_stage.this.default_route_settings[0].throttling_rate_limit == var.throttling_rate_limit
    error_message = "stage throttling_rate_limit must come from var.throttling_rate_limit, never a literal"
  }
  assert {
    condition     = aws_apigatewayv2_stage.this.default_route_settings[0].throttling_burst_limit == var.throttling_burst_limit
    error_message = "stage throttling_burst_limit must come from var.throttling_burst_limit, never a literal"
  }
  assert {
    condition     = aws_lambda_function.api.reserved_concurrent_executions == var.api_reserved_concurrent_executions
    error_message = "api reserved_concurrent_executions must come from var.api_reserved_concurrent_executions, never a literal"
  }
  assert {
    condition     = aws_lambda_function.mcp.reserved_concurrent_executions == var.mcp_reserved_concurrent_executions
    error_message = "mcp reserved_concurrent_executions must come from var.mcp_reserved_concurrent_executions, never a literal"
  }
  assert {
    condition     = length(setintersection(keys(jsondecode(aws_apigatewayv2_stage.this.access_log_settings[0].format)), ["body", "headers", "queryString", "requestBody", "identity"])) == 0
    error_message = "access-log format must not carry body, headers, identity or query string — charter guardrail, about to be copied into WP04"
  }
}

run "prod_fixture_control" {
  command = plan

  variables {
    name_prefix                        = "tl-prod"
    tags                               = { environment = "prod", mission = "v0-07-aws-deployment" }
    throttling_rate_limit              = 20
    throttling_burst_limit             = 10
    access_log_retention_in_days       = 30
    api_memory_size                    = 512
    api_timeout                        = 15
    api_reserved_concurrent_executions = 10
    api_log_retention_in_days          = 30
    mcp_memory_size                    = 512
    mcp_timeout                        = 15
    mcp_reserved_concurrent_executions = 5
    mcp_log_retention_in_days          = 30
  }

  assert {
    condition     = aws_apigatewayv2_stage.this.default_route_settings[0].throttling_rate_limit == 20
    error_message = "a hardcoded throttling_rate_limit would fail this control (different fixture, different expected value)"
  }
  assert {
    condition     = aws_apigatewayv2_stage.this.default_route_settings[0].throttling_burst_limit == 10
    error_message = "a hardcoded throttling_burst_limit would fail this control"
  }
  assert {
    condition     = aws_lambda_function.api.reserved_concurrent_executions == 10
    error_message = "a hardcoded api reserved_concurrent_executions would fail this control"
  }
  assert {
    condition     = aws_lambda_function.mcp.reserved_concurrent_executions == 5
    error_message = "a hardcoded mcp reserved_concurrent_executions would fail this control"
  }
}

# --- No reservation: -1 is accepted, any other negative is not -------------
# Dev's temporary exception (docs/DECISIONS.md, 2026-12-03).

run "api_no_reservation_accepted" {
  command = plan

  variables {
    api_reserved_concurrent_executions = -1
  }

  assert {
    condition     = aws_lambda_function.api.reserved_concurrent_executions == -1
    error_message = "-1 (no reservation) must reach the api function unchanged"
  }
}

run "api_other_negative_rejected" {
  command = plan

  variables {
    api_reserved_concurrent_executions = -2
  }

  expect_failures = [
    var.api_reserved_concurrent_executions,
  ]
}

run "mcp_no_reservation_accepted" {
  command = plan

  variables {
    mcp_reserved_concurrent_executions = -1
  }

  assert {
    condition     = aws_lambda_function.mcp.reserved_concurrent_executions == -1
    error_message = "-1 (no reservation) must reach the mcp function unchanged"
  }
}

run "mcp_other_negative_rejected" {
  command = plan

  variables {
    mcp_reserved_concurrent_executions = -2
  }

  expect_failures = [
    var.mcp_reserved_concurrent_executions,
  ]
}

# --- GET /healthz reaches the api function ---------------------------------
# Found by the first dev apply: without this route the gateway answered 404
# itself. The route, its integration and its invoke permission are checked
# together, because any one missing breaks the deploy health check.

run "healthz_reaches_api" {
  command = plan

  override_resource {
    target          = aws_apigatewayv2_api.this
    override_during = plan
    values = {
      execution_arn = "arn:aws:execute-api:us-east-2:000000000000:fakeapi"
    }
  }
  override_resource {
    target          = aws_apigatewayv2_integration.api
    override_during = plan
    values          = { id = "fake-api-integration" }
  }
  override_resource {
    target          = aws_apigatewayv2_integration.mcp
    override_during = plan
    values          = { id = "fake-mcp-integration" }
  }

  assert {
    condition     = aws_apigatewayv2_route.healthz.route_key == "GET /healthz"
    error_message = "GET /healthz must be routed at the root, where the contract and both deploy workflows expect it"
  }
  assert {
    condition     = aws_apigatewayv2_route.healthz.target == "integrations/fake-api-integration"
    error_message = "GET /healthz must go to the api function, not mcp"
  }
  assert {
    condition     = aws_lambda_permission.healthz.source_arn == "arn:aws:execute-api:us-east-2:000000000000:fakeapi/$default/GET/healthz"
    error_message = "API Gateway must be allowed to invoke the api function for GET /healthz, and the grant must cover nothing else"
  }
  assert {
    condition     = aws_lambda_permission.healthz.function_name == aws_lambda_function.api.function_name
    error_message = "the healthz permission must be on the api function"
  }
  assert {
    condition     = length([for rs in aws_apigatewayv2_stage.this.route_settings : rs if rs.route_key == "GET /healthz"]) == 0
    error_message = "healthz must have no route override, so the stage's default throttling applies to it"
  }
}

# --- OAuth discovery routes (v0-23) ----------------------------------------
# The authorization-server document is served by api, the two protected-resource
# documents by mcp; each has its own invoke permission on the right function.

run "oauth_well_known_routes_reach_the_right_function" {
  command = plan

  override_resource {
    target          = aws_apigatewayv2_api.this
    override_during = plan
    values = {
      execution_arn = "arn:aws:execute-api:us-east-2:000000000000:fakeapi"
    }
  }
  override_resource {
    target          = aws_apigatewayv2_integration.api
    override_during = plan
    values          = { id = "fake-api-integration" }
  }
  override_resource {
    target          = aws_apigatewayv2_integration.mcp
    override_during = plan
    values          = { id = "fake-mcp-integration" }
  }

  assert {
    condition     = aws_apigatewayv2_route.oauth_authorization_server.route_key == "GET /.well-known/oauth-authorization-server"
    error_message = "the authorization-server document must be a GET at the root well-known path"
  }
  assert {
    condition     = aws_apigatewayv2_route.oauth_authorization_server.target == "integrations/fake-api-integration"
    error_message = "the authorization-server document must go to the api function (the issuer is the API URL)"
  }
  assert {
    condition     = aws_apigatewayv2_route.oauth_protected_resource.route_key == "GET /.well-known/oauth-protected-resource"
    error_message = "the protected-resource document must be a GET at the root well-known path"
  }
  assert {
    condition     = aws_apigatewayv2_route.oauth_protected_resource.target == "integrations/fake-mcp-integration"
    error_message = "the protected-resource document must go to the mcp function"
  }
  assert {
    condition     = aws_apigatewayv2_route.oauth_protected_resource_path.route_key == "GET /.well-known/oauth-protected-resource/{proxy+}"
    error_message = "clients try /.well-known/oauth-protected-resource/mcp first, so the path form must be routed"
  }
  assert {
    condition     = aws_apigatewayv2_route.oauth_protected_resource_path.target == "integrations/fake-mcp-integration"
    error_message = "the path form of the protected-resource document must go to the mcp function"
  }
  assert {
    condition = alltrue([
      aws_apigatewayv2_route.oauth_authorization_server.authorizer_id == null,
      aws_apigatewayv2_route.oauth_protected_resource.authorizer_id == null,
      aws_apigatewayv2_route.oauth_protected_resource_path.authorizer_id == null,
    ])
    error_message = "the discovery documents are public by spec: no authorizer"
  }
  assert {
    condition = alltrue([
      aws_lambda_permission.oauth_authorization_server.function_name == aws_lambda_function.api.function_name,
      aws_lambda_permission.oauth_protected_resource.function_name == aws_lambda_function.mcp.function_name,
      aws_lambda_permission.oauth_protected_resource_path.function_name == aws_lambda_function.mcp.function_name,
    ])
    error_message = "each discovery route's invoke permission must be on the function that serves it"
  }
  assert {
    condition = alltrue([
      aws_lambda_permission.oauth_authorization_server.source_arn == "arn:aws:execute-api:us-east-2:000000000000:fakeapi/$default/GET/.well-known/oauth-authorization-server",
      aws_lambda_permission.oauth_protected_resource.source_arn == "arn:aws:execute-api:us-east-2:000000000000:fakeapi/$default/GET/.well-known/oauth-protected-resource",
      aws_lambda_permission.oauth_protected_resource_path.source_arn == "arn:aws:execute-api:us-east-2:000000000000:fakeapi/$default/GET/.well-known/oauth-protected-resource/*",
    ])
    error_message = "each grant must cover only its own route's method and path"
  }
}

# --- Per-route throttling for /mcp (T009 step 4) ---------------------------
# Every other run in this file leaves both mcp_route_throttling_* inputs
# null, so the dynamic "route_settings" block in main.tf never actually
# renders in any of them — the module's only conditional resource shape
# was untested. This run sets both and asserts the block appears, scoped
# to the mcp route, with the given values; it is paired with every run
# above as the negative control (null -> no route_settings block at all).

run "mcp_route_throttling_renders" {
  command = plan

  variables {
    mcp_route_throttling_rate_limit  = 3
    mcp_route_throttling_burst_limit = 2
  }

  assert {
    condition     = length([for rs in aws_apigatewayv2_stage.this.route_settings : rs if rs.route_key == "ANY /mcp"]) == 1
    error_message = "setting both mcp_route_throttling_* inputs must render exactly one mcp route_settings block (the dynamic block in main.tf)"
  }
  assert {
    # route_settings is a set of objects (no addressable index) — pull the
    # mcp element out with a for expression instead.
    condition     = one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_rate_limit if rs.route_key == "ANY /mcp"]) == 3
    error_message = "the rendered route_settings block must carry mcp_route_throttling_rate_limit's value"
  }
  assert {
    condition     = one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_burst_limit if rs.route_key == "ANY /mcp"]) == 2
    error_message = "the rendered route_settings block must carry mcp_route_throttling_burst_limit's value"
  }
}

run "mcp_route_throttling_absent_by_default" {
  command = plan

  assert {
    condition     = length([for rs in aws_apigatewayv2_stage.this.route_settings : rs if rs.route_key == "ANY /mcp"]) == 0
    error_message = "positive control: with both mcp_route_throttling_* inputs left null (the base fixture), the dynamic block must render no mcp block — otherwise the run above is not actually testing the conditional"
  }
}

# --- ANY /v1/public/countries has its own route and its own throttle (v1-64) ---
# That no other route in the module matches this path (or the coverage one) is checked over every route resource by
# scripts/check-api-routes.py, run by offline-checks.sh; a test run here cannot list resources.
# The route is more specific than ANY /v1/{proxy+}, so it wins, and the stage throttles it alone. Removing the
# route_settings block in main.tf, or the route, makes this run go red.

run "public_countries_route_has_its_own_throttle" {
  command = plan

  assert {
    condition     = aws_apigatewayv2_route.public_countries.route_key == "ANY /v1/public/countries"
    error_message = "the public countries route must be ANY /v1/public/countries, so no method falls to ANY /v1/{proxy+}"
  }
  assert {
    condition     = one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_rate_limit if rs.route_key == "ANY /v1/public/countries"]) == 1
    error_message = "the countries route must carry its own rate limit (default 1 req/s), not the stage default"
  }
  assert {
    condition     = one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_burst_limit if rs.route_key == "ANY /v1/public/countries"]) == 5
    error_message = "the countries route must carry its own burst limit (default 5)"
  }
  assert {
    condition     = split(" ", aws_apigatewayv2_route.public_countries.route_key)[0] == "ANY"
    error_message = "the countries route's method must be ANY: HEAD, POST and the rest must not reach the 10/20 proxy route"
  }
}

run "public_countries_throttle_comes_from_the_variables" {
  command = plan

  variables {
    countries_route_throttling_rate_limit  = 2
    countries_route_throttling_burst_limit = 9
  }

  assert {
    condition     = one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_rate_limit if rs.route_key == "ANY /v1/public/countries"]) == 2 && one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_burst_limit if rs.route_key == "ANY /v1/public/countries"]) == 9
    error_message = "the countries route's throttle must follow its two variables"
  }
}

# --- ANY /v1/public/coverage has its own route and its own throttle (v1-67) ---
# The same shape as the countries route. Removing the route_settings block in main.tf, or the route, makes this run red.

run "public_coverage_route_has_its_own_throttle" {
  command = plan

  assert {
    condition     = aws_apigatewayv2_route.public_coverage.route_key == "ANY /v1/public/coverage"
    error_message = "the public coverage route must be ANY /v1/public/coverage, so no method falls to ANY /v1/{proxy+}"
  }
  assert {
    condition     = one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_rate_limit if rs.route_key == "ANY /v1/public/coverage"]) == 1
    error_message = "the coverage route must carry its own rate limit (default 1 req/s), not the stage default"
  }
  assert {
    condition     = one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_burst_limit if rs.route_key == "ANY /v1/public/coverage"]) == 5
    error_message = "the coverage route must carry its own burst limit (default 5)"
  }
}

run "public_coverage_throttle_comes_from_the_variables" {
  command = plan

  variables {
    coverage_route_throttling_rate_limit  = 2
    coverage_route_throttling_burst_limit = 9
  }

  assert {
    condition     = one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_rate_limit if rs.route_key == "ANY /v1/public/coverage"]) == 2 && one([for rs in aws_apigatewayv2_stage.this.route_settings : rs.throttling_burst_limit if rs.route_key == "ANY /v1/public/coverage"]) == 9
    error_message = "the coverage route's throttle must follow its two variables"
  }
}

run "public_coverage_throttle_must_be_positive" {
  command = plan

  variables {
    coverage_route_throttling_rate_limit = 0
  }

  expect_failures = [var.coverage_route_throttling_rate_limit]
}

run "public_countries_throttle_must_be_positive" {
  command = plan

  variables {
    countries_route_throttling_rate_limit = 0
  }

  expect_failures = [var.countries_route_throttling_rate_limit]
}

# --- Environment variable precedence (functions.tf merge()) ----------------
# Review caught functions.tf merging the caller's extra env vars AFTER the
# adapter's own port keys, so the caller's map won (Terraform's merge() lets
# the later map win on a key collision) — the exact opposite of
# variables.tf's documented "cannot override" contract. This run passes a
# caller value for every module-owned key and asserts the module's own
# values survive. Swap functions.tf's merge() argument order back to
# reproduce the bug and this run goes red.
#
# MCP_URL is no longer module-owned: the caller passes the public address
# (the server reads only its hostname), so a caller's MCP_URL passes through.

run "module_env_vars_win_precedence" {
  command = plan

  variables {
    api_environment_variables = { ENVIRONMENT = "dev", API_PORT = "9999", AWS_LWA_PORT = "9999" }
    mcp_environment_variables = { ENVIRONMENT = "dev", MCP_PORT = "9999", AWS_LWA_PORT = "9999", MCP_URL = "https://mcp.example.test/mcp" }
  }

  assert {
    condition     = aws_lambda_function.api.environment[0].variables["API_PORT"] == tostring(var.api_port)
    error_message = "a caller-supplied API_PORT must NOT win over the module's own var.api_port — the adapter and the server would desync"
  }
  assert {
    condition     = aws_lambda_function.api.environment[0].variables["AWS_LWA_PORT"] == tostring(var.api_port)
    error_message = "a caller-supplied AWS_LWA_PORT must NOT win over the module's own var.api_port"
  }
  assert {
    condition     = aws_lambda_function.mcp.environment[0].variables["MCP_PORT"] == tostring(var.mcp_port)
    error_message = "a caller-supplied MCP_PORT must NOT win over the module's own var.mcp_port — the adapter and the server would desync"
  }
  assert {
    condition     = aws_lambda_function.mcp.environment[0].variables["AWS_LWA_PORT"] == tostring(var.mcp_port)
    error_message = "a caller-supplied AWS_LWA_PORT must NOT win over the module's own var.mcp_port"
  }
  assert {
    condition     = aws_lambda_function.mcp.environment[0].variables["MCP_URL"] == "https://mcp.example.test/mcp"
    error_message = "MCP_URL is the caller's public address: the module must not force a loopback value over it"
  }
  assert {
    condition     = aws_lambda_function.api.environment[0].variables["ENVIRONMENT"] == "dev"
    error_message = "sanity companion: a caller key that is NOT module-owned must still pass through, so the assertions above are not vacuously true because the module simply drops every caller key"
  }
}

run "mcp_gets_no_url_unless_the_caller_passes_one" {
  command = plan

  variables {
    mcp_environment_variables = {}
  }

  assert {
    condition     = !contains(keys(aws_lambda_function.mcp.environment[0].variables), "MCP_URL")
    error_message = "the module must not invent an MCP_URL: it no longer forces a loopback address"
  }
  assert {
    condition     = aws_lambda_function.mcp.environment[0].variables["MCP_PORT"] == "8081" && aws_lambda_function.mcp.environment[0].variables["AWS_LWA_PORT"] == "8081"
    error_message = "MCP_PORT and AWS_LWA_PORT must both be var.mcp_port"
  }
}

# --- The mcp role's parameter statement is exactly its one ARN ---

run "mcp_ssm_grant_is_the_one_parameter_arn" {
  command = plan

  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition     = flatten([for st in jsondecode(output.mcp_policy).Statement : st.Resource if st.Sid == "ReadOwnParameters"]) == ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
    error_message = "the mcp ssm statement must name exactly the one parameter ARN, never a wildcard"
  }

  assert {
    condition     = !anytrue([for st in jsondecode(output.mcp_policy).Statement : st.Sid == "DecryptOwnParameters" || (st.Sid == "ReadOwnParameters" && can(regex("[*]", jsonencode(st.Resource))))])
    error_message = "the mcp role must have no wildcard in its ssm resource and no kms:Decrypt when mcp_kms_key_arn is null"
  }
}

# --- The parameter statement is left out when a list is empty ----------------
# An IAM statement with an empty Resource is invalid, and a role that reads
# no parameter should not carry the statement at all. The policy text is read
# through the module's outputs, with the log group ARN overridden because the
# mocked provider leaves it unknown at plan.

run "empty_parameter_lists_drop_the_statement" {
  command = plan

  variables {
    api_parameter_arns = []
    mcp_parameter_arns = []
  }

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.api
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition = jsonencode(jsondecode(output.api_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api:*"
      },
      {
        Sid      = "ReadSettingsToken"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/settings/github_token"
      },
      {
        Sid      = "DeleteOwnCognitoUser"
        Effect   = "Allow"
        Action   = ["cognito-idp:AdminUserGlobalSignOut", "cognito-idp:AdminDeleteUser"]
        Resource = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/us-east-2_EXAMPLE"
      },
    ])
    error_message = "with an empty api_parameter_arns the api role must hold only its own log group and the settings token read (no empty-Resource statement); got ${jsonencode(jsondecode(output.api_policy).Statement)}"
  }
  assert {
    condition = jsonencode(jsondecode(output.mcp_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp:*"
      },
    ])
    error_message = "with an empty mcp_parameter_arns the mcp role must hold only its own log group (no empty-Resource statement); got ${jsonencode(jsondecode(output.mcp_policy).Statement)}"
  }
}

run "api_list_only_keeps_its_statement_and_mcp_drops_it" {
  command = plan

  variables {
    mcp_parameter_arns = []
  }

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.api
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition = jsonencode(jsondecode(output.api_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api:*"
      },
      {
        Sid      = "ReadSettingsToken"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/settings/github_token"
      },
      {
        Sid      = "DeleteOwnCognitoUser"
        Effect   = "Allow"
        Action   = ["cognito-idp:AdminUserGlobalSignOut", "cognito-idp:AdminDeleteUser"]
        Resource = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/us-east-2_EXAMPLE"
      },
      {
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
      },
    ])
    error_message = "a non-empty api_parameter_arns must give the api role exactly: its log group, the settings token read, and read of that one ARN; got ${jsonencode(jsondecode(output.api_policy).Statement)}"
  }
  assert {
    condition = jsonencode(jsondecode(output.mcp_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp:*"
      },
    ])
    error_message = "an empty mcp_parameter_arns must leave mcp with only its log group even while api keeps its own statement; got ${jsonencode(jsondecode(output.mcp_policy).Statement)}"
  }
}

run "both_lists_set_keep_both_statements" {
  command = plan

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.api
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition = jsonencode(jsondecode(output.api_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api:*"
      },
      {
        Sid      = "ReadSettingsToken"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/settings/github_token"
      },
      {
        Sid      = "DeleteOwnCognitoUser"
        Effect   = "Allow"
        Action   = ["cognito-idp:AdminUserGlobalSignOut", "cognito-idp:AdminDeleteUser"]
        Resource = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/us-east-2_EXAMPLE"
      },
      {
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
      },
    ])
    error_message = "control: with the base fixture, the api role must hold exactly its log group, the settings token read and the read of its ARN; got ${jsonencode(jsondecode(output.api_policy).Statement)}"
  }
  assert {
    condition = jsonencode(jsondecode(output.mcp_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp:*"
      },
      {
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
      },
    ])
    error_message = "control: with the base fixture, the mcp role must hold exactly its log group, the settings token read and the read of its ARN; got ${jsonencode(jsondecode(output.mcp_policy).Statement)}"
  }
}

# With a KMS key set, each role gets its decrypt statement, scoped to that
# key, after the parameter statement. Not set by either environment today.
run "kms_keys_add_a_scoped_decrypt_statement" {
  command = plan

  variables {
    api_kms_key_arn = "arn:aws:kms:us-east-2:000000000000:key/00000000-0000-0000-0000-00000000000d"
    mcp_kms_key_arn = "arn:aws:kms:us-east-2:000000000000:key/00000000-0000-0000-0000-00000000000e"
  }

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.api
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition = jsonencode(jsondecode(output.api_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api:*"
      },
      {
        Sid      = "ReadSettingsToken"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/settings/github_token"
      },
      {
        Sid      = "DeleteOwnCognitoUser"
        Effect   = "Allow"
        Action   = ["cognito-idp:AdminUserGlobalSignOut", "cognito-idp:AdminDeleteUser"]
        Resource = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/us-east-2_EXAMPLE"
      },
      {
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
      },
      {
        Sid      = "DecryptOwnParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = "arn:aws:kms:us-east-2:000000000000:key/00000000-0000-0000-0000-00000000000d"
      },
    ])
    error_message = "api_kms_key_arn must add exactly one kms:Decrypt statement on that key; got ${jsonencode(jsondecode(output.api_policy).Statement)}"
  }
  assert {
    condition = jsonencode(jsondecode(output.mcp_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp:*"
      },
      {
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
      },
      {
        Sid      = "DecryptOwnParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = "arn:aws:kms:us-east-2:000000000000:key/00000000-0000-0000-0000-00000000000e"
      },
    ])
    error_message = "mcp_kms_key_arn must add exactly one kms:Decrypt statement on that key; got ${jsonencode(jsondecode(output.mcp_policy).Statement)}"
  }
}

# --- No VPC (C-004) ---------------------------------------------------------
# Neither function declares vpc_config, paired with a sanity companion
# proving length() on this exact resource type can see a populated list
# (architectures, genuinely configured with one element) rather than
# always returning 0 regardless of what it is asked to measure.
#
# `override_resource` cannot be used to fake a populated vpc_config here:
# tried by hand, and confirmed not to work — vpc_config is an optional,
# non-computed block that the configuration never declares, so Terraform
# core resolves it to an empty list before the (mocked) provider is ever
# consulted, and no override reaches a value core has already decided.
# That is also exactly why the real assertion below is trustworthy: an
# empty vpc_config here reflects main.tf/functions.tf never declaring the
# block, not a mocking artifact.

run "no_vpc_config" {
  command = plan

  assert {
    condition     = length(aws_lambda_function.api.vpc_config) == 0
    error_message = "api function must declare no vpc_config at all (C-004, ARCHITECTURE §1) — no VPC by design"
  }
  assert {
    condition     = length(aws_lambda_function.mcp.vpc_config) == 0
    error_message = "mcp function must declare no vpc_config at all (C-004, ARCHITECTURE §1) — no VPC by design"
  }
  assert {
    condition     = length(aws_lambda_function.api.architectures) == 1
    error_message = "sanity companion: length() must see the genuinely configured, non-empty architectures list on this same resource type, so the vpc_config assertions above are not vacuously true for every list attribute"
  }
}

# --- Layer publisher (research R4) -----------------------------------------
# The positive control is every other run in this file: all of them use
# the real AWS-published account (753240598075) and plan successfully.
# This run is the negative control: a look-alike ARN in another account
# must fail validation, not merely be ignored.

run "layer_publisher_rejects_wrong_account" {
  command = plan

  variables {
    web_adapter_layer_arn = "arn:aws:lambda:us-east-2:111111111111:layer:LambdaAdapterLayerArm64:30"
  }

  expect_failures = [
    var.web_adapter_layer_arn,
  ]
}

# --- Ignore scope (FR-016) — both halves on one fixture --------------------
# "ignore_scope_setup" applies the base fixture, producing a prior state.
# "ignore_scope_change" then plans with every configuration attribute
# changed (memory, timeout, concurrency, layer version, environment) AND
# the archive_file data source overridden to a different, fake "new code"
# value. In one run block, over that one fixture:
#   - the configuration attributes must plan to their NEW values (not
#     ignored — a real change would apply);
#   - filename/source_code_hash must plan to their OLD (applied) values,
#     never the fake override (ignored — a code deploy is not drift).
# One assertion without the other is vacuous (`ignore_changes = all`
# passes the second half trivially); this run requires both to pass.

# --- Account deletion's Cognito grant (v0-19, outbound exception 3) -------
# Exactly two actions, on exactly the one pool ARN (never "*"), on the api role
# only; the mcp role is unchanged. A wildcard or a malformed ARN is refused.

run "cognito_grant_is_two_actions_on_the_one_pool" {
  command = plan

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.api
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition     = length([for st in jsondecode(output.api_policy).Statement : st if try(contains(st.Action, "cognito-idp:AdminDeleteUser"), false)]) == 1
    error_message = "the api role must have exactly one statement granting cognito-idp:AdminDeleteUser"
  }
  assert {
    condition     = toset(flatten([for st in jsondecode(output.api_policy).Statement : st.Action if startswith(st.Sid, "DeleteOwnCognito")])) == toset(["cognito-idp:AdminUserGlobalSignOut", "cognito-idp:AdminDeleteUser"]) && length(flatten([for st in jsondecode(output.api_policy).Statement : st.Action if startswith(st.Sid, "DeleteOwnCognito")])) == 2
    error_message = "the Cognito statement must allow exactly AdminUserGlobalSignOut and AdminDeleteUser, no more"
  }
  assert {
    condition     = [for st in jsondecode(output.api_policy).Statement : st.Resource if st.Sid == "DeleteOwnCognitoUser"] == [var.cognito_user_pool_arn] && var.cognito_user_pool_arn != "*"
    error_message = "the Cognito statement's resource must be exactly var.cognito_user_pool_arn, a single string and not \"*\""
  }
  assert {
    condition     = !strcontains(output.mcp_policy, "cognito-idp")
    error_message = "the mcp role must get no Cognito permission"
  }
}

run "cognito_pool_arn_must_not_be_a_wildcard" {
  command = plan

  variables {
    cognito_user_pool_arn = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/*"
  }

  expect_failures = [
    var.cognito_user_pool_arn,
  ]
}

run "cognito_pool_arn_must_be_a_cognito_arn" {
  command = plan

  variables {
    cognito_user_pool_arn = "*"
  }

  expect_failures = [
    var.cognito_user_pool_arn,
  ]
}

# --- This month's AWS spend (v0-21, outbound exception 4) -------------------
# One read-only action, on exactly one budget's ARN (never "*"), on the api role only;
# the function gets the budget's name and the account id, both or neither.

run "budget_grant_is_one_read_on_the_one_budget" {
  command = plan

  variables {
    budget_name = "tl-dev-budget-10-20261206"
  }

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.api
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition = jsonencode([for st in jsondecode(output.api_policy).Statement : st if st.Sid == "ReadOwnBudget"]) == jsonencode([
      {
        Sid      = "ReadOwnBudget"
        Effect   = "Allow"
        Action   = ["budgets:ViewBudget"]
        Resource = "arn:aws:budgets::000000000000:budget/tl-dev-budget-10-20261206"
      },
    ])
    error_message = "the api role must have exactly one ReadOwnBudget statement: budgets:ViewBudget on the one budget ARN; got ${output.api_policy}"
  }
  assert {
    condition     = !strcontains(output.mcp_policy, "budgets:")
    error_message = "the mcp role must get no Budgets permission"
  }
  assert {
    condition     = output.api_environment_variables["AWS_BUDGET_NAME"] == "tl-dev-budget-10-20261206" && output.api_environment_variables["AWS_ACCOUNT_ID"] == "000000000000"
    error_message = "the api function must get the budget name and the account id together"
  }
  assert {
    condition     = !contains(keys(output.mcp_environment_variables), "AWS_BUDGET_NAME")
    error_message = "the mcp function must get no budget setting"
  }
}

run "no_budget_means_no_grant_and_no_env" {
  command = plan

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.api
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition     = !strcontains(output.api_policy, "budgets:")
    error_message = "with no budget the api role must get no Budgets permission"
  }
  assert {
    condition     = !contains(keys(output.api_environment_variables), "AWS_BUDGET_NAME") && !contains(keys(output.api_environment_variables), "AWS_ACCOUNT_ID")
    error_message = "with no budget the api function must get neither budget setting"
  }
}

run "budget_name_must_not_be_a_wildcard" {
  command = plan

  variables {
    budget_name = "tl-dev-budget-*"
  }

  expect_failures = [
    var.budget_name,
  ]
}

# --- The settings token (v0-09, T053-T055; written, never applied) ---------
# The token is a SecureString the maintainer creates by hand; Terraform creates
# no parameter (a resource would hold the value in state). The api role reads it
# through one statement naming that one parameter's ARN (built from its name),
# and the api function's settings carry the name, never the token. The mcp role
# and function get none of it. The account and region are mocked, so each run
# overrides them with fake ones.

run "settings_token_read_is_one_statement_on_that_one_arn" {
  command = plan

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.api
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.mcp
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
  }

  assert {
    condition = jsonencode([for st in jsondecode(output.api_policy).Statement : st if st.Sid == "ReadSettingsToken"]) == jsonencode([
      {
        Sid      = "ReadSettingsToken"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/settings/github_token"
      },
    ])
    error_message = "the api role must have exactly one ReadSettingsToken statement: ssm:GetParameter on the single parameter ARN (a string, not a list or a wildcard); got ${output.api_policy}"
  }
  assert {
    condition     = !strcontains(output.api_policy, "\"*\"") && !strcontains(output.api_policy, ":parameter/*") && !strcontains(output.api_policy, "parameter/techlatam/dev/*")
    error_message = "no api policy statement may use a wildcard resource"
  }
  assert {
    condition     = !strcontains(output.mcp_policy, "settings/github_token") && !strcontains(output.mcp_policy, "ReadSettingsToken")
    error_message = "the mcp role must not be able to read the settings token"
  }
}

run "settings_values_reach_the_api_function_only_and_never_carry_the_token" {
  command = plan

  variables {
    settings_repo = "example-owner/example-settings"
    settings_ref  = "release"
  }

  assert {
    condition = (
      aws_lambda_function.api.environment[0].variables["SETTINGS_REPO"] == "example-owner/example-settings"
      && aws_lambda_function.api.environment[0].variables["SETTINGS_REF"] == "release"
      && aws_lambda_function.api.environment[0].variables["SETTINGS_TOKEN_PARAM"] == var.settings_token_parameter_name
    )
    error_message = "the api function must get SETTINGS_REPO, SETTINGS_REF and SETTINGS_TOKEN_PARAM from the module's inputs"
  }
  assert {
    condition     = !contains(keys(aws_lambda_function.api.environment[0].variables), "SETTINGS_TOKEN")
    error_message = "the token itself must never be a function setting: only its parameter's name"
  }
  assert {
    condition     = length([for k in keys(aws_lambda_function.mcp.environment[0].variables) : k if startswith(k, "SETTINGS_")]) == 0
    error_message = "the mcp function must get no SETTINGS_* setting"
  }
}

run "settings_repo_has_no_default_and_must_be_owner_slash_name" {
  command = plan

  variables {
    settings_repo = "not a repo"
  }

  expect_failures = [
    var.settings_repo,
  ]
}

# --- airank: the monthly AI ranking function (v0-42) -------------------------
# Same artifact as the api function, started in ranking mode; the API may
# invoke it and nothing else; its own role is no broader than the API's.

run "airank_function_runs_in_ranking_mode" {
  command = plan

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }

  assert {
    condition     = aws_lambda_function.airank.environment[0].variables["TECHLATAM_MODE"] == "airank"
    error_message = "the airank function must start the api binary in ranking mode (TECHLATAM_MODE=airank)"
  }
  assert {
    condition     = !contains(keys(aws_lambda_function.api.environment[0].variables), "TECHLATAM_MODE")
    error_message = "the api function must not be in ranking mode"
  }
  assert {
    condition     = aws_lambda_function.airank.timeout == 150 && aws_lambda_function.airank.reserved_concurrent_executions == 2
    error_message = "airank defaults: 150 s timeout (covers the 120 s poll limit) and reserved concurrency 2"
  }
  assert {
    condition     = aws_lambda_function.airank.runtime == aws_lambda_function.api.runtime && aws_lambda_function.airank.architectures == aws_lambda_function.api.architectures && aws_lambda_function.airank.source_code_hash == aws_lambda_function.api.source_code_hash
    error_message = "airank must be created from the same artifact as the api function"
  }
  assert {
    condition     = aws_lambda_function.api.environment[0].variables["AIRANK_FUNCTION_NAME"] == "tl-dev-airank" && aws_lambda_function.airank.function_name == "tl-dev-airank"
    error_message = "the api must be handed the airank function's name in AIRANK_FUNCTION_NAME"
  }
  assert {
    condition     = try(length(aws_lambda_function.airank.layers), 0) == 0
    error_message = "the airank function serves no HTTP: no web adapter layer"
  }
  assert {
    condition     = aws_lambda_function.airank.environment[0].variables["DATABASE_URL_PARAMETER"] == aws_lambda_function.api.environment[0].variables["DATABASE_URL_PARAMETER"] || !contains(keys(aws_lambda_function.api.environment[0].variables), "DATABASE_URL_PARAMETER")
    error_message = "airank must see the same database settings as the api"
  }
}

run "airank_timeout_must_cover_the_poll_limit" {
  command = plan

  variables {
    airank_timeout = 120
  }

  expect_failures = [
    var.airank_timeout,
  ]
}

# The invoke permission: exactly this one function. Widening it to "*" (or to
# any other function) must fail here.
run "api_may_invoke_only_the_airank_function" {
  command = plan

  override_resource {
    target          = aws_lambda_function.airank
    override_during = plan
    values          = { arn = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-airank" }
  }

  assert {
    condition = jsonencode(jsondecode(output.api_invoke_airank_policy).Statement) == jsonencode([
      {
        Sid      = "InvokeAirank"
        Effect   = "Allow"
        Action   = ["lambda:InvokeFunction"]
        Resource = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-airank"
      },
    ])
    error_message = "the api role's invoke permission must be lambda:InvokeFunction on the one airank function ARN; got ${jsonencode(jsondecode(output.api_invoke_airank_policy).Statement)}"
  }
  assert {
    condition     = !strcontains(output.api_invoke_airank_policy, "*")
    error_message = "no wildcard anywhere in the invoke permission"
  }
}

run "airank_role_is_no_broader_than_the_api" {
  command = plan

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }
  override_resource {
    target          = aws_cloudwatch_log_group.airank
    override_during = plan
    values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-airank" }
  }

  assert {
    condition = jsonencode(jsondecode(output.airank_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-airank:*"
      },
      {
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
      },
    ])
    error_message = "the airank role must hold its own log group and the api's parameters only (no Cognito, no budget, no invoke, no wildcard); got ${jsonencode(jsondecode(output.airank_policy).Statement)}"
  }
}

# --- Apply blocks on certificate validation (review round 1, blocking) ----
# aws_acm_certificate_validation.gateway, not the certificate resource
# itself, must be what domain_name_configuration references — otherwise a
# single apply only has "certificate exists" as its graph edge, not
# "certificate is ISSUED", and API Gateway rejects the custom domain name
# while the certificate is still PENDING_VALIDATION.
#
# Must run before "ignore_scope_setup" below: that run's `command = apply`
# creates and freezes aws_acm_certificate.gateway and
# aws_acm_certificate_validation.gateway in this file's shared state (every
# run in one `.tftest.hcl` file shares one state), which would make the
# override below pointless (see the next paragraph for why).
#
# Tried and reverted: making the two possible references (the certificate's
# own arn vs. the validation resource's certificate_arn) actually diverge
# under override_resource, the way "point one back and confirm red" asks
# for. It cannot be done, by construction, not by a testing gap: the AWS
# provider schema marks aws_acm_certificate_validation.certificate_arn
# `required`, not `computed` (confirmed via `terraform providers schema
# -json`) — exactly the same shape the "No VPC" run below already documents
# for vpc_config. For a Required, non-computed argument, Terraform core
# resolves its value directly from the config expression
# (`= aws_acm_certificate.gateway.arn`) before the (mocked) provider is ever
# consulted, so overriding aws_acm_certificate_validation.gateway's
# certificate_arn has no effect (confirmed by hand: it keeps reading
# whatever aws_acm_certificate.gateway.arn resolves to, override or not) —
# and because that is a direct assignment, not a provider computation, the
# two expressions are mathematically identical in every plan, mocked or
# real. Reverting one domain's certificate_arn to
# `aws_acm_certificate.gateway.arn` directly therefore plans to the exact
# same value as the fixed code and does not redden this run — confirmed by
# hand, reverted. The real protection against that specific regression is
# this file's own `terraform validate`/code review, not a mock value
# assertion; what this run below can and does verify is that the
# validation resource exists, validates this module's own certificate (not
# a different or literal one), and that both domain names' certificate_arn
# equal it — catching a wrong ARN, a typo'd attribute name (would fail
# `terraform validate`), or a hardcoded literal.

run "domain_names_wait_on_certificate_validation" {
  command = plan

  # Overridden only so the assertions below compare against a known value
  # rather than relying on mock_provider's own (also known-but-unlabelled)
  # generated ARN — not an attempt to make the two possible references
  # diverge; see the comment above for why that is not achievable here.
  override_resource {
    target          = aws_acm_certificate.gateway
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-2:000000000000:certificate/11111111-1111-1111-1111-111111111111"
    }
  }

  assert {
    condition     = aws_acm_certificate_validation.gateway.certificate_arn == aws_acm_certificate.gateway.arn
    error_message = "the validation resource must validate this module's own certificate, not a different or literal ARN"
  }
  assert {
    condition     = aws_apigatewayv2_domain_name.api.domain_name_configuration[0].certificate_arn == aws_acm_certificate_validation.gateway.certificate_arn
    error_message = "the api custom domain must reference aws_acm_certificate_validation.gateway.certificate_arn, so apply blocks on ISSUED rather than merely on the certificate existing"
  }
  assert {
    condition     = aws_apigatewayv2_domain_name.mcp.domain_name_configuration[0].certificate_arn == aws_acm_certificate_validation.gateway.certificate_arn
    error_message = "the mcp custom domain must reference aws_acm_certificate_validation.gateway.certificate_arn, so apply blocks on ISSUED rather than merely on the certificate existing"
  }
  assert {
    condition = length(aws_acm_certificate_validation.gateway.validation_record_fqdns) == length(
      aws_acm_certificate.gateway.domain_validation_options
    )
    error_message = "validation_record_fqdns must carry one fqdn per domain the certificate covers (api. and mcp.), or the wait is incomplete"
  }
}

run "ignore_scope_setup" {
  command = apply

  # Mock-generated attribute values are not ARN-shaped by default, and
  # every ARN below is validated by the provider even under
  # mock_provider — override each one so `apply` (needed here to create
  # the prior state the next run's plan compares against) succeeds.
  override_resource {
    target = aws_iam_role.api
    values = { arn = "arn:aws:iam::000000000000:role/tl-dev-api-role" }
  }
  override_resource {
    target = aws_iam_role.mcp
    values = { arn = "arn:aws:iam::000000000000:role/tl-dev-mcp-role" }
  }
  override_resource {
    target = aws_iam_role.airank
    values = { arn = "arn:aws:iam::000000000000:role/tl-dev-airank-role" }
  }
  override_resource {
    target = aws_cloudwatch_log_group.access
    values = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/apigateway/tl-dev-http-api" }
  }
  override_resource {
    target = aws_apigatewayv2_api.this
    values = { execution_arn = "arn:aws:execute-api:us-east-2:000000000000:abc1234567" }
  }
  override_resource {
    target = aws_acm_certificate.gateway
    values = { arn = "arn:aws:acm:us-east-2:000000000000:certificate/00000000-0000-0000-0000-000000000000" }
  }
}

run "ignore_scope_change" {
  command = plan

  variables {
    api_memory_size                    = 512
    api_timeout                        = 15
    api_reserved_concurrent_executions = 4
    api_environment_variables          = { ENVIRONMENT = "dev", EXTRA = "added-after-deploy" }
    mcp_memory_size                    = 512
    mcp_timeout                        = 15
    mcp_reserved_concurrent_executions = 3
    mcp_environment_variables          = { ENVIRONMENT = "dev", EXTRA = "added-after-deploy" }
    web_adapter_layer_arn              = "arn:aws:lambda:us-east-2:753240598075:layer:LambdaAdapterLayerArm64:31"
  }

  override_data {
    target = data.archive_file.placeholder
    values = {
      output_path         = "/tmp/fake-changed-build/bootstrap.zip"
      output_base64sha256 = "0000000000000000000000000000000000000000000000000000000="
    }
  }

  # Configuration attributes: NOT ignored, so the plan picks up every new
  # value above.
  assert {
    condition     = aws_lambda_function.api.memory_size == 512
    error_message = "api memory_size must NOT be in ignore_changes — a config change must still plan as a change"
  }
  assert {
    condition     = aws_lambda_function.api.timeout == 15
    error_message = "api timeout must NOT be in ignore_changes"
  }
  assert {
    condition     = aws_lambda_function.api.reserved_concurrent_executions == 4
    error_message = "api reserved_concurrent_executions must NOT be in ignore_changes"
  }
  assert {
    condition     = aws_lambda_function.api.environment[0].variables["EXTRA"] == "added-after-deploy"
    error_message = "api environment must NOT be in ignore_changes"
  }
  assert {
    condition     = aws_lambda_function.api.layers[0] == "arn:aws:lambda:us-east-2:753240598075:layer:LambdaAdapterLayerArm64:31"
    error_message = "api layers must NOT be in ignore_changes"
  }
  assert {
    condition     = aws_lambda_function.mcp.memory_size == 512
    error_message = "mcp memory_size must NOT be in ignore_changes"
  }
  assert {
    condition     = aws_lambda_function.mcp.reserved_concurrent_executions == 3
    error_message = "mcp reserved_concurrent_executions must NOT be in ignore_changes"
  }

  # Code attributes: ignored, so the plan keeps the applied (old) values
  # and never adopts the override's fake "new build" values — this is the
  # single most important pair of assertions in this work package. Widen
  # `ignore_changes` to `all` by hand and this whole run goes red, because
  # the config assertions above would then ALSO see the old values.
  assert {
    condition     = aws_lambda_function.api.filename != "/tmp/fake-changed-build/bootstrap.zip"
    error_message = "api filename MUST be in ignore_changes — a code deploy must never show as drift"
  }
  assert {
    condition     = aws_lambda_function.api.source_code_hash != "0000000000000000000000000000000000000000000000000000000="
    error_message = "api source_code_hash MUST be in ignore_changes — a code deploy must never show as drift"
  }
  assert {
    condition     = aws_lambda_function.mcp.filename != "/tmp/fake-changed-build/bootstrap.zip"
    error_message = "mcp filename MUST be in ignore_changes — a code deploy must never show as drift"
  }
  assert {
    condition     = aws_lambda_function.mcp.source_code_hash != "0000000000000000000000000000000000000000000000000000000="
    error_message = "mcp source_code_hash MUST be in ignore_changes — a code deploy must never show as drift"
  }
}

# --- Regional certificate (research R5, superseded) -----------------------
# Covers both api.<domain> and mcp.<domain> as one certificate (domain.tf's
# own comment states why: one DNS validation round, one renewal). The
# "default provider, not the edge alias" half of this assertion is
# structural rather than runtime: this module's `terraform` block
# (main.tf) declares no `configuration_aliases` entry for `aws`, and no
# resource in the module carries a `provider = aws.<alias>` meta-argument
# — grepped and confirmed empty (recorded in the handover note) — so
# nothing in this module can reach the aws.us_east_1 alias even if it
# tried; `mock_provider "aws" {}` above mocks only the one (unaliased)
# provider configuration this module is capable of using, and every run in
# this file, including this one, plans successfully against it.

run "certificate_covers_both_domains" {
  command = plan

  assert {
    condition     = aws_acm_certificate.gateway.domain_name == var.api_domain_name
    error_message = "the certificate's primary domain_name must come from var.api_domain_name, never a literal"
  }
  assert {
    condition     = contains(aws_acm_certificate.gateway.subject_alternative_names, var.mcp_domain_name)
    error_message = "the certificate's subject_alternative_names must include var.mcp_domain_name — one certificate covers both surfaces"
  }
  assert {
    condition     = aws_acm_certificate.gateway.validation_method == "DNS"
    error_message = "the certificate must use DNS validation, so WP06 can create the validation records this module outputs"
  }
}

run "certificate_domains_follow_input_control" {
  command = plan

  variables {
    api_domain_name = "api.prod.techlatam.example"
    mcp_domain_name = "mcp.prod.techlatam.example"
  }

  assert {
    condition     = aws_acm_certificate.gateway.domain_name == "api.prod.techlatam.example"
    error_message = "a hardcoded certificate domain_name would fail this control (different fixture, different expected value)"
  }
  assert {
    condition     = contains(aws_acm_certificate.gateway.subject_alternative_names, "mcp.prod.techlatam.example")
    error_message = "a hardcoded subject_alternative_names would fail this control"
  }
}

# --- ACM validation timeout is an input, not the 75m provider default -----
# A hardcoded "30m" would read back as a timeout no matter what this run
# sets var.acm_validation_timeout_minutes to, since 30 is also the base
# fixture's default; the control run below uses a different value (45) to
# prove the assertion follows the input rather than a constant that happens
# to match that default.
#
# Found while writing these two runs: asserting via index syntax
# (aws_acm_certificate_validation.gateway.timeouts["create"]) fails with
# "Invalid index operation" — `timeouts` here is a nested block, not a map,
# so only dot access (`.timeouts.create`, used below) resolves it. Recorded
# here, next to the runs it affects, for the same reason the
# certificate_arn required-not-computed finding above is recorded next to
# "domain_names_wait_on_certificate_validation" rather than only in a
# handover note.

run "acm_validation_timeout_follows_input" {
  command = plan

  assert {
    condition     = aws_acm_certificate_validation.gateway.timeouts.create == "30m"
    error_message = "the validation resource's create timeout must come from var.acm_validation_timeout_minutes (default 30), never a hardcoded literal"
  }
}

run "acm_validation_timeout_follows_input_control" {
  command = plan

  variables {
    acm_validation_timeout_minutes = 45
  }

  assert {
    condition     = aws_acm_certificate_validation.gateway.timeouts.create == "45m"
    error_message = "a hardcoded create timeout would fail this control (different fixture, different expected value)"
  }
}

# --- Two custom domains and their API mappings (T009 steps 5 and 7) -------

run "custom_domains_and_mappings" {
  command = plan

  assert {
    condition     = aws_apigatewayv2_domain_name.api.domain_name == var.api_domain_name
    error_message = "the api custom domain's domain_name must come from var.api_domain_name"
  }
  assert {
    condition     = aws_apigatewayv2_domain_name.api.domain_name_configuration[0].endpoint_type == "REGIONAL"
    error_message = "the api custom domain must be REGIONAL, not EDGE — a regional gateway custom domain needs a regional certificate (research R5)"
  }
  assert {
    condition     = aws_apigatewayv2_domain_name.api.domain_name_configuration[0].security_policy == "TLS_1_2"
    error_message = "the api custom domain must set TLS 1.2 as the minimum security policy"
  }
  assert {
    condition     = aws_apigatewayv2_domain_name.api.domain_name_configuration[0].certificate_arn == aws_acm_certificate.gateway.arn
    error_message = "the api custom domain must reference this module's own certificate, not a different or literal ARN"
  }
  assert {
    condition     = aws_apigatewayv2_api_mapping.api.api_id == aws_apigatewayv2_api.this.id
    error_message = "the api mapping must point at this API"
  }
  assert {
    condition     = aws_apigatewayv2_api_mapping.api.stage == aws_apigatewayv2_stage.this.id
    error_message = "the api mapping must point at this API's own stage"
  }
  assert {
    condition     = aws_apigatewayv2_domain_name.mcp.domain_name == var.mcp_domain_name
    error_message = "the mcp custom domain's domain_name must come from var.mcp_domain_name"
  }
  assert {
    condition     = aws_apigatewayv2_domain_name.mcp.domain_name_configuration[0].endpoint_type == "REGIONAL"
    error_message = "the mcp custom domain must be REGIONAL, not EDGE"
  }
  assert {
    condition     = aws_apigatewayv2_api_mapping.mcp.api_id == aws_apigatewayv2_api.this.id
    error_message = "the mcp mapping must point at this API"
  }
  assert {
    condition     = aws_apigatewayv2_api_mapping.mcp.stage == aws_apigatewayv2_stage.this.id
    error_message = "the mcp mapping must point at this API's own stage"
  }
}

# --- Default endpoint input (T009 step 5) ----------------------------------
# Both halves on the base fixture's default (false) and an explicit control
# (true) — one without the other is vacuous: a hardcoded `false` would pass
# the first assertion and a hardcoded `true` would pass the second, but
# only the input actually being read passes both.

run "default_endpoint_enabled_by_default" {
  command = plan

  assert {
    condition     = aws_apigatewayv2_api.this.disable_execute_api_endpoint == false
    error_message = "disable_default_endpoint must default to false (ENABLED) — the custom domains above are not yet verified on day 6 until the maintainer flips this input"
  }
}

run "default_endpoint_disable_honoured_when_set" {
  command = plan

  variables {
    disable_default_endpoint = true
  }

  assert {
    condition     = aws_apigatewayv2_api.this.disable_execute_api_endpoint == true
    error_message = "setting disable_default_endpoint = true must disable the execute-api endpoint — this must never be a hardcoded true/false in main.tf"
  }
}

# --- CORS configuration (T009 step 4 of the superseded R5 brief) ----------
# Asserts the configuration names the input origin, not a literal and
# never "*" — paired with a control using a different origin list to prove
# the assertion reads var.cors_allowed_origins rather than one fixture's
# value happening to match.

run "cors_names_input_origin_not_wildcard" {
  command = plan

  assert {
    condition     = toset(aws_apigatewayv2_api.this.cors_configuration[0].allow_origins) == toset(var.cors_allowed_origins)
    error_message = "cors_configuration.allow_origins must come from var.cors_allowed_origins, never a literal"
  }
  assert {
    condition     = !contains(aws_apigatewayv2_api.this.cors_configuration[0].allow_origins, "*")
    error_message = "cors_configuration.allow_origins must never contain \"*\" — wider than the one known caller, and rejected by browsers outright when combined with credentials"
  }
  assert {
    condition     = aws_apigatewayv2_api.this.cors_configuration[0].allow_credentials == var.cors_allow_credentials
    error_message = "cors_configuration.allow_credentials must come from var.cors_allow_credentials, deliberately false by default (bearer-token auth, never a cookie)"
  }
  assert {
    condition     = contains(aws_apigatewayv2_api.this.cors_configuration[0].allow_headers, "authorization")
    error_message = "cors_configuration.allow_headers must include \"authorization\" at minimum"
  }
}

run "cors_origin_follows_input_control" {
  command = plan

  variables {
    cors_allowed_origins = ["https://prod.techlatam.example"]
  }

  assert {
    condition     = toset(aws_apigatewayv2_api.this.cors_configuration[0].allow_origins) == toset(["https://prod.techlatam.example"])
    error_message = "a hardcoded allow_origins would fail this control (different fixture, different expected value)"
  }
}

# --- CORS max_age is an input too (review round 1, non-blocking) ----------
# cors_max_age was the one input-driven CORS value with no run behind it;
# this pair follows the same base-plus-control shape as the origin pair
# above.

run "cors_max_age_follows_input" {
  command = plan

  assert {
    condition     = aws_apigatewayv2_api.this.cors_configuration[0].max_age == var.cors_max_age
    error_message = "cors_configuration.max_age must come from var.cors_max_age, never a literal"
  }
}

run "cors_max_age_follows_input_control" {
  command = plan

  variables {
    cors_max_age = 60
  }

  assert {
    condition     = aws_apigatewayv2_api.this.cors_configuration[0].max_age == 60
    error_message = "a hardcoded max_age would fail this control (different fixture, different expected value)"
  }
}

# --- ingest re-run: the API starts one source's collection (v1-21, AGENTS.md exception 7) --------------------------
# One action on the one ingest function, never a wildcard; the name goes to the api function only.

run "api_may_invoke_the_ingest_function_and_nothing_else" {
  command = plan

  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }

  assert {
    condition = (
      jsondecode(aws_iam_role_policy.api_invoke_ingest.policy).Statement[0].Resource == "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest" &&
      jsondecode(aws_iam_role_policy.api_invoke_ingest.policy).Statement[0].Action == ["lambda:InvokeFunction"] &&
      length(jsondecode(aws_iam_role_policy.api_invoke_ingest.policy).Statement) == 1
    )
    error_message = "the api role must be allowed lambda:InvokeFunction on the ingest function's ARN exactly, in one statement"
  }
  assert {
    condition     = !strcontains(aws_iam_role_policy.api_invoke_ingest.policy, "*")
    error_message = "the ingest invoke policy must contain no wildcard"
  }
  assert {
    condition     = aws_lambda_function.api.environment[0].variables["INGEST_FUNCTION_NAME"] == "tl-dev-ingest"
    error_message = "the api function must be handed the ingest function's name in INGEST_FUNCTION_NAME"
  }
  assert {
    condition     = !contains(keys(aws_lambda_function.mcp.environment[0].variables), "INGEST_FUNCTION_NAME") && !contains(keys(aws_lambda_function.airank.environment[0].variables), "INGEST_FUNCTION_NAME")
    error_message = "only the api function may be told the ingest function's name"
  }
}

run "ingest_function_arn_refuses_a_wildcard" {
  command = plan

  variables {
    ingest_function_arn = "arn:aws:lambda:us-east-2:000000000000:function:*"
  }

  expect_failures = [var.ingest_function_arn]
}

# --- Tracing switch (v1-34): off by default, on only by the one variable ----

run "tracing_off_by_default" {
  command = plan

  assert {
    condition     = aws_lambda_function.api.tracing_config[0].mode == "PassThrough" && aws_lambda_function.mcp.tracing_config[0].mode == "PassThrough"
    error_message = "tracing must be PassThrough on api and mcp with the defaults."
  }
  assert {
    condition     = aws_lambda_function.api.environment[0].variables["TRACING_ENABLED"] == "false" && aws_lambda_function.mcp.environment[0].variables["TRACING_ENABLED"] == "false"
    error_message = "TRACING_ENABLED must be false on api and mcp with the defaults."
  }
  assert {
    condition     = !strcontains(aws_iam_role_policy.api.policy, "xray:") && !strcontains(aws_iam_role_policy.mcp.policy, "xray:")
    error_message = "no X-Ray statement may exist with tracing off."
  }
  assert {
    condition     = aws_lambda_function.airank.tracing_config == null || length(aws_lambda_function.airank.tracing_config) == 0
    error_message = "airank is never traced in this mission."
  }
}

run "trace_cap_reaches_the_env" {
  command = plan

  variables {
    tracing_enabled   = true
    trace_monthly_cap = 123
  }

  assert {
    condition     = aws_lambda_function.api.environment[0].variables["TRACE_MONTHLY_CAP"] == "123" && aws_lambda_function.mcp.environment[0].variables["TRACE_MONTHLY_CAP"] == "123"
    error_message = "trace_monthly_cap must be passed to TRACE_MONTHLY_CAP on api and mcp."
  }
}

run "trace_cap_above_40000_is_refused" {
  command = plan

  variables {
    tracing_enabled   = true
    trace_monthly_cap = 40001
  }

  expect_failures = [var.trace_monthly_cap]
}

run "tracing_on" {
  command = plan

  variables {
    tracing_enabled = true
  }

  assert {
    condition     = aws_lambda_function.api.tracing_config[0].mode == "PassThrough" && aws_lambda_function.mcp.tracing_config[0].mode == "PassThrough"
    error_message = "Lambda tracing must stay PassThrough on api and mcp even when the tracer is switched on (v1-65: Active cannot be capped)."
  }
  assert {
    condition     = aws_lambda_function.api.environment[0].variables["TRACE_MONTHLY_CAP"] == "40000" && aws_lambda_function.mcp.environment[0].variables["TRACE_MONTHLY_CAP"] == "40000"
    error_message = "TRACE_MONTHLY_CAP must reach api and mcp, default 40000."
  }
  assert {
    condition     = aws_lambda_function.api.environment[0].variables["TRACING_ENABLED"] == "true" && aws_lambda_function.mcp.environment[0].variables["TRACING_ENABLED"] == "true"
    error_message = "TRACING_ENABLED must be true on api and mcp when switched on."
  }
  assert {
    condition     = strcontains(aws_iam_role_policy.api.policy, "xray:PutTraceSegments") && strcontains(aws_iam_role_policy.mcp.policy, "xray:PutTelemetryRecords")
    error_message = "both roles must be allowed to write traces when tracing is on."
  }
  assert {
    condition     = !strcontains(aws_iam_role_policy.airank.policy, "xray:") && !contains(keys(aws_lambda_function.airank.environment[0].variables), "TRACING_ENABLED")
    error_message = "airank must get neither the X-Ray statement nor TRACING_ENABLED."
  }
}

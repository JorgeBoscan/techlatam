# main.tf — the HTTP API, its stage/throttling, routes and integrations
# (api module). The api and mcp Lambda functions themselves live in
# functions.tf; their roles in iam.tf (one concern split across files,
# not across modules — data-model.md names this one module).
#
# Pins match infra/envs/*/versions.tf exactly (NFR-006); not this work
# package's to change. Declared via required_providers only — no
# `provider` block — because the environment root configures providers
# and passes them into every module it calls (infra/modules/README.md).
# Kept here, not a separate versions.tf: the modules convention lists
# exactly five files per module, and this is not one of them.
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot
    }

    # Packages the inert placeholder artifact (T011) into a deterministic
    # zip. Not pinned anywhere else in this repository yet — WP09 adds a
    # matching entry to envs/*/versions.tf when it wires this module in
    # (Terraform aggregates required_providers across the whole
    # configuration; it needs no provider configuration block of its own,
    # since archive takes no credentials or region).
    archive = {
      source  = "hashicorp/archive"
      version = "2.8.1" # exact pin; bump only via Dependabot
    }
  }
}

# One throttled front door for both functions (FR-003, research R3: HTTP
# API, not REST — usage plans and API keys would duplicate the per-token
# limits that already live in the application).
resource "aws_apigatewayv2_api" "this" {
  name          = "${var.name_prefix}-http-api"
  protocol_type = "HTTP"

  # Day-6 sequence (research R5, superseded on 2026-11-30): this gateway is
  # reached directly through its own regional custom domains (domain.tf),
  # not through CloudFront — an authenticated JSON API gains nothing from
  # edge caching, and an origin on the default execute-api endpoint would be
  # refused once it is disabled. The one exception (v1-64) is the public
  # GET /v1/public/countries, which the site distribution reaches through
  # the custom domain api.<domain> (modules/site/api_origin.tf). The
  # default endpoint stays ENABLED (var.disable_default_endpoint defaults
  # to false) until the custom domains are applied and DNS-verified, at
  # which point the maintainer flips this input to true — exactly the
  # conditional ARCHITECTURE §16 describes ("disabled once the custom
  # domain works"). Never hardcode true here.
  disable_execute_api_endpoint = var.disable_default_endpoint

  # The browser calls api.<domain> from <domain> — cross-origin, where the
  # original single-hostname shape had no CORS surface at all (research
  # R5's one accepted cost of removing CloudFront from the API's path).
  # allow_credentials is deliberately false: auth is a bearer token
  # (Cognito JWT or personal token) sent in the Authorization header, never
  # a cookie, so the browser never needs `credentials: "include"` and the
  # CORS spec's "credentials mode" (cookies/HTTP auth/TLS client certs)
  # never applies here. `allow_origins = ["*"]` is never used: with
  # credentials true it is rejected by browsers outright, and even with
  # credentials false it would be wider than the one known caller
  # (var.cors_allowed_origins, the website origin — never a literal domain,
  # C-005).
  cors_configuration {
    allow_credentials = var.cors_allow_credentials
    allow_origins     = var.cors_allowed_origins
    allow_methods     = var.cors_allowed_methods
    allow_headers     = var.cors_allowed_headers
    # Lets the browser cache a non-simple preflight (every request here
    # carries Authorization and/or a JSON body) instead of sending OPTIONS
    # before every single call. var.cors_max_age (variables_gateway.tf),
    # not a literal, like the four other fields in this block; browsers
    # cap this themselves well below 86400s regardless, so the 300s
    # default is a conservative floor, not this module's real ceiling.
    max_age = var.cors_max_age
  }

  tags = var.tags
}

# The one stage this API serves traffic from. auto_deploy means a route or
# integration change takes effect without a separate deployment resource.
resource "aws_apigatewayv2_stage" "this" {
  api_id      = aws_apigatewayv2_api.this.id
  name        = "$default" # HTTP API's reserved base-path stage; no separate per-environment name needed, the API itself already carries name_prefix
  auto_deploy = true

  default_route_settings {
    throttling_rate_limit  = var.throttling_rate_limit
    throttling_burst_limit = var.throttling_burst_limit
  }

  access_log_settings {
    destination_arn = aws_cloudwatch_log_group.access.arn

    # Minimal fields only (T013): method, path, status, latency, request
    # id. No headers, no body, no query string — any of those could carry
    # user content (CV text, contact details), which must never reach
    # logs (charter guardrail).
    format = jsonencode({
      requestId       = "$context.requestId"
      httpMethod      = "$context.httpMethod"
      path            = "$context.path"
      status          = "$context.status"
      responseLatency = "$context.responseLatency"
    })
  }

  # Per-route override for ANY /mcp only: ARCHITECTURE §1 notes the ~30s
  # request ceiling makes this the route most likely to hold a connection
  # open, so it is the candidate for a tighter limit than the stage
  # default above (T009 step 4). Both null by default (no override) — the
  # route then simply uses default_route_settings; WP09 decides per
  # environment whether to tighten it further.
  dynamic "route_settings" {
    for_each = var.mcp_route_throttling_rate_limit != null || var.mcp_route_throttling_burst_limit != null ? [1] : []
    content {
      route_key              = aws_apigatewayv2_route.mcp.route_key
      throttling_rate_limit  = var.mcp_route_throttling_rate_limit
      throttling_burst_limit = var.mcp_route_throttling_burst_limit
    }
  }

  # The public country figures get their own throttle (v1-64): a call that skips the CloudFront cache is bounded here,
  # in the gateway, since the service stores no client address (PRD privacy). A gateway 429 is not cached by the site.
  route_settings {
    route_key              = aws_apigatewayv2_route.public_countries.route_key
    throttling_rate_limit  = var.countries_route_throttling_rate_limit
    throttling_burst_limit = var.countries_route_throttling_burst_limit
  }

  # The public coverage figures get their own throttle on the same grounds (v1-67).
  route_settings {
    route_key              = aws_apigatewayv2_route.public_coverage.route_key
    throttling_rate_limit  = var.coverage_route_throttling_rate_limit
    throttling_burst_limit = var.coverage_route_throttling_burst_limit
  }

  tags = var.tags
}

# Gateway access-log group. Explicit retention (T013): with none, access
# logs either do not exist or never expire.
resource "aws_cloudwatch_log_group" "access" {
  # checkov:skip=CKV_AWS_158:CloudWatch already encrypts at rest with an AWS-managed key; no customer-managed KMS key is provisioned in this mission (no paid resource without the maintainer's approval). Review by 2027-05-30.
  name              = "/aws/apigateway/${var.name_prefix}-http-api"
  retention_in_days = var.access_log_retention_in_days
  tags              = var.tags
}

# --- /v1/* -> api, AWS_PROXY, payload format 2.0 --------------------------

resource "aws_apigatewayv2_integration" "api" {
  api_id                 = aws_apigatewayv2_api.this.id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_function.api.invoke_arn
  integration_method     = "POST"
  payload_format_version = "2.0"
}

resource "aws_apigatewayv2_route" "api" {
  # checkov:skip=CKV_AWS_309:Authorization is enforced in the application (Cognito JWT / personal token, ARCHITECTURE §16's AuthMiddleware), not by a native API Gateway authorizer — research R3's decision to keep per-token logic out of the edge. Review by 2027-02-28 once WP05/WP09 land.
  api_id    = aws_apigatewayv2_api.this.id
  route_key = "ANY /v1/{proxy+}"
  target    = "integrations/${aws_apigatewayv2_integration.api.id}"
}

resource "aws_lambda_permission" "api" {
  statement_id  = "AllowAPIGatewayInvokeApi"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.api.function_name
  principal     = "apigateway.amazonaws.com"
  # Scoped to this route's own method/path, not every route on this API
  # (least privilege, matching iam.tf's posture). The execute-api ARN's
  # method slot is "*" because the ANY route type matches on the real
  # HTTP verb, never the literal string "ANY"; {proxy+} maps to "*" in
  # the resource-path slot, mirroring the same convention for REST APIs.
  source_arn = "${aws_apigatewayv2_api.this.execution_arn}/${aws_apigatewayv2_stage.this.name}/*/v1/*"
}

# --- /mcp -> mcp, AWS_PROXY, payload format 2.0 ---------------------------

resource "aws_apigatewayv2_integration" "mcp" {
  api_id                 = aws_apigatewayv2_api.this.id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_function.mcp.invoke_arn
  integration_method     = "POST"
  payload_format_version = "2.0"
}

resource "aws_apigatewayv2_route" "mcp" {
  # checkov:skip=CKV_AWS_309:see the api route's comment above — same application-level auth decision. Review by 2027-02-28 once WP05/WP09 land.
  api_id    = aws_apigatewayv2_api.this.id
  route_key = "ANY /mcp"
  target    = "integrations/${aws_apigatewayv2_integration.mcp.id}"
}

resource "aws_lambda_permission" "mcp" {
  statement_id  = "AllowAPIGatewayInvokeMcp"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.mcp.function_name
  principal     = "apigateway.amazonaws.com"
  # See the api permission's comment above — same scoping, this route's
  # own exact path (no {proxy+} here, so no trailing wildcard needed).
  source_arn = "${aws_apigatewayv2_api.this.execution_arn}/${aws_apigatewayv2_stage.this.name}/*/mcp"
}

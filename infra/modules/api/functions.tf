# functions.tf — the api and mcp Lambda functions, their log groups, and
# the inert placeholder artifact both are created from (T010, T011, T013).
#
# cmd/api and cmd/mcp ship unmodified (C-001, research R4): both are plain
# net/http servers with no Lambda-specific code anywhere in the tree. The
# AWS-published Lambda Web Adapter layer (var.web_adapter_layer_arn)
# translates each invoke into an HTTP request against the already-running
# server, so neither function needs an aws-lambda-go proxy main.

# Packaged once, pointed at by both functions: a single inert placeholder
# (placeholder/bootstrap), not downloaded or built here. Deterministic zip
# (archive_file hashes the source file's content, not a timestamp) so a
# re-run of `terraform plan` against an unchanged placeholder never shows
# a diff on its own.
data "archive_file" "placeholder" {
  type        = "zip"
  source_file = "${path.module}/placeholder/bootstrap"
  output_path = "${path.module}/placeholder/bootstrap.zip"
}

# The env the api and airank functions share: the same binary reads the same
# configuration in both modes (v0-42). Each function adds its own port keys.
locals {
  api_shared_environment = merge(
    var.api_environment_variables,
    {
      # The refresh's repo, ref and the token parameter's NAME (v0-09, T054).
      # Never SETTINGS_TOKEN: the token is read from the parameter at run time.
      SETTINGS_REPO        = var.settings_repo
      SETTINGS_REF         = var.settings_ref
      SETTINGS_TOKEN_PARAM = var.settings_token_parameter_name
    },
    # The one budget this month's AWS spend is read from; both or neither (the API refuses one without the other).
    var.budget_name != "" ? {
      AWS_BUDGET_NAME = var.budget_name
      AWS_ACCOUNT_ID  = data.aws_caller_identity.current.account_id
    } : {},
  )
}

# --- api --------------------------------------------------------------

resource "aws_cloudwatch_log_group" "api" {
  # checkov:skip=CKV_AWS_158:CloudWatch already encrypts at rest with an AWS-managed key; no customer-managed KMS key is provisioned in this mission (no paid resource without the maintainer's approval). Review by 2027-05-30.
  name              = "/aws/lambda/${var.name_prefix}-api"
  retention_in_days = var.api_log_retention_in_days
  tags              = var.tags
}

resource "aws_lambda_function" "api" {
  # checkov:skip=CKV_AWS_50:Lambda tracing stays PassThrough on purpose (v1-65): Active mode records 1 request a second plus 5% and cannot be capped, so tracing is done by the Go tracer (var.tracing_enabled, capped at var.trace_monthly_cap roots a month in the database) and checkov sees no X-Ray config. See infra/COSTS.md. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_117:No VPC anywhere in this module, by design (C-004, ARCHITECTURE §1) — not deferred, structural. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_116:A dead-letter queue needs SQS/SNS; message queueing is explicitly out of scope for this mission (C-008). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_173:Lambda environment variables are already encrypted at rest with an AWS-managed key, and never carry a secret value (C-006) — no customer-managed KMS key is provisioned in this mission. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_272:Code-signing needs a Code Signing Config and a signing profile, neither named by this WP's requirements; the placeholder artifact is inert and WP12's runbook verifies the real deploy. Review by 2027-05-30.
  function_name = "${var.name_prefix}-api"
  role          = aws_iam_role.api.arn

  runtime = "provided.al2023"
  # arm64: cheaper per millisecond than x86_64. Coupled to how WP10's
  # .github/workflows/deploy-dev.yml builds the Go binary — a function
  # declared arm64 here with an amd64 binary uploaded there fails at
  # *invoke* time with an opaque error, not at apply time, so this
  # pairing must never change on just one side.
  architectures = ["arm64"]
  # Ignored by the custom (provided.al2023) runtime — there is no handler
  # lookup — but Lambda still requires a non-empty value; set to the
  # placeholder executable's own name by convention.
  handler = "bootstrap"

  filename         = data.archive_file.placeholder.output_path
  source_code_hash = data.archive_file.placeholder.output_base64sha256

  memory_size                    = var.api_memory_size
  timeout                        = var.api_timeout
  reserved_concurrent_executions = var.api_reserved_concurrent_executions
  layers                         = [var.web_adapter_layer_arn]

  environment {
    variables = merge(
      # Module-owned keys go LAST: Terraform's merge() lets the later map
      # win on a key collision, so the adapter's port variables must come
      # after the caller's extras or var.api_environment_variables could
      # overwrite AWS_LWA_PORT/API_PORT and desync the adapter from the
      # server's real listener (this WP's own named risk, caught in
      # review — a caller setting API_PORT = "9999" used to win outright).
      local.api_shared_environment,
      {
        AWS_LWA_PORT = tostring(var.api_port)
        API_PORT     = tostring(var.api_port)
        # The ranking function the API starts (v0-42); the name, never a URL.
        AIRANK_FUNCTION_NAME = aws_lambda_function.airank.function_name
        # The ingest function an admin's one-source re-run starts (v1-21): the name, never a URL.
        INGEST_FUNCTION_NAME = var.ingest_function_name
        # The Go tracer switch (v1-34) and its hard monthly cap on trace roots (v1-65).
        TRACING_ENABLED   = tostring(var.tracing_enabled)
        TRACE_MONTHLY_CAP = tostring(var.trace_monthly_cap)
      },
    )
  }

  # PassThrough always (v1-65): Lambda records nothing itself. Active mode samples 1 request a second plus 5%, which
  # cannot be configured, so it could not be capped. The Go tracer sends its own segments, within TRACE_MONTHLY_CAP.
  tracing_config {
    mode = "PassThrough"
  }

  logging_config {
    log_format = "JSON"
    log_group  = aws_cloudwatch_log_group.api.name
  }

  # No VPC configuration at all, by design (C-004, ARCHITECTURE §1): no
  # NAT gateway, no always-on compute. Do not "fix" this by adding one.

  lifecycle {
    # Code only. WP10's deploy workflow owns the real artifact via
    # `update-function-code` + `publish-version` and never touches
    # Terraform; without this, every deploy would show as drift and the
    # next `apply` would silently redeploy the placeholder over real code
    # (FR-016). memory_size, timeout, environment,
    # reserved_concurrent_executions and layers are deliberately NOT
    # listed here — a change to any of them must still show as drift.
    ignore_changes = [
      filename,
      source_code_hash,
      image_uri,
    ]
  }

  tags = var.tags
}

# --- mcp --------------------------------------------------------------

resource "aws_cloudwatch_log_group" "mcp" {
  # checkov:skip=CKV_AWS_158:see the api function's log group comment above. Review by 2027-05-30.
  name              = "/aws/lambda/${var.name_prefix}-mcp"
  retention_in_days = var.mcp_log_retention_in_days
  tags              = var.tags
}

resource "aws_lambda_function" "mcp" {
  # checkov:skip=CKV_AWS_50:see the api function's comment above. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_117:see the api function's comment above. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_116:see the api function's comment above. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_173:see the api function's comment above. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_272:see the api function's comment above. Review by 2027-05-30.
  function_name = "${var.name_prefix}-mcp"
  role          = aws_iam_role.mcp.arn

  runtime       = "provided.al2023"
  architectures = ["arm64"] # see the api function's comment above; same coupling to deploy-dev.yml
  handler       = "bootstrap"

  filename         = data.archive_file.placeholder.output_path
  source_code_hash = data.archive_file.placeholder.output_base64sha256

  memory_size                    = var.mcp_memory_size
  timeout                        = var.mcp_timeout
  reserved_concurrent_executions = var.mcp_reserved_concurrent_executions
  layers                         = [var.web_adapter_layer_arn]

  environment {
    variables = merge(
      # Module-owned keys go LAST — see the api function's comment above.
      # MCP_PORT is the port cmd/mcp binds; AWS_LWA_PORT is where the adapter
      # forwards each invocation. They are one value so they cannot desync.
      # MCP_URL is not set here: it is the public address (the server reads
      # only its hostname), so the environment root passes it.
      var.mcp_environment_variables,
      {
        AWS_LWA_PORT      = tostring(var.mcp_port)
        MCP_PORT          = tostring(var.mcp_port)
        TRACING_ENABLED   = tostring(var.tracing_enabled)
        TRACE_MONTHLY_CAP = tostring(var.trace_monthly_cap)
      },
    )
  }

  tracing_config {
    mode = "PassThrough" # see the api function's comment above
  }

  logging_config {
    log_format = "JSON"
    log_group  = aws_cloudwatch_log_group.mcp.name
  }

  # No VPC configuration at all, by design (C-004, ARCHITECTURE §1).

  lifecycle {
    # See the api function's lifecycle comment above — the same boundary
    # applies here: code ignored, every configuration attribute watched.
    ignore_changes = [
      filename,
      source_code_hash,
      image_uri,
    ]
  }

  tags = var.tags
}

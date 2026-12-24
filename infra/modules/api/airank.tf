# airank.tf — the monthly AI ranking function (v0-42, FR-010).
#
# The ranking cannot run inside a request: API Gateway cuts an integration at
# ~30 s and a ranking takes up to a minute. So the API starts it with an async
# Lambda invoke carrying only the ranking id, and this function runs it. It is
# the SAME artifact as the api function (one build, one image); the binary
# starts in ranking mode because TECHLATAM_MODE=airank. It serves no HTTP, so
# it has no web adapter layer and no gateway route.
#
# Reads exactly what the API reads for the database and parameters, and nothing
# else: no settings-token read, no Cognito, no budget. Its reserved concurrency
# is small on purpose: it also bounds how fast AI spend can accrue.

variable "airank_timeout" {
  type        = number
  description = "Timeout (seconds) of the airank function. Above the 120 s after which a run still running is reported as failed (NFR-002), so the function ends before its run is called failed."
  default     = 150
  validation {
    condition     = var.airank_timeout > 120 && var.airank_timeout <= 900
    error_message = "airank_timeout must be above 120 seconds (the poll's failure limit) and at most 900 (Lambda's own limit)."
  }
}

variable "airank_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency of the airank function (v0-42): small on purpose, since it also bounds the spend rate. Zero stops every ranking."
  default     = 2
  validation {
    condition     = var.airank_reserved_concurrent_executions >= 0
    error_message = "airank_reserved_concurrent_executions must be zero (never run) or a positive integer."
  }
}

resource "aws_cloudwatch_log_group" "airank" {
  # checkov:skip=CKV_AWS_158:see the api function's log group comment in functions.tf. Review by 2027-05-30.
  name              = "/aws/lambda/${var.name_prefix}-airank"
  retention_in_days = var.api_log_retention_in_days
  tags              = var.tags
}

resource "aws_lambda_function" "airank" {
  # checkov:skip=CKV_AWS_50:no tracing at all on this function; see the api function's comment in functions.tf (PassThrough on purpose, v1-65). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_117:see the api function's comment in functions.tf. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_116:see the api function's comment in functions.tf; an async invoke that fails is marked failed by the poll (FR-010), so no dead-letter queue is needed. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_173:see the api function's comment in functions.tf. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_272:see the api function's comment in functions.tf. Review by 2027-05-30.
  function_name = "${var.name_prefix}-airank"
  role          = aws_iam_role.airank.arn

  runtime       = "provided.al2023"
  architectures = ["arm64"] # same artifact as the api function (see functions.tf)
  handler       = "bootstrap"

  filename         = data.archive_file.placeholder.output_path
  source_code_hash = data.archive_file.placeholder.output_base64sha256

  memory_size                    = var.api_memory_size
  timeout                        = var.airank_timeout
  reserved_concurrent_executions = var.airank_reserved_concurrent_executions

  environment {
    variables = merge(
      # Module-owned keys last, as in the api function.
      local.api_shared_environment,
      {
        TECHLATAM_MODE = "airank"
        API_PORT       = tostring(var.api_port)
      },
    )
  }

  logging_config {
    log_format = "JSON"
    log_group  = aws_cloudwatch_log_group.airank.name
  }

  # No VPC configuration at all, by design (C-004, ARCHITECTURE §1).

  lifecycle {
    # Code only, as for the api function: the deploy workflow owns the artifact.
    ignore_changes = [
      filename,
      source_code_hash,
      image_uri,
    ]
  }

  tags = var.tags
}

resource "aws_iam_role" "airank" {
  name_prefix        = "${var.name_prefix}-airank-"
  assume_role_policy = local.lambda_assume_role_policy
  tags               = var.tags
}

resource "aws_iam_role_policy" "airank" {
  name = "${var.name_prefix}-airank-policy"
  role = aws_iam_role.airank.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat(
      [
        {
          Sid      = "WriteOwnLogGroup"
          Effect   = "Allow"
          Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
          Resource = "${aws_cloudwatch_log_group.airank.arn}:*"
        },
      ],
      # The same parameters the API reads (the pooled database address, and the
      # AI parameters the caller adds to api_parameter_arns).
      length(var.api_parameter_arns) > 0 ? [{
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = var.api_parameter_arns
      }] : [],
      var.api_kms_key_arn != null ? [{
        Sid      = "DecryptOwnParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = var.api_kms_key_arn
      }] : [],
    )
  })
}

# The API starts a ranking: one action on this one function, never a wildcard.
# A separate policy keeps the api role's main policy (iam.tf) unchanged.
resource "aws_iam_role_policy" "api_invoke_airank" {
  name = "${var.name_prefix}-api-invoke-airank"
  role = aws_iam_role.api.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid      = "InvokeAirank"
      Effect   = "Allow"
      Action   = ["lambda:InvokeFunction"]
      Resource = aws_lambda_function.airank.arn
    }]
  })
}

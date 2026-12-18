# iam.tf — one execution role per function (T012, FR-008). No shared
# role: a compromised component must not reach the other's parameters or
# log group. Neither policy below grants a wildcard resource, and neither
# grants any permission to create, change or delete infrastructure — both
# are runtime roles only.
#
# Built with plain `jsonencode`, not `data "aws_iam_policy_document"`:
# under `mock_provider "aws" {}` (api.tftest.hcl), every data source the
# aws provider implements — including that one, despite doing no API call
# — is itself mocked, so its `.json` output is a mock placeholder rather
# than a rendered policy, and `assume_role_policy` then fails the
# provider's own "must be valid JSON" validation. `jsonencode` is a core
# Terraform function, unaffected by provider mocking, so the real
# document is what both `terraform validate` and `terraform test` see.

locals {
  # Identical in every AWS account for every Lambda execution role; this
  # is boilerplate, not a permission, so sharing it between the two roles
  # below is not the same as sharing a role.
  xray_statement = {
    Sid      = "WriteXRayTraces"
    Effect   = "Allow"
    Action   = ["xray:PutTraceSegments", "xray:PutTelemetryRecords"]
    Resource = "*"
  }

  lambda_assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "lambda.amazonaws.com" }
    }]
  })
}

# --- api ----------------------------------------------------------------

resource "aws_iam_role" "api" {
  name_prefix        = "${var.name_prefix}-api-"
  assume_role_policy = local.lambda_assume_role_policy
  tags               = var.tags
}

resource "aws_iam_role_policy" "api" {
  name = "${var.name_prefix}-api-policy"
  role = aws_iam_role.api.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat(
      [
        {
          Sid      = "WriteOwnLogGroup"
          Effect   = "Allow"
          Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
          Resource = "${aws_cloudwatch_log_group.api.arn}:*"
        },
        {
          # The settings refresh's token: this one parameter and nothing else
          # (v0-09, T054). The mcp and ingest roles get no such statement.
          Sid      = "ReadSettingsToken"
          Effect   = "Allow"
          Action   = ["ssm:GetParameter"]
          Resource = local.settings_token_parameter_arn
        },
        {
          # Account deletion (v0-19, outbound exception 3 in AGENTS.md): the
          # two actions below on the one pool, nothing else. The mcp role gets
          # none of it.
          Sid      = "DeleteOwnCognitoUser"
          Effect   = "Allow"
          Action   = ["cognito-idp:AdminUserGlobalSignOut", "cognito-idp:AdminDeleteUser"]
          Resource = var.cognito_user_pool_arn
        },
      ],
      # This month's AWS spend (v0-21, outbound exception 4 in AGENTS.md): one
      # read-only action on the one budget's ARN. The mcp role gets none of it.
      var.budget_name != "" ? [{
        Sid      = "ReadOwnBudget"
        Effect   = "Allow"
        Action   = ["budgets:ViewBudget"]
        Resource = local.budget_arn
      }] : [],
      # An IAM statement with an empty Resource is invalid, so a role that
      # reads no parameter carries no parameter statement at all.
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
      # X-Ray needs "*" as the resource: it has no resource-level permissions for these two actions. Off means no statement.
      var.tracing_enabled ? [local.xray_statement] : [],
    )
  })
}

# --- mcp ----------------------------------------------------------------

resource "aws_iam_role" "mcp" {
  name_prefix        = "${var.name_prefix}-mcp-"
  assume_role_policy = local.lambda_assume_role_policy
  tags               = var.tags
}

# Built the same way as the api policy above, from mcp's own inputs. Both
# roles read the pooled database parameter today (mcp opens a pool since
# v0-04), but each gets its own statement, so one function's permissions can
# change without touching the other's.
resource "aws_iam_role_policy" "mcp" {
  name = "${var.name_prefix}-mcp-policy"
  role = aws_iam_role.mcp.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat(
      [
        {
          Sid      = "WriteOwnLogGroup"
          Effect   = "Allow"
          Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
          Resource = "${aws_cloudwatch_log_group.mcp.arn}:*"
        },
      ],
      # Left out when empty, as for the api role above.
      length(var.mcp_parameter_arns) > 0 ? [{
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = var.mcp_parameter_arns
      }] : [],
      var.mcp_kms_key_arn != null ? [{
        Sid      = "DecryptOwnParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = var.mcp_kms_key_arn
      }] : [],
      # X-Ray needs "*" as the resource: it has no resource-level permissions for these two actions. Off means no statement.
      var.tracing_enabled ? [local.xray_statement] : [],
    )
  })
}

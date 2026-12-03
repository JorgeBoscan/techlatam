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
          Sid      = "ReadOwnParameters"
          Effect   = "Allow"
          Action   = ["ssm:GetParameter", "ssm:GetParameters"]
          Resource = var.api_parameter_arns
        },
      ],
      var.api_kms_key_arn != null ? [{
        Sid      = "DecryptOwnParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = var.api_kms_key_arn
      }] : [],
    )
  })
}

# --- mcp ----------------------------------------------------------------

resource "aws_iam_role" "mcp" {
  name_prefix        = "${var.name_prefix}-mcp-"
  assume_role_policy = local.lambda_assume_role_policy
  tags               = var.tags
}

# Built the same way as the api policy above, from mcp's own inputs. If
# var.api_parameter_arns and var.mcp_parameter_arns happen to be equal
# today, this policy's rendered JSON equals the api policy's — that is a
# coincidence of today's inputs, not a reason to collapse the two roles
# into one: the two functions will diverge the first time either gains a
# capability the other does not need, and having two roles already in
# place means that divergence is a one-line change, not a migration.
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
        {
          Sid      = "ReadOwnParameters"
          Effect   = "Allow"
          Action   = ["ssm:GetParameter", "ssm:GetParameters"]
          Resource = var.mcp_parameter_arns
        },
      ],
      var.mcp_kms_key_arn != null ? [{
        Sid      = "DecryptOwnParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = var.mcp_kms_key_arn
      }] : [],
    )
  })
}

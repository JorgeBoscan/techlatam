# iam.tf — the ingest function's own execution role (T017, FR-008). No
# sharing with infra/modules/api's "api" or "mcp" roles: a compromised
# component must not reach another component's parameters or log group.
# This policy grants no wildcard resource and no permission to create,
# change or delete infrastructure — a runtime role only.
#
# Built with plain `jsonencode`, not `data "aws_iam_policy_document"` — see
# infra/modules/api/iam.tf's comment: under `mock_provider "aws" {}`
# (ingest.tftest.hcl) that data source is itself mocked, so its `.json`
# output would be a mock placeholder rather than the real rendered policy.
# `jsonencode` is a core Terraform function, unaffected by provider
# mocking, so the real document is what both `terraform validate` and
# `terraform test` see.

resource "aws_iam_role" "ingest" {
  name_prefix = "${var.name_prefix}-ingest-"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow"
      Action    = "sts:AssumeRole"
      Principal = { Service = "lambda.amazonaws.com" }
    }]
  })
  tags = var.tags
}

resource "aws_iam_role_policy" "ingest" {
  name = "${var.name_prefix}-ingest-policy"
  role = aws_iam_role.ingest.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat(
      [
        {
          Sid      = "WriteOwnLogGroup"
          Effect   = "Allow"
          Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
          Resource = "${aws_cloudwatch_log_group.ingest.arn}:*"
        },
        {
          Sid      = "ReadOwnParameters"
          Effect   = "Allow"
          Action   = ["ssm:GetParameter", "ssm:GetParameters"]
          Resource = var.parameter_arns
        },
      ],
      var.kms_key_arn != null ? [{
        Sid      = "DecryptOwnParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = var.kms_key_arn
      }] : [],
      # X-Ray needs "*" as the resource: it has no resource-level permissions for these two actions. Off means no statement.
      var.tracing_enabled ? [{
        Sid      = "WriteXRayTraces"
        Effect   = "Allow"
        Action   = ["xray:PutTraceSegments", "xray:PutTelemetryRecords"]
        Resource = "*"
      }] : [],
    )
  })
}

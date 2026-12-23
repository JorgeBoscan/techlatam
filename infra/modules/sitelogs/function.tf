# function.tf — the daily sitestats function (cmd/sitestats): one Lambda, its
# schedule, its log group, its alarm and its own execution role. Same shape as
# infra/modules/ingest (arm64, provided.al2023, placeholder artifact replaced by
# the deploy workflow, no VPC, no function URL). It reads the previous UTC day's
# log files from the bucket (S3 read-only, AGENTS.md exception 8) and writes
# daily totals to the database.

resource "aws_cloudwatch_event_rule" "schedule" {
  name_prefix         = "${var.name_prefix}-sitestats-"
  description         = "Triggers the ${var.name_prefix}-sitestats daily summary run."
  schedule_expression = var.schedule_expression
  state               = var.schedule_enabled ? "ENABLED" : "DISABLED"
  tags                = var.tags
}

resource "aws_cloudwatch_event_target" "sitestats" {
  rule = aws_cloudwatch_event_rule.schedule.name
  arn  = aws_lambda_function.sitestats.arn
}

resource "aws_lambda_permission" "schedule" {
  statement_id  = "AllowEventBridgeInvokeSitestats"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.sitestats.function_name
  principal     = "events.amazonaws.com"
  source_arn    = aws_cloudwatch_event_rule.schedule.arn
}

data "archive_file" "placeholder" {
  type        = "zip"
  source_file = "${path.module}/placeholder/bootstrap"
  output_path = "${path.module}/placeholder/bootstrap.zip"
}

resource "aws_cloudwatch_log_group" "sitestats" {
  # checkov:skip=CKV_AWS_158:CloudWatch already encrypts at rest with an AWS-managed key; no customer-managed KMS key is provisioned (no paid resource without approval). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_338:Short retention on purpose, as for every function here: log storage must not become a surprise line in the cost budget. This function logs counts only, never a log line, address or user agent. Review by 2027-05-30.
  name              = "/aws/lambda/${var.name_prefix}-sitestats"
  retention_in_days = var.log_retention_in_days
  tags              = var.tags
}

resource "aws_lambda_function" "sitestats" {
  # checkov:skip=CKV_AWS_50:X-Ray tracing is an added cost not approved. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_117:No VPC, by design: it reaches the database and S3 over the internet like every function here, and a VPC would need a NAT gateway (forbidden). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_116:A dead-letter queue needs SQS/SNS, not approved; a failed run raises the Errors alarm below and the next day's run is independent. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_173:Environment variables are encrypted at rest with an AWS-managed key and never hold a secret; no customer-managed KMS key is provisioned. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_272:Code signing needs a signing profile, not approved; the deploy workflow ships the artifact. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_115:No reserved concurrency: one scheduled daily run, no public invocation path, and re-running a day replaces its totals, so an overlap is harmless. Review by 2027-05-30.
  function_name = "${var.name_prefix}-sitestats"
  role          = aws_iam_role.sitestats.arn
  runtime       = "provided.al2023"
  architectures = ["arm64"]
  handler       = "bootstrap"

  filename         = data.archive_file.placeholder.output_path
  source_code_hash = data.archive_file.placeholder.output_base64sha256

  memory_size = var.memory_size
  timeout     = var.timeout

  environment {
    # The module's own keys win over the caller's. SITE_LOGS_EXPIRY_DAYS is the
    # bucket lifecycle's number (main.tf): the function refuses a log day older
    # than it, because those files are already gone. The budget pair is for the
    # daily spend snapshot (v1-55): both or neither, like the API's.
    variables = merge(
      var.environment_variables,
      {
        SITE_LOGS_BUCKET      = aws_s3_bucket.logs.id
        SITE_LOGS_PREFIX      = var.log_prefix
        SITE_HOST             = var.site_host
        SITE_LOGS_EXPIRY_DAYS = tostring(var.log_expiry_days)
      },
      var.budget_name != "" ? {
        AWS_BUDGET_NAME = var.budget_name
        AWS_ACCOUNT_ID  = data.aws_caller_identity.current.account_id
      } : {},
    )
  }

  logging_config {
    log_format = "JSON"
    log_group  = aws_cloudwatch_log_group.sitestats.name
  }

  lifecycle {
    # Code only: the deploy workflow owns the artifact (update-function-code).
    ignore_changes = [filename, source_code_hash, image_uri]
  }

  tags = var.tags
}

# A summary run is never retried: the next day's run is independent and a day
# can be re-run by hand.
resource "aws_lambda_function_event_invoke_config" "sitestats" {
  function_name                = aws_lambda_function.sitestats.function_name
  maximum_retry_attempts       = 0
  maximum_event_age_in_seconds = 3600
}

resource "aws_cloudwatch_metric_alarm" "errors" {
  alarm_name          = "${var.name_prefix}-sitestats-errors"
  alarm_description   = "The sitestats function ended an invocation with an error."
  namespace           = "AWS/Lambda"
  metric_name         = "Errors"
  dimensions          = { FunctionName = aws_lambda_function.sitestats.function_name }
  statistic           = "Sum"
  period              = 86400
  evaluation_periods  = 1
  threshold           = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"
  alarm_actions       = [var.alarm_topic_arn]
  tags                = var.tags
}

# --- The function's own role: this bucket (read-only), its log group, the
# database parameter, and (v1-55) one read-only action on the one budget. No
# wildcard resource, no write on the bucket. Plain
# jsonencode, as in the other modules, so the tests see the real document.
resource "aws_iam_role" "sitestats" {
  name_prefix = "${var.name_prefix}-sitestats-"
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

locals {
  # The daily spend snapshot (v1-55, AGENTS.md outbound exception 4): the same one read-only action on the one
  # budget's ARN as the API role, and none without a budget name.
  budget_statements = var.budget_name != "" ? [{
    Sid      = "ReadOwnBudget"
    Effect   = "Allow"
    Action   = ["budgets:ViewBudget"]
    Resource = "arn:aws:budgets::${data.aws_caller_identity.current.account_id}:budget/${var.budget_name}"
  }] : []
}

resource "aws_iam_role_policy" "sitestats" {
  name = "${var.name_prefix}-sitestats-policy"
  role = aws_iam_role.sitestats.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat(
      [
        {
          Sid      = "WriteOwnLogGroup"
          Effect   = "Allow"
          Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
          Resource = "${aws_cloudwatch_log_group.sitestats.arn}:*"
        },
        {
          Sid      = "ReadOwnParameters"
          Effect   = "Allow"
          Action   = ["ssm:GetParameter", "ssm:GetParameters"]
          Resource = var.parameter_arns
        },
        {
          Sid       = "ListLogPrefix"
          Effect    = "Allow"
          Action    = "s3:ListBucket"
          Resource  = aws_s3_bucket.logs.arn
          Condition = { StringLike = { "s3:prefix" = ["${var.log_prefix}*"] } }
        },
        {
          Sid      = "ReadLogObjects"
          Effect   = "Allow"
          Action   = "s3:GetObject"
          Resource = "${aws_s3_bucket.logs.arn}/${var.log_prefix}*"
        },
      ],
      local.budget_statements,
      var.kms_key_arn != null ? [{
        Sid      = "DecryptOwnParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = var.kms_key_arn
      }] : [],
    )
  })
}

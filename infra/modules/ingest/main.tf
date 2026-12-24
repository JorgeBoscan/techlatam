# main.tf — the ingest module: one daily-scheduled Lambda function running
# the collection run, its EventBridge schedule, its log group and its
# placeholder artifact (T016, T017). One concern per module (NFR-008); the
# role lives in iam.tf, same split infra/modules/api uses across
# main.tf/functions.tf/iam.tf.
#
# Pins match infra/envs/*/versions.tf exactly (NFR-006; the aws pin is not
# this work package's to change). Declared via required_providers only —
# no `provider` block — because the environment root configures providers
# and passes them into every module it calls (infra/modules/README.md).
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot
    }

    # Packages the inert placeholder artifact below into a deterministic
    # zip, same as infra/modules/api (T011 there, mirrored here). Pinned to
    # the exact version WP03 added; WP09 must regenerate
    # infra/envs/*/.terraform.lock.hcl to include archive's checksums
    # before this module can be wired into either environment root — it
    # is not present in either lock file yet.
    archive = {
      source  = "hashicorp/archive"
      version = "2.8.1" # exact pin; bump only via Dependabot
    }
  }
}

# --- Schedule (FR-005, ARCHITECTURE §1, §6.2) ------------------------------
#
# EventBridge, not a queue (C-008): the collection run is invoked directly
# by the schedule, once a day, with no fan-out. If a later mission needs
# per-source retries or a dead-letter queue at larger scale, ARCHITECTURE
# §6.2's own "scaling path" names SQS fan-out as the next step — not this
# module's job to anticipate.
#
# The expression is an input (var.schedule_expression), never a cron or
# rate literal here: ARCHITECTURE §6 lists per-source request limits (e.g.
# Get on Board's 20 req/5s per IP, Jobicy's 30 req/s), so how often this
# function runs is a source-politeness decision, not an implementation
# detail — dev and prod differ on purpose (research R10: a less frequent
# dev schedule) and must be free to differ without editing this module.
resource "aws_cloudwatch_event_rule" "schedule" {
  name_prefix         = "${var.name_prefix}-ingest-"
  description         = "Triggers the ${var.name_prefix}-ingest collection run."
  schedule_expression = var.schedule_expression

  # Manual lever for pausing collection without destroying the function or
  # its state (e.g. a source is misbehaving and needs a human to look
  # before the next run). This is NOT the spend kill switch — ARCHITECTURE
  # §16's AWS Budgets -> SNS -> killswitch Lambda automation, which zeroes
  # reserved concurrency across several functions, is out of scope for
  # this module (C-008) and operates at a different layer regardless of
  # this flag's value.
  state = var.schedule_enabled ? "ENABLED" : "DISABLED"

  tags = var.tags
}

resource "aws_cloudwatch_event_target" "ingest" {
  rule = aws_cloudwatch_event_rule.schedule.name
  arn  = aws_lambda_function.ingest.arn
}

# Scoped to this rule's own ARN as source_arn, not a wildcard principal —
# only this schedule may invoke this function, matching the least-privilege
# posture iam.tf applies to the function's own role.
resource "aws_lambda_permission" "schedule" {
  statement_id  = "AllowEventBridgeInvokeIngest"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.ingest.function_name
  principal     = "events.amazonaws.com"
  source_arn    = aws_cloudwatch_event_rule.schedule.arn
}

# --- Function (T017) --------------------------------------------------------
#
# Packaged once: a single inert placeholder (placeholder/bootstrap), not
# downloaded or built here — mirrors infra/modules/api's functions.tf.
# Deterministic zip (archive_file hashes the source file's content, not a
# timestamp) so a re-run of `terraform plan` against an unchanged
# placeholder never shows a diff on its own.
data "archive_file" "placeholder" {
  type        = "zip"
  source_file = "${path.module}/placeholder/bootstrap"
  output_path = "${path.module}/placeholder/bootstrap.zip"
}

resource "aws_cloudwatch_log_group" "ingest" {
  # checkov:skip=CKV_AWS_158:CloudWatch already encrypts at rest with an AWS-managed key; no customer-managed KMS key is provisioned in this mission (no paid resource without the maintainer's approval). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_338:Deliberately short of the 1-year floor, not an oversight — the US$10/month hard cost ceiling (charter Cost section; ARCHITECTURE §20.7's ~$2-6 budget has no room for a year of CloudWatch storage) and research R10's explicit 14-day dev / 30-day prod retention, set precisely so log storage does not become the surprise line in that budget. Nothing in this mission's logs is a compliance record requiring a year's retention: this function never logs CV content, contact details or payment data (none of which this mission stores at all, by the product guardrails). Review by 2027-05-30.
  name              = "/aws/lambda/${var.name_prefix}-ingest"
  retention_in_days = var.log_retention_in_days
  tags              = var.tags
}

resource "aws_lambda_function" "ingest" {
  # checkov:skip=CKV_AWS_50:Lambda tracing stays PassThrough on purpose (v1-65): Active mode records 1 request a second plus 5% and cannot be capped, so tracing is done by the Go tracer (var.tracing_enabled, capped at var.trace_monthly_cap roots a month in the database) and checkov sees no X-Ray config. See infra/COSTS.md. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_117:No VPC, by design (C-004, ARCHITECTURE §1, §6.2) — not deferred, structural; see the comment on the resource below. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_116:A dead-letter queue needs SQS/SNS; message queueing is explicitly out of scope for this mission (C-008) — a failed run is visible in cmd/ingest's own Postgres progress tracking (ARCHITECTURE §6.2), not a DLQ. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_173:Lambda environment variables are already encrypted at rest with an AWS-managed key, and never carry a secret value (C-006) — no customer-managed KMS key is provisioned in this mission. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_272:Code-signing needs a Code Signing Config and a signing profile, neither named by this WP's requirements; the placeholder artifact is inert and WP12's runbook verifies the real deploy. Review by 2027-05-30.
  function_name = "${var.name_prefix}-ingest"
  role          = aws_iam_role.ingest.arn

  runtime = "provided.al2023"
  # arm64: cheaper per millisecond than x86_64, same pairing as
  # infra/modules/api. Coupled to how WP10's deploy workflow builds the Go
  # binary — a function declared arm64 here with an amd64 binary uploaded
  # there fails at *invoke* time with an opaque error, not at apply time.
  architectures = ["arm64"]
  # Ignored by the custom (provided.al2023) runtime — there is no handler
  # lookup — but Lambda still requires a non-empty value; set to the
  # placeholder executable's own name by convention.
  handler = "bootstrap"

  filename         = data.archive_file.placeholder.output_path
  source_code_hash = data.archive_file.placeholder.output_base64sha256

  # NO adapter layer, unlike infra/modules/api/functions.tf. cmd/ingest is
  # a plain `main()` with no HTTP listener (it is invoked, not served) —
  # the AWS Lambda Web Adapter layer exists to front an already-running
  # net/http server, which this function never starts. The adapter layer
  # belongs in infra/modules/api, not here; copying it onto this function
  # would be the wrong fix for the inconsistency a later reader might
  # notice (see README.md).
  #
  # No `layers` attribute at all — not an empty list, which would still be
  # a layers argument for a resource that has none.

  memory_size = var.memory_size
  # A daily collection run needs more time than a request/response
  # function (ARCHITECTURE §6.2: "~100 companies + a few job boards finish
  # in seconds to a couple of minutes", up to Lambda's own 15-minute cap).
  # If a real run ever approaches this ceiling, §6.2 already names the
  # intended response — move the same binary to a scheduled Fargate task —
  # not raising this timeout indefinitely.
  timeout = var.timeout
  # Reserved concurrency of 1 (R10; dev is -1 for now, README.md): with a
  # ceiling of 1, a second invocation while the first is still running is
  # THROTTLED, not queued. That is the desired behaviour for this
  # function, not a defect — it protects the third-party sources in §6
  # from a second run hammering them while the first is still in flight.
  # Do not raise this to "fix" the throttle.
  reserved_concurrent_executions = var.reserved_concurrent_executions

  environment {
    # No module-owned key to protect here (no adapter, no fixed port,
    # unlike functions.tf's merge() of var.api_environment_variables /
    # var.mcp_environment_variables with AWS_LWA_PORT etc.) — every key
    # in this map is caller-supplied (environment name, SSM parameter
    # paths this function reads; never a secret, C-006), so a plain
    # assignment carries no precedence question. If a module-owned key
    # is ever added here, follow functions.tf's pattern exactly:
    # merge(var.environment_variables, { <module keys> }) so the
    # module's own keys win, never the caller's.
    # The module's own keys go last so a caller's value cannot override them.
    variables = merge(var.environment_variables, {
      TRACING_ENABLED   = tostring(var.tracing_enabled)
      TRACE_MONTHLY_CAP = tostring(var.trace_monthly_cap)
    })
  }

  # PassThrough always (v1-65): Lambda records nothing itself. Active mode samples 1 request a second plus 5%, which
  # cannot be configured, so it could not be capped. The Go tracer sends its own segments, within TRACE_MONTHLY_CAP.
  tracing_config {
    mode = "PassThrough"
  }

  logging_config {
    log_format = "JSON"
    log_group  = aws_cloudwatch_log_group.ingest.name
  }

  # No VPC configuration at all, by design (C-004, ARCHITECTURE §1, §6.2):
  # this function contacts third-party sources over the internet
  # (Greenhouse, Lever, Ashby, job boards...) and needs no VPC or NAT
  # gateway to do so — a Lambda function outside a VPC already has direct
  # internet access for outbound calls. Adding a VPC "for egress control"
  # would add a NAT gateway (a paid, always-on resource forbidden by
  # infra/AGENTS.md) for a capability this function already has.
  #
  # No `aws_lambda_function_url` and no API Gateway route anywhere in this
  # module: this function is invoked by the schedule only. A public
  # invocation path in front of the collection run would be an
  # unauthenticated route that could trigger (or spam) real outbound
  # requests to every configured source on demand.

  lifecycle {
    # Code only — mirrors infra/modules/api/functions.tf exactly. WP10's
    # deploy workflow owns the real artifact via `update-function-code` +
    # `publish-version` and never touches Terraform; without this, every
    # deploy would show as drift and the next `apply` would silently
    # redeploy the placeholder over real code (FR-016). memory_size,
    # timeout, environment and reserved_concurrent_executions are
    # deliberately NOT listed here — a change to any of them must still
    # show as drift.
    ignore_changes = [
      filename,
      source_code_hash,
      image_uri,
    ]
  }

  tags = var.tags
}

# --- Failure handling -------------------------------------------------------
#
# One ingest per invocation, never retried: an async retry would re-run a
# whole collection against third-party sources minutes after the first, and
# the schedule runs again anyway. A failed run is reported by the alarm below.
resource "aws_lambda_function_event_invoke_config" "ingest" {
  function_name                = aws_lambda_function.ingest.function_name
  maximum_retry_attempts       = 0
  maximum_event_age_in_seconds = 3600
}

# Errors counts invocations that ended in a function error (cmd/ingest returns
# its run error to the Lambda runtime). Any error in one day notifies the
# alerts topic; no data (a day with no invocation) is not an alarm. The first
# ten standard alarms in an account are free (infra/COSTS.md).
resource "aws_cloudwatch_metric_alarm" "errors" {
  alarm_name          = "${var.name_prefix}-ingest-errors"
  alarm_description   = "The ingest function ended an invocation with an error."
  namespace           = "AWS/Lambda"
  metric_name         = "Errors"
  dimensions          = { FunctionName = aws_lambda_function.ingest.function_name }
  statistic           = "Sum"
  period              = 86400
  evaluation_periods  = 1
  threshold           = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"
  alarm_actions       = [var.alarm_topic_arn]
  tags                = var.tags
}

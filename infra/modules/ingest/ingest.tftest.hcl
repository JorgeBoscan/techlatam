# ingest.tftest.hcl — behavioural assertions with no credential and no
# real AWS state (research.md R2): the schedule expression, the
# concurrency ceiling, the invoke permission's scoping, the ignore_changes
# scope (both halves on one fixture), and the absence of a function URL
# and of any adapter layer — covering what this WP's requirements name
# and what no offline command otherwise catches (T018).
#
# Mocked values are obviously fake (reserved example AWS account ids) so
# this file carries nothing private (C-005). `mock_provider "aws" {}`
# mocks every AWS call; the `hashicorp/archive` provider is NOT mocked —
# `data.archive_file.placeholder` really zips the committed
# `placeholder/bootstrap` file on disk, which needs no credential and
# touches no network (research R2 still holds).

mock_provider "aws" {}

# A base fixture shared (by copy) across most runs below, representative
# of dev-sized inputs (research R10).
variables {
  name_prefix                    = "tl-dev"
  tags                           = { environment = "dev", mission = "v0-07-aws-deployment" }
  schedule_expression            = "rate(1 day)"
  schedule_enabled               = true
  memory_size                    = 256
  timeout                        = 300
  reserved_concurrent_executions = 1
  log_retention_in_days          = 14
  parameter_arns                 = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
  kms_key_arn                    = null
  environment_variables          = { ENVIRONMENT = "dev" }
  alarm_topic_arn                = "arn:aws:sns:us-east-2:000000000000:tl-dev-budget-alerts"
}

# --- Schedule expression (FR-005) ------------------------------------------
# Group 1: dev-sized fixture. Group 2 (below) repeats with an entirely
# different expression, proving the assertion reads the input, not a
# constant that happens to match this one fixture
# (acceptance-criteria-non-vacuity).

run "dev_fixture" {
  command = plan

  # The rule's `arn` is a provider-computed attribute, unknown until
  # after create even under mock_provider (confirmed by hand: a bare
  # `command = plan` run cannot compare two not-yet-created resources'
  # computed attributes to each other) — overridden here with
  # `override_during = plan` only so the source_arn-scoping assertion
  # below has a known value to compare against during `plan`, the same
  # way ignore_scope_setup overrides ARNs after a real `apply`.
  override_resource {
    target          = aws_cloudwatch_event_rule.schedule
    override_during = plan
    values = {
      arn = "arn:aws:events:us-east-2:000000000000:rule/tl-dev-ingest-schedule"
    }
  }

  assert {
    condition     = aws_cloudwatch_event_rule.schedule.schedule_expression == var.schedule_expression
    error_message = "the rule's schedule_expression must come from var.schedule_expression, never a literal"
  }
  assert {
    condition     = aws_cloudwatch_event_rule.schedule.state == "ENABLED"
    error_message = "schedule_enabled = true must map to EventBridge rule state ENABLED"
  }
  assert {
    condition     = aws_lambda_function.ingest.reserved_concurrent_executions == var.reserved_concurrent_executions
    error_message = "reserved_concurrent_executions must come from the input, never a literal"
  }
  assert {
    condition     = aws_lambda_permission.schedule.source_arn == aws_cloudwatch_event_rule.schedule.arn
    error_message = "the invoke permission must be scoped to the schedule rule's own ARN, not a wildcard principal"
  }
  assert {
    condition     = aws_lambda_permission.schedule.principal == "events.amazonaws.com"
    error_message = "only EventBridge may invoke this function"
  }
}

run "prod_fixture_control" {
  command = plan

  variables {
    name_prefix           = "tl-prod"
    tags                  = { environment = "prod", mission = "v0-07-aws-deployment" }
    schedule_expression   = "cron(0 7 * * ? *)"
    memory_size           = 512
    timeout               = 600
    log_retention_in_days = 30
    # Research R10 actually sets reserved concurrency to 1 in BOTH dev and
    # prod for this function (unlike api/mcp, which differ by
    # environment) — a control fixture that kept it at 1 here would prove
    # nothing about whether the assertion reads the input or a matching
    # literal. 3 is a synthetic value chosen only so this control run
    # exercises a different number than the base fixture; it does not
    # describe a real environment.
    reserved_concurrent_executions = 3
  }

  assert {
    condition     = aws_cloudwatch_event_rule.schedule.schedule_expression == "cron(0 7 * * ? *)"
    error_message = "a hardcoded schedule_expression would fail this control (a different fixture, different expected value)"
  }
  assert {
    condition     = aws_lambda_function.ingest.reserved_concurrent_executions == 3
    error_message = "a hardcoded reserved_concurrent_executions would fail this control (different fixture, different expected value)"
  }
}

# --- No reservation: -1 is accepted, any other negative is not -------------
# Dev's temporary exception (docs/DECISIONS.md, 2026-12-03).

run "no_reservation_accepted" {
  command = plan

  variables {
    reserved_concurrent_executions = -1
  }

  assert {
    condition     = aws_lambda_function.ingest.reserved_concurrent_executions == -1
    error_message = "-1 (no reservation) must reach the ingest function unchanged"
  }
}

run "other_negative_rejected" {
  command = plan

  variables {
    reserved_concurrent_executions = -2
  }

  expect_failures = [
    var.reserved_concurrent_executions,
  ]
}

run "schedule_disabled" {
  command = plan

  variables {
    schedule_enabled = false
  }

  assert {
    condition     = aws_cloudwatch_event_rule.schedule.state == "DISABLED"
    error_message = "schedule_enabled = false must map to EventBridge rule state DISABLED — the manual pause lever"
  }
}

# --- No adapter layer (T017) ------------------------------------------------
# `layers` is Optional, not Computed, on aws_lambda_function (confirmed by
# hand against the real provider schema while writing this test): when
# main.tf never sets it at all, Terraform core plans it as null, never an
# empty list — so the correct assertion is `== null`, not `length(...) ==
# 0`. `architectures` is the sanity companion (acceptance-criteria-non-
# vacuity, same technique infra/modules/api's no_vpc_config run uses):
# it is genuinely configured with one element on this same resource, so
# these assertions are not vacuously true for every attribute of this
# type.

run "no_adapter_layer" {
  command = plan

  assert {
    condition     = aws_lambda_function.ingest.layers == null
    error_message = "the ingest function must declare no `layers` attribute at all (no adapter layer — cmd/ingest is invoked, not served; see main.tf and README.md)"
  }
  assert {
    condition     = length(aws_lambda_function.ingest.architectures) == 1
    error_message = "sanity companion: this same resource type must show a genuinely non-empty list for a real attribute, so the layers assertion above is not vacuously true for every list attribute"
  }
}

# --- No function URL (T017) -------------------------------------------------
# `aws_lambda_function_url.ingest` cannot be referenced here: it is never
# declared in main.tf, and referencing an undeclared resource address is
# a configuration error, not a false assertion (confirmed by hand while
# writing this test) — there is no way to runtime-assert "this resource
# type exists nowhere in the configuration" without first declaring it,
# which would defeat the purpose. testdata/absence_fixture/main.tf
# declares exactly that resource type in a throwaway sibling module, so
# this run proves the assertion syntax genuinely detects a function URL
# when one exists. The real module's absence is enforced statically, by
# a command scoped to exclude this very fixture (or it would flag on
# itself):
#
#   grep -rn 'aws_lambda_function_url' infra/modules/ingest --include='*.tf' --exclude-dir=testdata
#
# finding nothing but a comment in main.tf, not by `terraform test`.
# Checked in this WP's Test Strategy; not yet run in CI — WP11 owns
# wiring repo-level greps like this one into
# .github/workflows/ci.yml's terraform job.

run "function_url_positive_control" {
  command = plan

  module {
    source = "./testdata/absence_fixture"
  }

  assert {
    condition     = aws_lambda_function_url.fixture.authorization_type == "AWS_IAM"
    error_message = "positive control: a declared function URL must be visible to this test file's assertion syntax — otherwise the real module's absence of one would not actually be evidence of anything"
  }
}

# --- No VPC (C-004) ---------------------------------------------------------
# Paired with the same architectures sanity companion as the layers run
# above (same resource, same companion, not repeated per function.tf's
# own comment).

run "no_vpc_config" {
  command = plan

  assert {
    condition     = length(aws_lambda_function.ingest.vpc_config) == 0
    error_message = "ingest function must declare no vpc_config at all (C-004, ARCHITECTURE §1, §6.2) — no VPC by design, and none is needed for outbound calls to third-party sources"
  }
  assert {
    condition     = length(aws_lambda_function.ingest.architectures) == 1
    error_message = "sanity companion: length() must see the genuinely configured, non-empty architectures list on this same resource type"
  }
}

# --- Ignore scope (FR-016) — both halves on one fixture --------------------
# "ignore_scope_setup" applies the base fixture, producing a prior state.
# "ignore_scope_change" then plans with every configuration attribute
# changed (memory, timeout, concurrency, environment) AND the
# archive_file data source overridden to a different, fake "new code"
# value. In one run block, over that one fixture:
#   - the configuration attributes must plan to their NEW values (not
#     ignored — a real change would apply);
#   - filename/source_code_hash must plan to their OLD (applied) values,
#     never the fake override (ignored — a code deploy is not drift).
# One assertion without the other is vacuous (`ignore_changes = all`
# passes the second half trivially); this run requires both to pass.
# Widening `ignore_changes` to `all` by hand was tried while writing this
# test and turns this whole run red, exactly as intended — see the
# handover note for the transcript.

run "ignore_scope_setup" {
  command = apply

  # Mock-generated attribute values are not ARN-shaped by default, and
  # every ARN below is validated by the provider even under
  # mock_provider — override each one so `apply` (needed here to create
  # the prior state the next run's plan compares against) succeeds.
  override_resource {
    target = aws_iam_role.ingest
    values = { arn = "arn:aws:iam::000000000000:role/tl-dev-ingest-role" }
  }
  override_resource {
    target = aws_cloudwatch_event_rule.schedule
    values = { arn = "arn:aws:events:us-east-2:000000000000:rule/tl-dev-ingest-schedule" }
  }
  override_resource {
    target = aws_lambda_function.ingest
    values = { arn = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-ingest" }
  }
}

run "ignore_scope_change" {
  command = plan

  variables {
    memory_size                    = 512
    timeout                        = 600
    reserved_concurrent_executions = 2
    environment_variables          = { ENVIRONMENT = "dev", EXTRA = "added-after-deploy" }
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
    condition     = aws_lambda_function.ingest.memory_size == 512
    error_message = "memory_size must NOT be in ignore_changes — a config change must still plan as a change"
  }
  assert {
    condition     = aws_lambda_function.ingest.timeout == 600
    error_message = "timeout must NOT be in ignore_changes"
  }
  assert {
    condition     = aws_lambda_function.ingest.environment[0].variables["EXTRA"] == "added-after-deploy"
    error_message = "environment must NOT be in ignore_changes"
  }
  assert {
    condition     = aws_lambda_function.ingest.reserved_concurrent_executions == 2
    error_message = "reserved_concurrent_executions must NOT be in ignore_changes"
  }

  # Code attributes: ignored, so the plan keeps the applied (old) values
  # and never adopts the override's fake "new build" values — this is the
  # single most important pair of assertions in this work package. Widen
  # `ignore_changes` to `all` by hand and this whole run goes red, because
  # the config assertions above would then ALSO see the old values.
  assert {
    condition     = aws_lambda_function.ingest.filename != "/tmp/fake-changed-build/bootstrap.zip"
    error_message = "filename MUST be in ignore_changes — a code deploy must never show as drift"
  }
  assert {
    condition     = aws_lambda_function.ingest.source_code_hash != "0000000000000000000000000000000000000000000000000000000="
    error_message = "source_code_hash MUST be in ignore_changes — a code deploy must never show as drift"
  }
}

# --- Failure handling: no async retries, one Errors alarm ------------------
run "no_retries_and_errors_alarm" {
  command = plan

  assert {
    condition     = aws_lambda_function_event_invoke_config.ingest.maximum_retry_attempts == 0
    error_message = "a failed ingest invocation must never be retried"
  }
  assert {
    condition     = aws_lambda_function_event_invoke_config.ingest.maximum_event_age_in_seconds == 3600
    error_message = "an ingest event older than an hour must be dropped, never run late"
  }
  assert {
    condition     = aws_lambda_function_event_invoke_config.ingest.function_name == "tl-dev-ingest"
    error_message = "the invoke config must belong to the ingest function"
  }
  assert {
    condition = (
      aws_cloudwatch_metric_alarm.errors.namespace == "AWS/Lambda"
      && aws_cloudwatch_metric_alarm.errors.metric_name == "Errors"
      && aws_cloudwatch_metric_alarm.errors.dimensions["FunctionName"] == "tl-dev-ingest"
      && aws_cloudwatch_metric_alarm.errors.statistic == "Sum"
      && aws_cloudwatch_metric_alarm.errors.threshold == 1
      && aws_cloudwatch_metric_alarm.errors.period == 86400
      && aws_cloudwatch_metric_alarm.errors.treat_missing_data == "notBreaching"
    )
    error_message = "the alarm must watch Errors (Sum >= 1 per day) of the ingest function and ignore missing data"
  }
  assert {
    condition     = aws_cloudwatch_metric_alarm.errors.alarm_actions == toset([var.alarm_topic_arn]) || aws_cloudwatch_metric_alarm.errors.alarm_actions == tolist([var.alarm_topic_arn])
    error_message = "the alarm must notify exactly the topic it is given"
  }
}

# --- Tracing switch (v1-34): off by default, on only by the one variable ----

run "tracing_off_by_default" {
  command = plan

  assert {
    condition     = aws_lambda_function.ingest.tracing_config[0].mode == "PassThrough"
    error_message = "tracing must be PassThrough with the default."
  }
  assert {
    condition     = aws_lambda_function.ingest.environment[0].variables["TRACING_ENABLED"] == "false"
    error_message = "TRACING_ENABLED must be false with the default."
  }
  assert {
    condition     = !strcontains(aws_iam_role_policy.ingest.policy, "xray:")
    error_message = "no X-Ray statement may exist with tracing off."
  }
}

run "trace_cap_reaches_the_env" {
  command = plan

  variables {
    tracing_enabled   = true
    trace_monthly_cap = 123
  }

  assert {
    condition     = aws_lambda_function.ingest.environment[0].variables["TRACE_MONTHLY_CAP"] == "123"
    error_message = "trace_monthly_cap must be passed to TRACE_MONTHLY_CAP."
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
    condition     = aws_lambda_function.ingest.tracing_config[0].mode == "PassThrough"
    error_message = "Lambda tracing must stay PassThrough even when the tracer is switched on (v1-65: Active cannot be capped)."
  }
  assert {
    condition     = aws_lambda_function.ingest.environment[0].variables["TRACE_MONTHLY_CAP"] == "40000"
    error_message = "TRACE_MONTHLY_CAP must reach the function, default 40000."
  }
  assert {
    condition     = aws_lambda_function.ingest.environment[0].variables["TRACING_ENABLED"] == "true"
    error_message = "TRACING_ENABLED must be true when switched on."
  }
  assert {
    condition     = strcontains(aws_iam_role_policy.ingest.policy, "xray:PutTraceSegments") && strcontains(aws_iam_role_policy.ingest.policy, "xray:PutTelemetryRecords")
    error_message = "the role must be allowed to write traces when tracing is on."
  }
}

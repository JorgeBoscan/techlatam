# sitelogs.tftest.hcl — behavioural assertions with no credential and no real
# AWS state: the log bucket is private and every object expires; the bucket
# policy lets only the log delivery service write, only under the log prefix;
# the sitestats role can only read that prefix; the delivery's fields carry no
# query string and no cookie and include c-country; and the expiry the function
# is told is the number the lifecycle rule enforces (one variable, two uses).
#
# Runs use `apply` against mocked providers (nothing leaves the machine): a
# mocked ARN is only known after apply, and the IAM and bucket policies embed
# several of them. Mocked values are obviously fake (reserved example account
# ids). The hashicorp/archive provider is not mocked: it zips the committed
# placeholder on disk.

# Mocked computed values must look like real ARNs (the provider validates them).
mock_provider "aws" {
  mock_resource "aws_s3_bucket" {
    defaults = {
      id  = "tl-dev-site-logs-example"
      arn = "arn:aws:s3:::tl-dev-site-logs-example"
    }
  }
  mock_resource "aws_iam_role" {
    defaults = {
      arn = "arn:aws:iam::000000000000:role/tl-dev-sitestats-example"
    }
  }
  mock_resource "aws_cloudwatch_log_group" {
    defaults = {
      arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-sitestats"
    }
  }
  mock_resource "aws_cloudwatch_event_rule" {
    defaults = {
      arn = "arn:aws:events:us-east-2:000000000000:rule/tl-dev-sitestats-example"
    }
  }
  mock_resource "aws_lambda_function" {
    defaults = {
      arn = "arn:aws:lambda:us-east-2:000000000000:function:tl-dev-sitestats"
    }
  }
  mock_data "aws_caller_identity" {
    defaults = {
      account_id = "000000000000"
    }
  }
}
mock_provider "aws" {
  alias = "us_east_1"
  mock_resource "aws_cloudwatch_log_delivery_destination" {
    defaults = {
      arn = "arn:aws:logs:us-east-1:000000000000:delivery-destination:tl-dev-site-access-s3"
    }
  }
}

variables {
  name_prefix           = "tl-dev"
  tags                  = { environment = "dev", mission = "v1-24-ops-data" }
  distribution_arn      = "arn:aws:cloudfront::000000000000:distribution/EDFDVBD6EXAMPLE"
  site_host             = "dev.example.test"
  log_expiry_days       = 3
  log_prefix            = "site-logs/"
  schedule_expression   = "cron(30 3 * * ? *)"
  schedule_enabled      = true
  memory_size           = 256
  timeout               = 120
  log_retention_in_days = 14
  parameter_arns        = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
  environment_variables = { LOG_LEVEL = "info" }
  alarm_topic_arn       = "arn:aws:sns:us-east-2:000000000000:tl-dev-budget-alerts"
}

# --- The bucket: private, encrypted, no ACLs, every object expires ----------
run "bucket_is_private_and_expires" {
  command = apply

  assert {
    condition = alltrue([
      aws_s3_bucket_public_access_block.logs.block_public_acls,
      aws_s3_bucket_public_access_block.logs.block_public_policy,
      aws_s3_bucket_public_access_block.logs.ignore_public_acls,
      aws_s3_bucket_public_access_block.logs.restrict_public_buckets,
    ])
    error_message = "all four public-access settings must be on"
  }
  assert {
    condition     = aws_s3_bucket_ownership_controls.logs.rule[0].object_ownership == "BucketOwnerEnforced"
    error_message = "ACLs must be disabled (BucketOwnerEnforced)"
  }
  assert {
    condition     = one(aws_s3_bucket_server_side_encryption_configuration.logs.rule).apply_server_side_encryption_by_default[0].sse_algorithm == "AES256"
    error_message = "objects must be encrypted with SSE-S3"
  }
  assert {
    condition     = one(aws_s3_bucket_lifecycle_configuration.logs.rule).status == "Enabled" && one(aws_s3_bucket_lifecycle_configuration.logs.rule).expiration[0].days == var.log_expiry_days
    error_message = "one enabled lifecycle rule must expire every object after var.log_expiry_days"
  }
  assert {
    condition     = one(aws_s3_bucket_lifecycle_configuration.logs.rule).abort_incomplete_multipart_upload[0].days_after_initiation == 1
    error_message = "incomplete uploads must be aborted after 1 day"
  }
}

# --- One source for the expiry: the function's number is the lifecycle's ----
run "expiry_single_source_3" {
  command = apply

  assert {
    condition     = aws_lambda_function.sitestats.environment[0].variables["SITE_LOGS_EXPIRY_DAYS"] == tostring(one(aws_s3_bucket_lifecycle_configuration.logs.rule).expiration[0].days)
    error_message = "the function's SITE_LOGS_EXPIRY_DAYS must equal the bucket lifecycle's expiration days"
  }
  assert {
    condition     = aws_lambda_function.sitestats.environment[0].variables["SITE_LOGS_EXPIRY_DAYS"] == "3"
    error_message = "gate 1 sets 3 days"
  }
}

# A different value proves the equality reads the input, not a literal 3.
run "expiry_single_source_5" {
  command = apply

  variables {
    log_expiry_days = 5
  }

  assert {
    condition     = aws_lambda_function.sitestats.environment[0].variables["SITE_LOGS_EXPIRY_DAYS"] == tostring(one(aws_s3_bucket_lifecycle_configuration.logs.rule).expiration[0].days)
    error_message = "the function's SITE_LOGS_EXPIRY_DAYS must equal the bucket lifecycle's expiration days"
  }
  assert {
    condition     = one(aws_s3_bucket_lifecycle_configuration.logs.rule).expiration[0].days == 5
    error_message = "the lifecycle expiry must follow var.log_expiry_days"
  }
}

run "expiry_out_of_range_refused" {
  command = plan

  variables {
    log_expiry_days = 8
  }

  expect_failures = [var.log_expiry_days]
}

run "expiry_zero_refused" {
  command = plan

  variables {
    log_expiry_days = 0
  }

  expect_failures = [var.log_expiry_days]
}

# --- Bucket policy: only the log delivery service, only the prefix ----------
run "bucket_policy_write_only_by_delivery" {
  command = apply

  assert {
    condition     = length(jsondecode(aws_s3_bucket_policy.logs.policy).Statement) == 1
    error_message = "the bucket policy must carry exactly one statement"
  }
  assert {
    condition = (
      jsondecode(aws_s3_bucket_policy.logs.policy).Statement[0].Effect == "Allow"
      && jsondecode(aws_s3_bucket_policy.logs.policy).Statement[0].Principal == { Service = "delivery.logs.amazonaws.com" }
      && jsondecode(aws_s3_bucket_policy.logs.policy).Statement[0].Action == "s3:PutObject"
    )
    error_message = "only delivery.logs.amazonaws.com may s3:PutObject"
  }
  assert {
    condition     = jsondecode(aws_s3_bucket_policy.logs.policy).Statement[0].Resource == "${aws_s3_bucket.logs.arn}/site-logs/*"
    error_message = "the write grant must cover the log prefix only, not the whole bucket"
  }
  assert {
    condition = (
      jsondecode(aws_s3_bucket_policy.logs.policy).Statement[0].Condition.StringEquals["aws:SourceAccount"] == data.aws_caller_identity.current.account_id
      && jsondecode(aws_s3_bucket_policy.logs.policy).Statement[0].Condition.ArnEquals["aws:SourceArn"] == "arn:aws:logs:us-east-1:${data.aws_caller_identity.current.account_id}:delivery-source:tl-dev-site-access"
    )
    error_message = "the grant must be conditioned on this account and this environment's one delivery source ARN"
  }
}

# --- The delivery: fields, format, key layout --------------------------------
run "delivery_fields_and_layout" {
  command = apply

  assert {
    condition     = contains(aws_cloudwatch_log_delivery.site.record_fields, "c-country")
    error_message = "c-country must be delivered (no IP-to-country database)"
  }
  assert {
    condition     = !contains(aws_cloudwatch_log_delivery.site.record_fields, "cs-uri-query") && !contains(aws_cloudwatch_log_delivery.site.record_fields, "cs(Cookie)")
    error_message = "the query string and cookies must never be delivered"
  }
  assert {
    condition = toset(aws_cloudwatch_log_delivery.site.record_fields) == toset([
      "date", "time", "c-ip", "cs-method", "cs-uri-stem", "sc-status",
      "cs(Referer)", "cs(User-Agent)", "c-country", "sc-content-type",
    ])
    error_message = "the delivered fields must be exactly the approved list"
  }
  assert {
    condition     = aws_cloudwatch_log_delivery_destination.site.output_format == "w3c"
    error_message = "the output format must be w3c"
  }
  assert {
    condition     = aws_cloudwatch_log_delivery_source.site.log_type == "ACCESS_LOGS" && aws_cloudwatch_log_delivery_source.site.resource_arn == var.distribution_arn
    error_message = "the delivery source must be ACCESS_LOGS of the site distribution"
  }
  assert {
    condition     = aws_cloudwatch_log_delivery.site.s3_delivery_configuration[0].suffix_path == "{DistributionId}/{yyyy}/{MM}/{dd}" && !aws_cloudwatch_log_delivery.site.s3_delivery_configuration[0].enable_hive_compatible_path
    error_message = "keys must be <prefix>{DistributionId}/{yyyy}/{MM}/{dd}/..., the layout cmd/sitestats reads"
  }
  assert {
    condition     = aws_cloudwatch_log_delivery_destination.site.delivery_destination_configuration[0].destination_resource_arn == "${aws_s3_bucket.logs.arn}/site-logs"
    error_message = "the delivery must write under the log prefix of the log bucket"
  }
}

# --- The function: schedule, environment, role ------------------------------
run "function_environment_and_schedule" {
  command = apply

  variables {
    # A caller trying to override a module-owned key must lose.
    environment_variables = { LOG_LEVEL = "info", SITE_HOST = "evil.example.test", SITE_LOGS_BUCKET = "evil" }
  }

  assert {
    condition     = aws_cloudwatch_event_rule.schedule.schedule_expression == var.schedule_expression && aws_cloudwatch_event_rule.schedule.state == "ENABLED"
    error_message = "the schedule must come from the input"
  }
  assert {
    condition = (
      aws_lambda_function.sitestats.environment[0].variables["SITE_LOGS_BUCKET"] == aws_s3_bucket.logs.id
      && aws_lambda_function.sitestats.environment[0].variables["SITE_LOGS_PREFIX"] == "site-logs/"
      && aws_lambda_function.sitestats.environment[0].variables["SITE_HOST"] == "dev.example.test"
      && aws_lambda_function.sitestats.environment[0].variables["LOG_LEVEL"] == "info"
    )
    error_message = "the module's own environment keys must win and the caller's extras must pass through"
  }
  assert {
    condition     = aws_lambda_function.sitestats.runtime == "provided.al2023" && one(aws_lambda_function.sitestats.architectures) == "arm64" && aws_lambda_function.sitestats.memory_size == 256 && aws_lambda_function.sitestats.timeout == 120
    error_message = "arm64 provided.al2023, 256 MB, 120 s (gate 1)"
  }
  assert {
    condition     = aws_lambda_permission.schedule.principal == "events.amazonaws.com" && aws_lambda_permission.schedule.source_arn == aws_cloudwatch_event_rule.schedule.arn
    error_message = "only this schedule may invoke the function"
  }
}

run "role_reads_only_this_bucket" {
  command = apply

  assert {
    condition = alltrue([for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement :
    !anytrue([for a in flatten([s.Action]) : can(regex("^s3:(Put|Delete|Replicate|Restore|Abort)", a)) || a == "s3:*" || a == "*"])])
    error_message = "the role must not be able to write, delete or use a wildcard on S3"
  }
  assert {
    condition     = [for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement : s.Resource if s.Sid == "ReadLogObjects"][0] == "${aws_s3_bucket.logs.arn}/site-logs/*"
    error_message = "GetObject must be limited to the log prefix of this bucket"
  }
  assert {
    condition = (
      [for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement : s.Resource if s.Sid == "ListLogPrefix"][0] == aws_s3_bucket.logs.arn
      && [for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement : s.Condition.StringLike["s3:prefix"] if s.Sid == "ListLogPrefix"][0] == ["site-logs/*"]
    )
    error_message = "ListBucket must be limited to this bucket and the log prefix"
  }
  assert {
    condition     = alltrue([for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement : !anytrue([for r in flatten([s.Resource]) : r == "*"])])
    error_message = "no statement may use a wildcard resource"
  }
}

# --- v1-55: the one budget's month-to-date spend (AGENTS.md exception 4) ----
run "budget_read_only_when_named" {
  command = apply

  variables {
    budget_name = "tl-dev-budget-10-example"
  }

  assert {
    condition     = length([for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement : s if s.Sid == "ReadOwnBudget"]) == 1
    error_message = "exactly one ReadOwnBudget statement when a budget is named"
  }
  assert {
    condition = (
      [for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement : s.Action if s.Sid == "ReadOwnBudget"][0] == ["budgets:ViewBudget"]
      && [for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement : s.Resource if s.Sid == "ReadOwnBudget"][0] == "arn:aws:budgets::000000000000:budget/tl-dev-budget-10-example"
    )
    error_message = "ReadOwnBudget must be budgets:ViewBudget on the one budget's ARN and nothing else"
  }
  assert {
    condition = (
      aws_lambda_function.sitestats.environment[0].variables["AWS_BUDGET_NAME"] == "tl-dev-budget-10-example"
      && aws_lambda_function.sitestats.environment[0].variables["AWS_ACCOUNT_ID"] == "000000000000"
    )
    error_message = "the function must be told the budget name and the account id"
  }
}

run "no_budget_statement_without_a_name" {
  command = apply

  assert {
    condition     = length([for s in jsondecode(aws_iam_role_policy.sitestats.policy).Statement : s if s.Sid == "ReadOwnBudget"]) == 0
    error_message = "no ReadOwnBudget statement without a budget name"
  }
  assert {
    condition     = !contains(keys(aws_lambda_function.sitestats.environment[0].variables), "AWS_BUDGET_NAME") && !contains(keys(aws_lambda_function.sitestats.environment[0].variables), "AWS_ACCOUNT_ID")
    error_message = "no budget env vars without a budget name"
  }
}

run "budget_name_is_never_a_wildcard" {
  command = plan

  variables {
    budget_name = "tl-*"
  }

  expect_failures = [var.budget_name]
}

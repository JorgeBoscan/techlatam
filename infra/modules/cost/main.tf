# main.tf — two AWS Budgets cost budgets and the one SNS topic they
# notify (cost module, WP07). One concern per module (NFR-008): this
# module notifies the maintainer and does nothing else (C-008). It
# deliberately declares no `aws_budgets_budget_action`, no Lambda
# subscription, no SSM write and no queue — that is the pausing
# automation ARCHITECTURE §16 describes as the kill switch, which this
# mission excludes. A later mission wires the action and the
# `cmd/killswitch` Lambda (which exists in this repository but is out of
# scope here, C-001); this module's only job is to make sure the
# maintainer hears about a runaway cost on the day it starts.
#
# Pins match infra/envs/*/versions.tf exactly (NFR-006; not this work
# package's to change). Declared via required_providers only — no
# `provider` block — because the environment root configures providers
# and passes them into every module it calls (infra/modules/README.md).
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot
    }
  }
}

# --- Notification topic (T031) ---------------------------------------------
#
# One topic, one subscriber (the email below). Not encrypted at rest: the
# AWS-managed SNS key's policy cannot grant Budgets or CloudWatch, so they
# could not publish, and a customer-managed key costs money (maintainer,
# 2026-12-05). The topic carries alert text only.
resource "aws_sns_topic" "alerts" {
  # checkov:skip=CKV_AWS_26:Alert text only, no personal data; the AWS-managed key blocks CloudWatch/Budgets publishing (maintainer, 2026-12-05). Review by 2027-06-05.
  name = "${var.name_prefix}-budget-alerts"
  tags = var.tags
}

# Built with plain `jsonencode`, not `data "aws_iam_policy_document"`:
# under `mock_provider "aws" {}` (cost.tftest.hcl), that data source is
# itself mocked, so its `.json` output would be a mock placeholder rather
# than the real rendered policy (same reasoning as infra/modules/api and
# infra/modules/ingest's iam.tf). `jsonencode` is a core Terraform
# function, unaffected by provider mocking, so the real document is what
# both `terraform validate` and `terraform test` see.
#
# Only the AWS Budgets service principal may publish, scoped to this
# topic's own ARN — never `Principal = "*"` (T031 step 1).
data "aws_caller_identity" "current" {}

resource "aws_sns_topic_policy" "alerts" {
  arn = aws_sns_topic.alerts.arn

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid       = "AllowBudgetsPublish"
      Effect    = "Allow"
      Principal = { Service = "budgets.amazonaws.com" }
      Action    = "SNS:Publish"
      Resource  = aws_sns_topic.alerts.arn
      },
      {
        # CloudWatch alarms (the ingest Errors alarm) publish here too, only
        # from alarms in this account.
        Sid       = "AllowCloudWatchAlarmsPublish"
        Effect    = "Allow"
        Principal = { Service = "cloudwatch.amazonaws.com" }
        Action    = "SNS:Publish"
        Resource  = aws_sns_topic.alerts.arn
        Condition = { StringEquals = { "aws:SourceAccount" = data.aws_caller_identity.current.account_id } }
    }]
  })
}

# Exactly one subscription: protocol email, endpoint from the input,
# never a literal (C-005). An email subscription stays in
# "PendingConfirmation" until the recipient clicks the confirmation link
# AWS sends to this address — an unconfirmed subscription delivers
# nothing, so this is also a day-6 runbook step (WP12 lifts it): after
# the first apply, check this subscription shows "Confirmed", not
# "PendingConfirmation", before relying on it.
#
# No other subscriber of any kind is declared here — no Lambda, no SQS
# queue, no HTTPS endpoint. That absence is the C-008 boundary this work
# package exists to hold: the alarms notify the maintainer and do
# nothing else. This resource's own shape (one subscription, protocol
# email, endpoint from var.alert_email) is pinned by cost.tftest.hcl's
# `dev_fixture` run (cost.tftest.hcl:92-99); the *absence* of any other
# subscriber is not provable by a test run at all — `no_non_email_subscriber_control`
# only proves the assertion syntax can detect a non-email subscription
# against a throwaway fixture (testdata/absence_fixture), never against
# this file. The real backstop for that absence is the Test Strategy's
# grep (WP11) plus code review; see README.md's "The deliberate-break
# experiment" section.
resource "aws_sns_topic_subscription" "alerts_email" {
  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.alert_email
}

# --- Budgets (T030) ---------------------------------------------------------
#
# Exactly two budgets, one per entry in the validated two-entry
# var.budget_thresholds list (NFR-005) — never a literal amount here.
# Keyed by the amount's string form so each budget is distinguishable by
# name (name_prefix + amount), per the edge case that dev's and prod's
# budgets must not look alike in one account-wide console.
#
# US$5 is "look at this"; US$10 is the charter's hard ceiling
# (docs/.kittify/charter/charter.md "Cost"). The account-level spend
# limit (ARCHITECTURE §20.4, minimum US$20) is a separate manual backstop
# behind the US$10 budget — this module does not set it; see README.md.
resource "aws_budgets_budget" "this" {
  for_each = { for threshold in var.budget_thresholds : tostring(threshold) => threshold }

  name_prefix = "${var.name_prefix}-budget-${each.key}-"

  budget_type  = "COST"
  limit_amount = each.value
  limit_unit   = "USD"
  time_unit    = "MONTHLY"

  # An arbitrary past anchor, not a threshold amount: AWS Budgets recurs
  # a MONTHLY budget automatically from any past start date, so this
  # value carries no meaning beyond "in the past" (AWS's own console
  # default). It is not one of the two threshold literals the validation
  # and the tests care about.
  time_period_start = "2017-01-01_00:00"

  # Both FORECASTED and ACTUAL, at 100% of this budget's own limit
  # (T030 step 3, made explicit): a forecast crossing the threshold is
  # more useful than waiting for the actual spend to cross it, and AWS
  # Budgets supports both notification types on one budget at no extra
  # cost (NFR-005) — so this module sets both rather than picking one.
  notification {
    comparison_operator       = "GREATER_THAN"
    threshold                 = 100
    threshold_type            = "PERCENTAGE"
    notification_type         = "FORECASTED"
    subscriber_sns_topic_arns = [aws_sns_topic.alerts.arn]
  }

  notification {
    comparison_operator       = "GREATER_THAN"
    threshold                 = 100
    threshold_type            = "PERCENTAGE"
    notification_type         = "ACTUAL"
    subscriber_sns_topic_arns = [aws_sns_topic.alerts.arn]
  }

  tags = var.tags

  # No `cost_filter` block: both environments share one AWS account
  # (spec C-003), and AWS Budgets' cost filters only cleanly separate
  # spend by cost allocation tag, which needs the tag activated in the
  # Billing console by hand and up to 24h to start appearing on cost
  # data — and several of the always-free-tier line items this account
  # runs on (Lambda, EventBridge, CloudFront within the free tier) may
  # generate no cost line to filter at all. Inventing a tag filter here
  # would risk silently misreporting which environment a dollar belongs
  # to; see README.md for why these budgets stay account-wide instead.
}

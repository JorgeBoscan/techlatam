# cost.tftest.hcl — behavioural assertions with no credential and no real
# AWS state (research.md R2): exactly two budgets at the input
# thresholds, the threshold-count validation, one email subscription, the
# topic policy's principal, and the absence of any budget action or
# non-email subscriber — each absence paired with a positive control
# (T032). Mocked values are obviously fake (reserved example AWS account
# ids, `alerts@example.invalid`) so this file carries nothing private
# (C-005).

mock_provider "aws" {}

# A base fixture shared across most runs below, representative of
# dev-sized inputs.
variables {
  name_prefix       = "tl-dev"
  tags              = { environment = "dev", mission = "v0-07-aws-deployment" }
  budget_thresholds = [5, 10]
  alert_email       = "alerts@example.invalid"
}

# --- Two budgets at the input thresholds (T030) -----------------------------

run "dev_fixture" {
  command = plan

  # aws_sns_topic.alerts.arn is a provider-computed attribute, unknown
  # until after create even under mock_provider (same reasoning as
  # infra/modules/ingest's dev_fixture run) — overridden here with
  # override_during = plan only so the topic policy's jsonencode and the
  # budgets' subscriber_sns_topic_arns have a known value to assert
  # against during `plan`.
  override_resource {
    target          = aws_sns_topic.alerts
    override_during = plan
    values = {
      arn = "arn:aws:sns:us-east-2:000000000000:tl-dev-budget-alerts"
    }
  }

  assert {
    condition     = length(aws_budgets_budget.this) == 2
    error_message = "exactly two budgets must be declared, one per entry in budget_thresholds"
  }
  assert {
    # limit_amount is a string attribute on this resource type (AWS
    # Budgets' API represents amounts as strings; confirmed against the
    # provider schema while writing this test) — compared with tostring,
    # not against a bare number.
    condition     = aws_budgets_budget.this["5"].limit_amount == tostring(5)
    error_message = "the first budget's limit_amount must come from var.budget_thresholds, never a literal"
  }
  assert {
    condition     = aws_budgets_budget.this["10"].limit_amount == tostring(10)
    error_message = "the second budget's limit_amount must come from var.budget_thresholds, never a literal"
  }
  assert {
    condition     = alltrue([for b in [aws_budgets_budget.this["5"], aws_budgets_budget.this["10"]] : b.limit_unit == "USD"])
    error_message = "every budget must be denominated in USD"
  }
  assert {
    condition = alltrue([
      for b in [aws_budgets_budget.this["5"], aws_budgets_budget.this["10"]] :
      length(b.notification) == 2 &&
      contains([for n in b.notification : n.notification_type], "FORECASTED") &&
      contains([for n in b.notification : n.notification_type], "ACTUAL")
    ])
    error_message = "each budget must notify on both FORECASTED and ACTUAL spend (T030 step 3)"
  }
  assert {
    condition = alltrue([
      for b in [aws_budgets_budget.this["5"], aws_budgets_budget.this["10"]] :
      alltrue([for n in b.notification : contains(n.subscriber_sns_topic_arns, aws_sns_topic.alerts.arn)])
    ])
    error_message = "every notification must subscribe the one alerts topic, never an inline email on the budget itself"
  }

  # --- One email subscription (T031) ---------------------------------------
  # Referencing this specific resource address directly is itself the
  # non-vacuity guard for "exactly one subscription": there is exactly
  # one `aws_sns_topic_subscription` resource declared anywhere in
  # main.tf (alerts_email), so this assertion can only pass if that one
  # resource genuinely exists with the right protocol — a bug that
  # silently dropped it, or renamed it, would be a hard config error here
  # (Reference to undeclared resource), never a false "0 subscriptions,
  # fine" pass. The "no OTHER subscriber of any kind" half of this claim
  # is a separate absence claim: no run in this file holds it. The
  # positive control below (no_non_email_subscriber_control) is exercised
  # only against the throwaway testdata/absence_fixture module, and proves
  # only that the assertion syntax can detect a non-email subscription
  # when one exists. The absence of any other subscriber in this module
  # is held by WP11's grep (scoped to exclude testdata/ and .terraform/)
  # plus code review, not by a run in this file.
  assert {
    condition     = aws_sns_topic_subscription.alerts_email.protocol == "email"
    error_message = "the one subscription must use protocol email"
  }
  assert {
    condition     = aws_sns_topic_subscription.alerts_email.endpoint == var.alert_email
    error_message = "the subscription's endpoint must come from var.alert_email, never a literal (C-005)"
  }

  # --- Topic policy: budgets principal only, never "*" ----------------------
  assert {
    condition     = jsondecode(aws_sns_topic_policy.alerts.policy).Statement[0].Principal.Service == "budgets.amazonaws.com"
    error_message = "the topic policy must name the AWS Budgets service principal"
  }
  assert {
    condition     = jsondecode(aws_sns_topic_policy.alerts.policy).Statement[0].Resource == aws_sns_topic.alerts.arn
    error_message = "the topic policy must scope the publish permission to this topic's own ARN, not a wildcard resource"
  }
  assert {
    condition = length([for st in jsondecode(aws_sns_topic_policy.alerts.policy).Statement : st
      if st.Principal.Service == "cloudwatch.amazonaws.com" && st.Action == "SNS:Publish"
      && st.Resource == aws_sns_topic.alerts.arn
    && st.Condition.StringEquals["aws:SourceAccount"] == data.aws_caller_identity.current.account_id]) == 1
    error_message = "CloudWatch may publish to the topic only through one statement scoped to this topic and this account"
  }
  assert {
    condition     = length(jsondecode(aws_sns_topic_policy.alerts.policy).Statement) == 2
    error_message = "the topic policy must hold exactly the Budgets and CloudWatch statements"
  }

  # --- No KMS key on the topic (C-007; maintainer 2026-12-05) ----------------
  # The AWS-managed key would block Budgets and CloudWatch from publishing;
  # a customer-managed key is a paid resource.
  assert {
    condition     = aws_sns_topic.alerts.kms_master_key_id == null
    error_message = "the alerts topic must not set a KMS key: alias/aws/sns blocks Budgets/CloudWatch publishing and a customer-managed key costs money"
  }
}

# A control run with different threshold amounts and a different
# name_prefix, proving the limit_amount assertions above read the input,
# not a literal that happens to match [5, 10] (acceptance-criteria-
# non-vacuity).
run "prod_fixture_control" {
  command = plan

  variables {
    name_prefix       = "tl-prod"
    tags              = { environment = "prod", mission = "v0-07-aws-deployment" }
    budget_thresholds = [7, 20]
  }

  assert {
    condition     = aws_budgets_budget.this["7"].limit_amount == tostring(7)
    error_message = "a hardcoded limit_amount would fail this control (a different fixture, different expected values)"
  }
  assert {
    condition     = aws_budgets_budget.this["20"].limit_amount == tostring(20)
    error_message = "a hardcoded limit_amount would fail this control (a different fixture, different expected values)"
  }
}

# --- The "exactly two" validation (NFR-005) ---------------------------------

run "one_entry_rejected" {
  command = plan

  variables {
    budget_thresholds = [5]
  }

  expect_failures = [
    var.budget_thresholds,
  ]
}

run "three_entry_rejected" {
  command = plan

  variables {
    budget_thresholds = [1, 5, 10]
  }

  expect_failures = [
    var.budget_thresholds,
  ]
}

run "descending_rejected" {
  command = plan

  variables {
    budget_thresholds = [10, 5]
  }

  expect_failures = [
    var.budget_thresholds,
  ]
}

run "non_positive_rejected" {
  command = plan

  variables {
    budget_thresholds = [0, 10]
  }

  expect_failures = [
    var.budget_thresholds,
  ]
}

# --- No budget action (C-008) -----------------------------------------------
#
# `aws_budgets_budget_action` cannot be referenced here: it is never
# declared in main.tf, and referencing an undeclared resource address is
# a configuration error, not a false assertion. testdata/absence_fixture
# declares exactly that resource type in a throwaway sibling module, so
# this run proves the assertion syntax genuinely detects a budget action
# when one exists. It cannot, and does not, prove that the real module's
# own test suite would catch one added directly to main.tf: confirmed by
# hand, adding a fully-valid aws_budgets_budget_action to main.tf
# (referencing a real budget) and running `terraform test` left this
# whole suite **green**, because no run in this file references that
# address either way — `terraform test` has no plan-wide resource
# enumeration, so it cannot express "no resource of this type exists
# anywhere" without first naming the resource, which is only possible
# once it already exists. The real backstop for that absence is static —
# the Test Strategy's grep (scoped to exclude testdata/ and .terraform/),
# plus code review reading this file's comments and the README — see
# README.md's "The deliberate-break experiment" section for the full
# transcript and the grep command itself.

run "budget_action_positive_control" {
  command = plan

  module {
    source = "./testdata/absence_fixture"
  }

  assert {
    condition     = aws_budgets_budget_action.fixture.action_type == "APPLY_IAM_POLICY"
    error_message = "positive control: a declared budget action must be visible to this test file's assertion syntax — otherwise the real module's absence of one would not actually be evidence of anything"
  }
}

# --- No non-email subscriber (T031 step 4) ----------------------------------
# Same discipline as the budget-action run above: a non-email
# `aws_sns_topic_subscription` is never declared in main.tf, so it cannot
# be referenced there either. This run proves the assertion syntax can
# see one when it exists.

run "no_non_email_subscriber_control" {
  command = plan

  module {
    source = "./testdata/absence_fixture"
  }

  assert {
    condition     = aws_sns_topic_subscription.fixture_non_email.protocol == "lambda"
    error_message = "positive control: a declared non-email subscription must be visible to this test file's assertion syntax — otherwise the real module's absence of one would not actually be evidence of anything"
  }
}

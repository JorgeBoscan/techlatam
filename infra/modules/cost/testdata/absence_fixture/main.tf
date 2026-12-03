# testdata/absence_fixture — throwaway fixture used only by
# cost.tftest.hcl's "no budget action" and "no non-email subscriber"
# positive controls (T032), same technique as
# infra/modules/ingest/testdata/absence_fixture. Not part of the cost
# module's own five-file layout and not scanned by
# infra/scripts/offline-checks.sh's module-coverage check (that check
# globs `modules/*/` one level under infra/modules/, never a module's own
# subdirectory, so this fixture needs no `caller` of its own — confirmed
# by reading infra/modules/ingest's handover note, which verified the
# same thing for its own fixture).
#
# Neither `aws_budgets_budget_action` nor a non-email
# `aws_sns_topic_subscription` can be asserted absent from the real cost
# module by referencing it directly: those resource addresses are never
# declared in main.tf, and referencing an undeclared resource address is
# a configuration error ("Reference to undeclared resource"), not a
# false runtime assertion. Confirmed by hand while writing this test:
# adding either resource to main.tf and running `terraform test` leaves
# the whole suite green, because no run in cost.tftest.hcl references
# either address — this fixture's positive-control runs prove only that
# the assertion syntax detects each forbidden shape when one exists, not
# that the real module's suite would catch one added directly. The real
# backstop for that absence is the Test Strategy's grep (WP11 wires it)
# plus code review; see the module's README "Tests" section
# ("The deliberate-break experiment") and cost.tftest.hcl:198-210 for the
# full transcript.
# cost.tftest.hcl's two positive-control runs reference this fixture
# instead, so the assertion mechanics are proven non-vacuous: a sibling
# run against this fixture can see each forbidden shape when genuinely
# present, which is the only way an offline test can prove anything about
# the real module's absence of it.
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0"
    }
  }
}

# A budget action is exactly the shape main.tf's comment says this module
# must never have: the pausing automation (C-008) that reads a budget
# crossing, applies an IAM policy, and is the first link in ARCHITECTURE
# §16's kill switch. No real `aws_budgets_budget` backs this action under
# `mock_provider`; `budget_name` needs no real budget to point at, and
# this fixture is never applied for real (C-002).
resource "aws_budgets_budget_action" "fixture" {
  budget_name        = "fixture-budget"
  action_type        = "APPLY_IAM_POLICY"
  approval_model     = "AUTOMATIC"
  notification_type  = "ACTUAL"
  execution_role_arn = "arn:aws:iam::000000000000:role/fixture-budget-action-role"

  action_threshold {
    action_threshold_type  = "PERCENTAGE"
    action_threshold_value = 100
  }

  definition {
    iam_action_definition {
      policy_arn = "arn:aws:iam::aws:policy/AdministratorAccess"
      roles      = ["fixture-role"]
    }
  }

  subscriber {
    address           = "arn:aws:sns:us-east-2:000000000000:fixture-topic"
    subscription_type = "SNS"
  }
}

# A non-email SNS subscription (here, a Lambda target) is the second
# forbidden shape (T031 step 4): one topic, one email subscriber, and no
# second subscriber of any kind — a Lambda subscriber is the second link
# in the same kill-switch chain this module excludes.
resource "aws_sns_topic_subscription" "fixture_non_email" {
  topic_arn = "arn:aws:sns:us-east-2:000000000000:fixture-topic"
  protocol  = "lambda"
  endpoint  = "arn:aws:lambda:us-east-2:000000000000:function:fixture-killswitch"
}

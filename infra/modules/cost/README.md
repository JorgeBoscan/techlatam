# infra/modules/cost

Two AWS Budgets cost budgets and the one SNS topic they notify. This
module exists to answer one question for the maintainer: *did spend cross
US$5 or US$10 this month, in either environment?* It answers that question
by email. It does nothing else.

## What this module manages

- **Two budgets** (`aws_budgets_budget.this`, `for_each` over the
  validated, exactly-two-entry `budget_thresholds` input): a monthly cost
  budget per threshold amount, each notifying on both **forecasted** and
  **actual** spend crossing 100% of its own limit (FR-012, ARCHITECTURE
  §16/§20.4). Forecasted is included alongside actual, not instead of it
  — a forecast crossing US$10 gives the maintainer warning before the
  actual spend does, and AWS Budgets supports both notification types on
  one budget with no extra cost.
- **One SNS topic** (`aws_sns_topic.alerts`), not encrypted at rest
  (maintainer, 2026-12-05): the AWS-managed key `alias/aws/sns` cannot be
  granted to Budgets or CloudWatch, so they could not publish, and a
  customer-managed KMS key is a paid resource (C-007). The topic carries
  alert text only, no personal data; `CKV_AWS_26` is skipped with that reason.
- **One topic policy** allowing only the `budgets.amazonaws.com` and
  `cloudwatch.amazonaws.com` service principals to publish, scoped to this
  topic's own ARN (CloudWatch also to this account) — never
  `Principal = "*"`.
- **One email subscription** on that topic, endpoint from the
  `alert_email` input (never a literal in this folder — C-005; fixtures
  use `alerts@example.invalid`).

## What this module deliberately does not manage (C-008)

- **No budget action.** `aws_budgets_budget_action` is never declared
  anywhere in this module. A budget action is what AWS Budgets uses to
  take an automated response (e.g. applying an IAM policy or stopping
  resources) when a threshold is crossed — that is the first half of the
  pausing automation ARCHITECTURE §16 describes as the kill switch
  (budget action → SNS → `killswitch` Lambda → concurrency to zero →
  `/techlatam/paused` → maintenance page). This mission excludes all of
  it (C-008). `cmd/killswitch` exists in this repository but is not
  referenced anywhere in this module (C-001).
- **No second subscriber on the topic.** No Lambda, no SQS queue, no
  HTTPS endpoint — one topic, one email subscriber, so the maintainer has
  exactly one place to manage who hears about a budget crossing.
- **No account-level spend limit.** ARCHITECTURE §20.4 names a separate,
  manual backstop behind the US$10 budget: the AWS account's native
  Free-Tier/Paid-plan spend limit (minimum US$20), set by hand in Billing
  preferences before the Free Tier credits expire (~2027-05-27). This
  module has no resource type for that setting; it is a maintainer
  runbook step, not something this module can apply.
- **No cost filter separating dev's spend from prod's.** Both
  environments share one AWS account (spec C-003); AWS Budgets' cost
  filters can only cleanly separate spend by an activated cost allocation
  tag, which needs a manual Billing-console activation step and up to 24h
  before it appears on cost data — and several of this account's
  always-free-tier line items (Lambda, EventBridge, CloudFront within
  free-tier limits) may generate no cost line to filter on at all.
  Inventing a tag filter here would risk silently misreporting which
  environment a dollar belongs to, so these budgets stay account-wide:
  each one answers "did the *whole account* cross this threshold", which
  is also the shape of the real ceiling (the charter's US$10/month is an
  account-wide number, not a per-environment one).

## Free-allowance arithmetic (NFR-005, C-007) — open question, confirm before the first apply

This module creates **two budgets per environment call**; with one call
from `envs/dev` and one from `envs/prod`, that is **four budgets total**
in the account. One thing here is certain: none of the four has a budget
action attached, because this module never declares
`aws_budgets_budget_action` (see "What this module deliberately does not
manage" above) — so whatever AWS charges for, it is not that.

**What is not yet confirmed:** AWS Budgets' published pricing names a
free allowance of two budgets per account with a per-budget per-day
charge beyond that, but it reads as ambiguous (checked while writing this
module, without an account to verify against) about *which* two budgets
the allowance counts:

- If the free allowance counts **every** budget regardless of whether it
  has an action, these four notification-only budgets are already past
  it, and the per-day charge may apply to all four.
- If the free allowance counts only **action-enabled** budgets (those
  with an `aws_budgets_budget_action` attached), these four cost nothing
  no matter how many exist, because none of them is in that tier.

**Confirm which model holds against the current AWS Budgets pricing page
before the first real apply.** Either way, `variables.tf`'s
exactly-two-entries validation stays as it is — it exists because
ARCHITECTURE §16/§20.4 names exactly two threshold amounts (US$5 "look at
this", US$10 the charter's hard ceiling), not because this module has
settled the cost question above.

## The unconfirmed-subscription trap

An SNS email subscription stays in `PendingConfirmation` until the
recipient clicks the confirmation link AWS sends to that address — an
**unconfirmed subscription delivers nothing**, silently. "Terraform
applied this module" and "the maintainer will actually receive a budget
alert" are two different facts. **Day-6 runbook step (WP12 lifts this):**
after the first apply in each environment, check the SNS console (or
`aws sns list-subscriptions-by-topic`) shows this subscription as
`Confirmed`, not `PendingConfirmation`, before relying on it.

## Inputs

| Name | Type | Description |
|---|---|---|
| `name_prefix` | `string` | Resource name prefix (`tl-dev` or `tl-prod`); distinguishes dev's and prod's budgets and topic in one account-wide console. |
| `tags` | `map(string)` | Tags applied to every resource this module declares: the topic and each of the two budgets (`aws_budgets_budget` does accept a `tags` argument in the pinned provider version, 6.74.0). |
| `budget_thresholds` | `list(number)` | Exactly two ascending, positive amounts in USD (validated); one budget per entry. |
| `alert_email` | `string` | The one subscriber's email address; never a real address in this folder. |

## Outputs

| Name | Description |
|---|---|
| `topic_arn` | ARN of the alerts topic. Nothing in this mission subscribes to it besides the one email subscription declared here — do not wire a second subscriber through this output without reopening the C-008 boundary. |
| `budget_names` | The two budgets' names, keyed by threshold amount, for checking the console against what Terraform declared. |

## Tests

`cost.tftest.hcl` uses `mock_provider "aws"` (no credential, no state,
C-002). It asserts: exactly two budgets at the input thresholds (with a
different-amount control proving the assertion reads the input, not a
literal); the one-entry, three-entry, descending-order and non-positive
(`[0, 10]`) lists are each rejected by `validation` (`expect_failures`);
the one subscription's
`protocol` and `endpoint`, asserted directly against the one named
resource address (`aws_sns_topic_subscription.alerts_email`) — naming
that address at all is itself the non-vacuity guard here, since a
renamed or dropped resource would be a hard configuration error at that
reference, never a silent pass; and the absence of any budget action or
non-email subscriber, each paired with a positive-control run against a
throwaway sibling fixture under `testdata/` (same technique as
`infra/modules/ingest`'s `function_url_positive_control`) — `terraform
test` cannot assert "this resource type exists nowhere in the
configuration" by referencing an undeclared resource address; that is a
configuration error, not a false
assertion.

**The deliberate-break experiment, and its real result.** Both forbidden
shapes were added to `main.tf` by hand (a fully-valid
`aws_budgets_budget_action` referencing a real budget, and a second
`aws_sns_topic_subscription` with `protocol = "lambda"`), `terraform
test` was run, and both were reverted. The suite **stayed green** both
times — no run in `cost.tftest.hcl` references either address, and
`terraform test`'s assert language has no way to express "no resource of
this type exists anywhere in the plan" without naming it, which (as the
comments above explain) is only possible once the resource already
exists. This is the same limitation `infra/modules/ingest` documented for
its own absence claim: the fixture's positive-control run proves the
assertion *syntax* genuinely detects the forbidden shape when one exists;
it does not and cannot make the real module's own test suite catch one
added directly to `main.tf`. The actual backstop for that is the Test
Strategy's grep (scoped to exclude `testdata/` and `.terraform/`), plus
code review reading this README and the comments next to each resource:

```
grep -rniE 'budget_action|aws_lambda|sqs|paused' infra/modules/cost --include='*.tf' --exclude-dir=testdata --exclude-dir=.terraform
```

Run against `main.tf` with the temporary `aws_budgets_budget_action`
still in place, this grep **did** flag it (the `resource
"aws_budgets_budget_action" "temp_break_test" {` line, not a comment).
Run against `main.tf` with the temporary `protocol = "lambda"`
subscription still in place, this same grep **did not** flag it: the
pattern `aws_lambda` requires the literal substring `aws_lambda`
(underscore), which `protocol = "lambda"` and an ARN written as
`arn:aws:lambda:...` (colon) never contain. This is a real gap in the
Test Strategy's own pattern, not a hypothetical one — found by running
the experiment, not by inspection. It does not block this work package
(C-002: nothing is applied, and `terraform test` is unaffected either
way), but it means the grep as stated would miss a Lambda-protocol SNS
subscriber; whoever wires repo-level greps into CI (WP11) should widen
the pattern (e.g. add `protocol\s*=\s*"lambda"` or match on
`arn:aws:lambda`) rather than carry this gap forward unexamined.

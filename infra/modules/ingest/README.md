# infra/modules/ingest

One EventBridge-scheduled Lambda function running the daily collection run
(`cmd/ingest`), with its own log group, its own IAM role and a concurrency
ceiling of 1 (FR-005, FR-008, NFR-003).

## Invoked, not served — read this before touching `functions.tf`-style code

`infra/modules/api` runs `cmd/api` and `cmd/mcp` behind the AWS Lambda Web
Adapter layer, because both are plain `net/http` servers that the adapter
translates each Lambda invoke into an HTTP request against. **`cmd/ingest`
is different: it has no HTTP listener at all** — on Lambda it is a handler
(`aws-lambda-go`, started through `internal/platform/lambdarun`) that runs one
ingest per invocation and returns its error, so a failed run ends as a function
error, never a process exit. Async retries are off (`maximum_retry_attempts = 0`)
and a CloudWatch Errors alarm notifies the alerts topic from the cost module.
Locally `make ingest` still runs it once and exits.
There is nothing for an adapter to front, so this module declares:

- **no `layers` attribute** on the function at all (not even an empty
  list — see `ingest.tftest.hcl`'s `no_adapter_layer` run, which asserts
  the attribute plans to `null`);
- **no port, no `AWS_LWA_PORT`, no loopback URL** in its environment
  variables — `var.environment_variables` passes straight through with no
  merge, because this module owns no key that a caller could clobber
  (contrast `infra/modules/api/functions.tf`'s `merge()` of the caller's
  map with the adapter's own port keys).

If a later reader notices this asymmetry with `infra/modules/api` and is
tempted to "fix" it by adding the adapter layer here: don't. The adapter
layer belongs in `infra/modules/api`, where it serves an actual HTTP
server; adding it to a function that never binds a port would be dead
weight at best and a misleading signal at worst.

## No public invocation path

This function has **no `aws_lambda_function_url`** and is targeted by
**no API Gateway route**. The only thing allowed to invoke it is the
EventBridge rule declared in this same module, via an `aws_lambda_permission`
scoped to that rule's own ARN (`source_arn`), not a wildcard principal. A
function URL or a gateway route here would be an unauthenticated (or at
best IAM-gated, still internet-reachable) way to trigger — or spam — real
outbound requests to every third-party source in ARCHITECTURE §6.1 on
demand, which is exactly what the schedule-only design in FR-005 exists to
prevent.

`ingest.tftest.hcl`'s `function_url_positive_control` run exercises a
throwaway fixture module (`testdata/absence_fixture/`) that *does* declare
a function URL, proving the test file's assertion syntax can detect one
when it exists. It cannot assert the real module's absence directly:
referencing `aws_lambda_function_url.ingest` against a configuration that
never declares that resource type is a configuration error, not a false
assertion, so there is no way to runtime-test "this resource type exists
nowhere here" without first declaring it. The real guarantee is static,
and the command has to exclude the fixture it would otherwise flag on
itself:

```
grep -rn 'aws_lambda_function_url' infra/modules/ingest --include='*.tf' --exclude-dir=testdata
```

finding nothing but this comment. This is checked in this WP's Test
Strategy; it is **not yet run in CI** — WP11 owns wiring repo-level greps
like this one into `.github/workflows/ci.yml`'s `terraform` job, and
should pick this command (or a repo-wide equivalent) up when it does.

## The schedule is deliberately not a literal

`var.schedule_expression` is a required input with a `validation` block
rejecting an empty string — never a `cron(...)` or `rate(...)` literal
inside `main.tf`. ARCHITECTURE §6.1 lists per-source request limits (Get
on Board: 20 requests/5s per IP; Jobicy: 30 req/s per IP; and similar
limits for every other adapter), so how often this function runs is a
source-politeness decision the environment roots make, not something this
module can bake in. ARCHITECTURE §6 runs dev **less often** than prod on
purpose — contacting every configured source as often in dev as in prod
would burn through those same rate limits for no product benefit. The
same reasoning applies to `var.schedule_enabled`: it is the manual lever
for pausing collection without destroying the function or its state
(a human decides a source is misbehaving and wants to stop runs while
looking into it). **It is not the spend kill switch** — ARCHITECTURE
§16's `AWS Budgets -> SNS -> killswitch` automation, which zeroes reserved
concurrency across several functions at once, is a different mechanism
entirely and is out of scope for this mission (C-008).

## A concurrency ceiling of 1 is protection, not a defect

`var.reserved_concurrent_executions` defaults to no default (WP09 supplies
1, research R10, for **both** dev and prod — unlike `api`/`mcp`, which
differ by environment). With a ceiling of 1, a second invocation of this
function while the first is still running is **throttled**, not queued.
That is the intended behaviour for a daily collection run: it stops a
retried or overlapping invocation from hammering the same third-party
sources a first run is already contacting. Raising the ceiling to "fix"
an observed throttle would remove exactly the protection FR-005 and
ARCHITECTURE §6 ask for.

**Dev pause (2026-12-04, `docs/DECISIONS.md`):** dev passes 0, so the
schedule fires but the function never runs, because ingest is not set up
on AWS yet. Dev goes back to 1 when it is. Prod stays at 1.

## No VPC needed for outbound calls

This function makes outbound HTTPS calls to the adapters in ARCHITECTURE
§6.1 (Greenhouse, Lever, Ashby, job boards, …). It needs **no VPC and no
NAT gateway** to do so (C-004) — a Lambda function outside a VPC already
has direct internet access for outbound calls; a VPC adds nothing here
except a NAT gateway's monthly cost, which `infra/AGENTS.md` forbids
without the maintainer's approval. Adding one "for egress control" is the
likeliest well-intentioned C-004 violation in this module — don't.

## The drift boundary (FR-016)

The function is created from an inert placeholder artifact
(`placeholder/bootstrap`, zipped by `data.archive_file.placeholder`), not
from real application code — this module does not own, build or download
the real binary. `lifecycle.ignore_changes` lists **only** the code
attributes: `filename`, `source_code_hash`, `image_uri`. That is the whole
list, mirroring `infra/modules/api/functions.tf` exactly. WP10's deploy
workflow owns the real artifact, calling `update-function-code` +
`publish-version` directly against AWS, entirely outside Terraform;
because those three attributes are ignored, a routine deploy never shows
as drift.

Everything else is **not** ignored, on purpose: `memory_size`, `timeout`,
`reserved_concurrent_executions` and `environment`. A change to any of
those must still show as drift and still require an `apply`.
`ingest.tftest.hcl`'s `ignore_scope_change` run asserts both halves on one
fixture: widening `ignore_changes` to `all` by hand (tried while writing
this module) turns the whole run red, because the configuration
attributes above would then also freeze at their old values instead of
picking up a real change.

The placeholder is inert by construction: no outbound call, no parameter
read, no database access, nothing but exiting. **If this placeholder is
ever actually invoked by the schedule in an environment that contacts
real sources, a deploy step was skipped** — the invocation will simply
time out, since the placeholder never implements the Lambda custom-runtime
contract.

## IAM (FR-008)

One execution role, `aws_iam_role.ingest`, granted only: write access to
its own log group (never a bare `"*"`), read access to exactly the
parameter ARNs this function was given (`var.parameter_arns`), and
`kms:Decrypt` on an explicit key only if one is passed in
(`var.kms_key_arn`). No sharing with `infra/modules/api`'s `api` or `mcp`
roles — a compromised component must not reach another component's
parameters or log group. Built with plain `jsonencode`, not
`aws_iam_policy_document`, for the same reason `infra/modules/api/iam.tf`
gives: under `mock_provider "aws" {}` every AWS data source — including
that one — is itself mocked, so its `.json` output would be a mock
placeholder rather than the real rendered policy.

## Inputs

See `variables.tf`; every input has a `description` and, where a wrong
value would otherwise fail confusingly at apply time, a `validation`
block. `parameter_arns` and the optional `kms_key_arn` come from WP02's
`data` module outputs via WP09 — this module never names a parameter path
or a key itself.

## Outputs

See `outputs.tf`. `function_name` / `function_arn` are read by WP08's
deploy role and WP10's deploy workflow; `schedule_rule_name` /
`schedule_rule_arn` are the EventBridge rule, for anything that needs to
reference the schedule itself. No output carries a secret, a connection
string, a host, or an `insecure_value` (C-006).

## Tracing switch (v1-34)

The Lambda tracing mode is **always `PassThrough`** (v1-65): Active mode samples a fixed 1 request a second plus 5%,
which cannot be capped, so Lambda records nothing itself. `tracing_enabled` (default false) sets the module-owned env
var `TRACING_ENABLED` for the Go tracer and adds an `xray:PutTraceSegments` / `xray:PutTelemetryRecords` statement to
the role (resource `*`: X-Ray has no resource-level permission for them); off, the statement does not exist.
`trace_monthly_cap` (default and maximum 40000, whole number) is passed as `TRACE_MONTHLY_CAP`: the tracer opens at
most that many trace roots a month, counted in the environment's database (`infra/COSTS.md`).
The `log_group_name` output feeds `infra/modules/slo`.

## Suppressed checkov findings

`main.tf` carries `checkov:skip` comments, each with an inline reason and
a review date, for findings that are either structural (no VPC, no DLQ —
both forbidden by spec) or out of this mission's scope and budget (a
customer-managed KMS key for log/environment encryption,
Lambda code signing). `CKV_AWS_50` (X-Ray) is skipped because tracing is
`PassThrough` on purpose (the capped Go tracer does the work). None of these are silently accepted: `checkov -d
infra/modules/ingest --compact` reports zero `FAILED` checks, and every
skip is listed in its `SKIPPED` output with the same reason.

## `testdata/absence_fixture/`

A throwaway module, not part of this module's own five-file layout and
not referenced by any environment root. It is a deliberate exception to
`infra/modules/README.md`'s "exactly these files, nothing else" file
layout, alongside that file's existing `unreachable-module` fixture
exception — not an oversight. It exists only so `ingest.tftest.hcl`'s "no
function URL" check has something that can prove the assertion mechanism
works — see the comment at the top of that fixture's `main.tf` and the
"No public invocation path" section above.

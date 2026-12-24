# infra/modules/api

One throttled HTTP API (API Gateway v2) in front of two Lambda functions,
`api` (`/v1/*`, `GET /healthz` and `GET /.well-known/oauth-authorization-server`) and `mcp` (`/mcp`,
`GET /.well-known/oauth-protected-resource` and its `/{proxy+}` form), both running the existing `cmd/api` and
`cmd/mcp` binaries unmodified behind the AWS Lambda Web Adapter layer
(FR-003, FR-004, FR-008, FR-016, NFR-003, SC-006).

## The adapter contract

- **The layer.** Both functions run `provided.al2023` with
  `var.web_adapter_layer_arn` attached via `layers`. This is the
  AWS-published [Lambda Web Adapter](https://github.com/awslabs/aws-lambda-web-adapter),
  pinned by its exact version ARN per region (e.g.
  `arn:aws:lambda:us-east-2:753240598075:layer:LambdaAdapterLayerArm64:30`
  for this mission's region). The adapter translates each Lambda invoke
  into an HTTP request against the already-running `net/http` server, so
  neither `cmd/api` nor `cmd/mcp` needs a Lambda-specific `main` (C-001,
  research R4). The account segment, `753240598075`, is AWS's own
  published account for this layer — public and documented, not a leaked
  identifier (C-005) — and the variable's `validation` block rejects any
  other account, so a look-alike layer cannot be substituted silently.
- **The port.** The adapter forwards every invocation to
  `http://127.0.0.1:$AWS_LWA_PORT`. The `api` function sets `API_PORT` and
  `AWS_LWA_PORT` to the same value (`var.api_port`, default 8080) because
  `cmd/api/main.go` binds `:$API_PORT` directly. The `mcp` function sets
  `MCP_PORT` and `AWS_LWA_PORT` to one value (`var.mcp_port`, default 8081)
  for the same reason. Both are set after the caller's settings, so a
  caller cannot override either. The module does **not** set `MCP_URL`: that
  is the public address, of which `cmd/mcp` uses only the hostname, and the
  environment root passes it.
- **The architecture.** Both functions declare `architectures = ["arm64"]`.
  This is coupled to how `.github/workflows/deploy-dev.yml` (WP10) builds
  the Go binary: a function declared `arm64` here with an `amd64` binary
  uploaded there fails at **invoke** time with an opaque error, not at
  `apply` time. If this module's architecture ever changes, that workflow
  must change in the same change.

## The drift boundary (FR-016)

Both functions are created from an inert placeholder artifact
(`placeholder/bootstrap`, zipped by `data.archive_file.placeholder`), not
from real application code — this module does not own, build or download
the real binary. `lifecycle.ignore_changes` on each function lists **only**
the code attributes: `filename`, `source_code_hash`, `image_uri`. That is
the whole list. WP10's deploy workflow owns the real artifact, calling
`update-function-code` + `publish-version` directly against AWS, entirely
outside Terraform; because those three attributes are ignored, a routine
deploy never shows as drift.

Everything else is **not** ignored, on purpose: `memory_size`, `timeout`,
`environment`, `reserved_concurrent_executions` and `layers`. A change to
any of those must still show as drift and still require an `apply` — that
is the property FR-016 exists to protect. `api.tftest.hcl`'s
`ignore_scope_change` run asserts both halves on one fixture: widen
`ignore_changes` to `all` by hand (tried during review) and the whole run
goes red, because the configuration attributes above would then also
freeze at their old values instead of picking up a real change.

The placeholder is inert by construction: no outbound call, no parameter
read, no database access, nothing but exiting. If it is ever actually
serving traffic in an environment that receives real requests, a deploy
step was skipped — WP12's runbook has a post-apply step that checks the
live response for exactly this reason.

## Regional custom domains and CORS (research R5, superseded 2026-11-30)

The original R5 routed both surfaces through a single CloudFront-fronted
hostname with the gateway's default endpoint disabled. That shape cannot
work: `disable_execute_api_endpoint = true` makes API Gateway reject any
request whose `Host` is the execute-api hostname, and that is exactly the
`Host` CloudFront sends to a custom origin, with no way to override it —
the distribution would have received `403` on every request. WP03's
review found this during the original implementation; the maintainer's fix
removed the cause rather than working around it: **CloudFront is not in
front of the API at all.** Nothing in the architecture asks for it — the
distribution exists for the static site (§3), and an authenticated JSON
API gains nothing from edge caching.

- **One regional certificate, `aws_acm_certificate.gateway`** (`domain.tf`),
  issued in `us-east-2` via the **default** `aws` provider — never the
  `aws.us_east_1` alias this module's `terraform` block never even
  declares a `configuration_aliases` entry for. A regional API Gateway
  custom domain needs a certificate issued in its own region; §2's SCP
  split reserves `us-east-1` for CloudFront/global services, and the site
  module's certificate (for the site itself) is the one that belongs
  there, not this one. One certificate, not two, covering `api.<domain>`
  as its primary name and `mcp.<domain>` as a subject alternative name:
  both surfaces are the same service in the same environment, always
  deployed and rotated together, so one DNS validation round and one
  renewal beats two.
- **DNS validation records are not created here.** This module takes no
  Route 53 zone id and creates no record — WP06's site/DNS module already
  owns the shared zone and record creation (and already takes the zone as
  an input), so giving this module its own zone id and write permission
  would risk the exact duplication the brief warns against. Instead,
  `certificate_validation_records` outputs every value WP06 needs (domain,
  record name, type, value), keyed by domain name so WP06 can pass it
  straight into a `for_each` without re-keying it, to create the CNAME
  records itself.
- **This module does wait for the certificate to be `ISSUED`**, via
  `aws_acm_certificate_validation.gateway` (`domain.tf`) — it creates no
  DNS record and takes no zone id, it only blocks `apply` until ACM
  confirms issuance. Without it, both `aws_apigatewayv2_domain_name`
  resources below would depend only on the certificate *existing*
  (`PENDING_VALIDATION`, created the same apply, minutes before ACM can
  issue), API Gateway would reject the non-issued certificate, and the
  apply would error on both domain names before ever reaching the two
  `aws_apigatewayv2_api_mapping` resources. The one consequence this adds:
  the wait fails by **timeout**, not silently, if WP06's validation
  records are not wired into the same root (R5's ownership note already
  requires that they are) — a timeout naming the missing records is a far
  better failure than an unexplained `BadRequestException` on the domain
  names three resources down.
- **Two `aws_apigatewayv2_domain_name` resources**, `api` and `mcp`, both
  `endpoint_type = "REGIONAL"` and `security_policy = "TLS_1_2"`, each
  mapped to this API's one stage via its own `aws_apigatewayv2_api_mapping`.
  `api_domain_target_domain_name` / `api_domain_hosted_zone_id` and the
  `mcp_` equivalents are what WP06's alias records need — **not** a
  CloudFront distribution domain/zone, because there is no distribution in
  this path anymore. Both mappings are **root** (`/`) mappings of this
  API's one `$default` stage, so `api.<domain>/mcp`,
  `mcp.<domain>/v1/*` and `mcp.<domain>/healthz` (which checks the api
  function, not mcp) all answer too — harmless, since both hostnames
  share the same auth and the same gateway-level throttling, but the two
  hostnames are not a path boundary and should not be treated as one.
- **The default `execute-api` endpoint is an input, `var.disable_default_endpoint`,
  defaulting to `false` (enabled) — never a hardcoded `true`.** It stays
  enabled until both custom domains are applied and DNS-verified on day 6,
  at which point the maintainer flips it to `true`. This is exactly the
  conditional ARCHITECTURE §16 describes ("disabled once the custom domain
  works"); no deviation entry is needed because §16's wording was never
  violated by either shape.
- **CORS**, on the HTTP API itself (`aws_apigatewayv2_api.this`'s
  `cors_configuration` block): the one cost of removing CloudFront from
  the API's path. The website at `<domain>` calling `api.<domain>` is now
  cross-origin, where the single-hostname shape had no CORS surface at
  all. `var.cors_allowed_origins` is required (no default — a real domain
  is never a literal here, C-005) and must never be `["*"]` (enforced by a
  `validation` block); `var.cors_allowed_methods` defaults to the verbs
  `/api/openapi.yaml` actually defines plus `OPTIONS`; `var.cors_allowed_headers`
  defaults to `authorization` (the bearer token) and `content-type` (the
  JSON bodies this API reads are not a CORS "simple" content type).
  `var.cors_allow_credentials` defaults to `false`, deliberately: auth here
  is a bearer token in the `Authorization` header, never a cookie, so the
  browser never sends `credentials: "include"` and this gateway never
  needs to echo it back. `var.cors_max_age` (default 300) lets the browser
  cache a preflight for five minutes instead of sending `OPTIONS` before
  every call — browsers cap this themselves well below the protocol's own
  limit regardless, so this is a floor, not the real ceiling.
- **Ownership, stated once:** the regional certificate, the two domain
  names and their API mappings live here (WP03, regional). The Route 53
  alias records — and the DNS validation records this module only
  outputs — live in the site/DNS module (WP06), which already owns the
  shared zone. Prod's separate Cognito custom domain (`auth.<domain>`,
  CloudFront-backed, certificate in `us-east-1`) lives in the `auth`
  module (WP05) — unrelated to anything in this file.

## What this module deliberately does not do

- **No VPC** (C-004, ARCHITECTURE §1): neither function declares
  `vpc_config`. No NAT gateway, no load balancer, no always-on compute.
- **No CloudFront in front of the API** (research R5, superseded): the
  distribution exists for the static site only. See the section above for
  what this module does instead.
- **No usage plan or API key** (research R3): this is an HTTP API, not a
  REST API. Per-token rate limits already live in the application; adding
  edge usage plans would duplicate that logic. Gateway-level throttling
  here is a blunt, cheap ceiling (`var.throttling_rate_limit` /
  `var.throttling_burst_limit`), not a per-caller policy.
- **No AI, no email, no queue** (C-008): no Lambda in this module calls an
  LLM provider, sends mail, or is configured with a dead-letter queue.
- **No native API Gateway authorizer**: `ANY /v1/{proxy+}`, `ANY /mcp`,
  `GET /healthz` and the three OAuth `GET /.well-known/*` routes (`oauth.tf`) all
  have `authorization_type` left at its default (`NONE`). `/healthz` and the
  well-known documents are public by contract; for the other two,
  authorization happens inside the application (Cognito JWT or personal
  token, ARCHITECTURE §16's `AuthMiddleware`) — the same decision research
  R3 makes for throttling, applied consistently to authorization.

## The MCP request ceiling

API Gateway cuts every request at roughly 30 seconds regardless of a
function's own `timeout` (ARCHITECTURE §1). Both `api_timeout` and
`mcp_timeout` are validated to stay under that (1-29 seconds) so this
module never configures a capability the gateway cannot actually honour.
For the `mcp` function specifically, this means MCP tools must stay short
request/response calls — a property the application itself must respect
(ARCHITECTURE §1) and that this module has no way to enforce; it can only
avoid promising otherwise.

## Inputs

See `variables.tf`, `variables_gateway.tf` and `variables_domain.tf`;
every input has a `description` and, where a wrong value would otherwise
fail confusingly at apply time, a `validation` block (throttle numbers,
port ranges, memory, timeout, the layer ARN's publisher account, the
domain name shapes, `cors_allowed_origins` rejecting `"*"`).
`api_parameter_arns` / `mcp_parameter_arns` (both environments pass the one
pooled database parameter to each role; the mcp function reads it at start-up
because it opens a Postgres pool, and neither function sits in a VPC) and the optional
`api_kms_key_arn` / `mcp_kms_key_arn` come from WP02's `data` module
outputs via WP09 — this module never names a parameter path or a key
itself. `api_domain_name` / `mcp_domain_name` and `cors_allowed_origins`
come from WP09 per environment — this module never names a real domain
itself (C-005).

## Outputs

See `outputs.tf`. `api_endpoint` is the gateway's default execute-api
hostname, reachable only while `var.disable_default_endpoint` is `false`
— useful for confirming the gateway responds before the custom domains
exist, and never a CloudFront origin (there is no distribution in this
path). `api_domain_target_domain_name` / `api_domain_hosted_zone_id` and
their `mcp_` equivalents are the Route 53 alias inputs WP06's site/DNS
module needs. `certificate_arn` and `certificate_validation_records` are
what WP06 needs to create the certificate's DNS validation records in the
shared zone. `api_function_name` / `api_function_arn` /
`mcp_function_name` / `mcp_function_arn` are read by WP08's deploy role and
WP10's deploy workflow. `api_environment_variables` / `mcp_environment_variables`
(each function's final settings) and `api_policy` / `mcp_policy` (each role's
policy text) exist so the environment roots' tests can read them: a root
test sees only outputs. No output carries a secret, a connection string, a
host, or an `insecure_value` (C-006) — a certificate ARN and DNS
validation records are public, not secrets.

## IAM (FR-008)

Two execution roles, `aws_iam_role.api` and `aws_iam_role.mcp`, each with
its own inline policy: write access to its own log group only (never a
bare `"*"`), read access to exactly the parameter ARNs that function was
given, and `kms:Decrypt` on an explicit key only if one is passed in. A
role whose parameter list is empty carries no parameter statement at all (an
empty `Resource` is invalid): MCP's role has only its own log group.
Built with plain `jsonencode`, not `aws_iam_policy_document` — under
`mock_provider "aws" {}` every data source the AWS provider implements,
including that one, is itself mocked, so its `.json` output would be a
mock placeholder rather than the real rendered policy; `jsonencode` is a
core Terraform function and is unaffected by provider mocking. If the two
policies ever render identically, `iam.tf` says so in a comment rather
than collapsing them into one role — they are built from each function's
own inputs and will diverge the moment either function needs a
capability the other does not.

The api role alone also has one `DeleteOwnCognitoUser` statement (account
deletion, v0-19; AGENTS.md outbound exception 3): `cognito-idp:AdminUserGlobalSignOut`
and `cognito-idp:AdminDeleteUser` on `var.cognito_user_pool_arn`, the one user
pool, never `"*"` (the variable's validation refuses a wildcard). The mcp role
gets nothing from Cognito. `api.tftest.hcl` asserts exactly those two actions,
that resource, and the mcp role unchanged.

The api role also has one `ReadOwnBudget` statement when `budget_name` is set (this
month's AWS spend, v0-21; AGENTS.md outbound exception 4): `budgets:ViewBudget` on
`arn:aws:budgets::<account>:budget/<budget_name>`, the one budget the environment root
takes from the cost module's `spend_budget_name` output, never `"*"` (the variable's
validation refuses a wildcard). With the same condition the api function gets
`AWS_BUDGET_NAME` and `AWS_ACCOUNT_ID` (the account comes from `aws_caller_identity`),
both or neither. The mcp role and function get none of it. `DescribeBudget` is free.
`api.tftest.hcl` asserts the statement, the resource, the env vars and their absence
without a budget.

## Tracing switch (v1-34)

The Lambda tracing mode is **always `PassThrough`** (v1-65): Active mode samples a fixed 1 request a second plus 5%,
which cannot be capped, so Lambda records nothing itself. `tracing_enabled` (default false) sets the module-owned env
var `TRACING_ENABLED` on the **api and mcp** functions for the Go tracer and adds an `xray:PutTraceSegments` /
`xray:PutTelemetryRecords` statement (resource `*`) to their two roles; off, the statements do not exist.
`trace_monthly_cap` (default and maximum 40000, whole number) is passed as `TRACE_MONTHLY_CAP`: the tracer opens at
most that many trace roots a month, counted in the environment's database (`infra/COSTS.md`). The airank function is
not traced: it gets neither the env var nor the statement. The `mcp_log_group_name` output feeds `infra/modules/slo`.
`CKV_AWS_50` (X-Ray) stays skipped because tracing is `PassThrough` on purpose.

## Suppressed checkov findings

`functions.tf` and `main.tf` carry `checkov:skip` comments, each with an
inline reason and a review date, for findings that are either structural
(no VPC, no DLQ — both forbidden by spec) or out of this mission's scope
and budget (a customer-managed KMS key for log/environment
encryption, Lambda code signing, a native API Gateway authorizer). None of
these are silently accepted: `checkov -d infra/modules/api --compact`
reports zero `FAILED` checks, and every skip is listed in its `SKIPPED`
output with the same reason.

## Settings refresh token (v0-09)

Terraform creates no parameter for the GitHub token: a parameter resource would hold its value in Terraform state, which `infra/scripts/check-no-secret-reads.sh` forbids. The maintainer creates one SecureString by hand, before the first apply, under the name set in `settings_token_parameter_name` (the environment roots use `/techlatam/<env>/settings/github_token`), and its value is a read-only GitHub token for the private data repo. For example:

    aws ssm put-parameter --name /techlatam/<env>/settings/github_token --type SecureString --value <token>

Rotating the token is the same command with `--overwrite`; the API reads the parameter on every refresh, so nothing restarts. `settings.tf` builds the parameter's ARN from the name. Only the api role can read it (`ReadSettingsToken`, `ssm:GetParameter` on that one ARN); the function gets `SETTINGS_REPO`, `SETTINGS_REF` and `SETTINGS_TOKEN_PARAM` (the name), never the token. The mcp function and the ingest function get none of these. Written and tested offline; not applied.

## The airank function (v0-42)

`airank.tf` adds `aws_lambda_function.airank`: the monthly AI ranking, which takes up to a minute and so cannot run
inside the gateway's 30 s limit. It is created from the **same placeholder and artifact as `api`** (one build) and the
binary starts in ranking mode because the function's environment holds `TECHLATAM_MODE=airank`. It serves no HTTP: no
web adapter layer, no route. The API starts it with an asynchronous invoke carrying only a ranking id, reading its name
from `AIRANK_FUNCTION_NAME` (set on the api function from this resource).

- Timeout `airank_timeout` (default 150 s, must exceed the 120 s after which the poll calls a run failed) and reserved
  concurrency `airank_reserved_concurrent_executions` (default 2; it also bounds the spend rate). Memory, log retention,
  parameters and the KMS key follow the api's inputs, so it reads exactly what the API reads for the database.
- Its role holds its own log group and `api_parameter_arns` (and `kms:Decrypt` when `api_kms_key_arn` is set), and
  nothing else: no Cognito, no budget, no settings token, no invoke.
- The api role gets `lambda:InvokeFunction` on the airank ARN only, in its own policy
  (`aws_iam_role_policy.api_invoke_airank`), so `api_policy` is unchanged. `api.tftest.hcl` fails if that resource is
  widened to a wildcard.
- Outputs: `airank_function_name` and `airank_function_arn` (for the deploy workflow), plus `airank_environment_variables`,
  `airank_policy` and `api_invoke_airank_policy` for tests.

# infra/modules/deploy-identity

The federated identity the deploy pipeline uses to ship code, and nothing
else (FR-009). This module is a security boundary, not an ordinary IAM
module: **the trust policy's subject condition decides who can deploy
production.** Get it wrong — a wildcard, a missing repository, a loose ref
pattern — and any branch of any fork can assume the role. Everything else
here is ordinary least-privilege IAM.

## The one-line consequence of loosening the subject condition

If `var.github_repository`, `var.deploy_ref`, `var.github_environment` or
`var.allowed_tag_ref_pattern` is ever widened, made optional, or replaced
with a `StringLike "*"` — or if prod's subject is built from the tag
pattern alone without `github_environment` — **any workflow run matching
the looser condition, from any branch, fork or tag, can assume this role
and deploy to that environment, bypassing prod's required-approval gate
entirely.** `variables.tf`'s own `validation` blocks reject a wildcard
repository input before that can happen, and `deploy-identity.tftest.hcl`
asserts the subject's literal value and its absence of `*` — but both of
those are backstops for a line that should never be touched casually.

## The second boundary: ships code, cannot change infrastructure (FR-016)

This role may update and publish the three functions' code, read one
named SSM parameter, write to the site bucket and invalidate the CDN.
It may **not**: change a function's configuration (memory, timeout,
environment variables — that is Terraform's job; granting it here would
let a routine code deploy silently diverge the running function from the
definition WP03 made drift-visible), create, change or delete any other
infrastructure resource, assume another role, read any parameter beyond
the one named below (notably, it may NOT read the pooled connection
string — see "The migration parameter" below for why), or touch
Terraform's state storage (an explicit `Deny` is added when the state
bucket's ARN is supplied — see "What this role cannot do" below).

## What this module manages

- **The GitHub OIDC identity provider** (`aws_iam_openid_connect_provider.github`
  or, when not created here, `data.aws_iam_openid_connect_provider.github`
  — see "The create-or-consume switch" below), issuer
  `https://token.actions.githubusercontent.com`, audience
  `sts.amazonaws.com`. No thumbprint is pinned: the AWS provider (pinned
  6.74.0, well past the v5.40 floor) manages GitHub's certificate
  thumbprint automatically when the argument is left unset.
- **One deploy role** (`aws_iam_role.deploy`), assumable only via
  `sts:AssumeRoleWithWebIdentity` from that provider, with a
  `StringEquals` condition pinning the audience and the subject — see
  "The subject condition" below — and a `max_session_duration` at AWS's
  one-hour floor (the shortest this resource can express; see
  `variables.tf`'s description).
- **One inline policy** (`aws_iam_role_policy.deploy`, `iam.tf`) granting
  exactly: `lambda:UpdateFunctionCode` / `PublishVersion` / `GetFunction`
  on the three function ARNs; `ssm:GetParameter` / `GetParameters` on
  exactly one parameter ARN (the direct, unpooled one — never the pooled
  one); `kms:Decrypt` on an explicit key, only if
  one is supplied; `s3:PutObject` / `DeleteObject` on the site bucket's
  objects and `s3:ListBucket` on the bucket itself; and
  `cloudfront:CreateInvalidation` on the distribution. No AWS-managed
  policy is attached anywhere.

## What this role cannot do

- No `lambda:UpdateFunctionConfiguration` — deliberately absent (see
  "The second boundary" above and `iam.tf`'s comment on the
  `ShipFunctionCode` statement).
- No `iam:*` action of any kind, no `sts:AssumeRole`, no `apigateway:*`,
  no `cognito-idp:*`, no `route53:*`.
- No access to the Terraform state bucket. When `var.state_bucket_arn` is
  supplied, an explicit `Deny` on every `s3:*` action against it is added
  (`iam.tf`'s `DenyStateBucket` statement) — belt-and-braces, since no
  statement in this policy grants that access in the first place. When
  it is not supplied, no `Deny` is added; this module does not guess a
  bucket name to deny against.
- **No long-lived credential anywhere**: no IAM user resource and no IAM
  access key resource, in this module or any module it calls (§16). This
  property is not provable by a `terraform test` run — the test framework
  plans a module's own declared resources; it has no way to assert "no
  resource of this type exists anywhere in this directory", and this
  module declares neither type at all, so there is nothing in its own
  configuration to reference and assert against (the same limitation
  `infra/modules/cost`'s README documents for its own absence property).
  The actual backstop is the grep command this module's Test Strategy
  names and code review.

## The subject condition

GitHub's OIDC token produces its `sub` claim in exactly one of two
mutually-exclusive shapes (GitHub's "About security hardening with
OpenID Connect" docs, example subject claims table):

| Job targets an `environment:`? | `sub` shape |
|---|---|
| No | `repo:<owner>/<repo>:ref:<full-ref>` |
| Yes | `repo:<owner>/<repo>:environment:<name>` |

A repository with GitHub's immutable subject on (`use_immutable_subject`)
sends `<owner>@<owner-id>/<repo>@<repo-id>` in place of `<owner>/<repo>`.
Set `github_repository` to that form: the plain names never match it, and
every `AssumeRoleWithWebIdentity` is refused. Read it with
`gh api repos/<owner>/<repo>/actions/oidc/customization/sub`
(`sub_claim_prefix`). An id is digits only, so no wildcard can get in.

- **Dev** (`var.deploy_ref` set, `var.github_environment` null): the
  ref-based shape, pinned to exactly `refs/heads/main` (or whichever ref
  WP09 supplies) via `StringEquals`. FR-014's "dev on merge" needs no
  approval gate, so no environment is involved.
- **Prod** (`var.github_environment` set, `var.deploy_ref` null): the
  environment-based shape, pinned to `repo:<repo>:environment:production`
  (or whichever name WP09 supplies). This is the mechanism that makes
  the required-approval gate part of the **identity**, not only
  something the workflow YAML happens to configure — a subject built
  from a tag-ref pattern alone, with no environment segment, would let
  any tag push assume the role with no approval at all (T034 step 2).

Either shape's OIDC token *also* carries the ref as its own standalone
claim (`token.actions.githubusercontent.com:ref`), independent of which
`sub` shape was produced. Prod's trust policy uses this to pin the tag
pattern too, via a separate `StringLike` condition on that claim
(`var.allowed_tag_ref_pattern`, e.g. `refs/tags/v*`) — so prod's
condition pins the environment (via `sub`) **and** the tag pattern (via
`ref`) at once, rather than choosing one.

### Verified: a branch named like a tag cannot satisfy a tag pattern

The edge case T034 names: could a branch happen to be named so that its
ref matches `refs/tags/v*`? No — verified against GitHub's documented ref
format, not assumed. A git ref's full string always carries its
namespace prefix (`refs/heads/...` for a branch, `refs/tags/...` for a
tag); a branch named literally `v1.2.3` reports as `refs/heads/v1.2.3`,
which `refs/tags/v*` does not match, regardless of what the branch is
named. The ref TYPE, not just the name after the prefix, is part of the
string every `StringLike` condition here compares against. This is the
exact assumption FR-014's "tag *and* approval" depends on, and it holds
structurally, not by convention.

### Workflow runs inside a fork

A `pull_request` from a fork runs in the BASE repository, not the fork —
so its token's subject is `repo:<this-repo>:pull_request`, carrying this
repository's own name, and GitHub denies `id-token: write` to any
`pull_request` trigger from a fork outright; no fork pull request can
obtain a usable OIDC token at all, regardless of what this module pins.
What `StringEquals` on `var.github_repository` actually excludes is a
workflow run **inside** the fork's own repository (e.g. the fork owner's
copy of a workflow, triggered by `push` to their fork) — that token's
subject carries the FORK's name (`repo:<fork-owner>/<fork-repo>:...`),
never this repository's, so pinning `var.github_repository` excludes it.
WP10's workflow adds a second, independent layer (no deploy job
reachable from a `pull_request` trigger at all), matching ARCHITECTURE
§20.2's "deployments never run on pull requests from forks" —
belt-and-braces, not a single point of failure.

## The create-or-consume switch (T033)

GitHub's OIDC provider is **account-wide** in IAM
(`aws_iam_openid_connect_provider` is keyed by its `url`, not by
environment), and both dev and prod live in one AWS account (spec
C-003). If both environments' calls to this module declared the
resource, the second `apply` would fail with `EntityAlreadyExists`.
`var.create_oidc_provider` resolves this: **in this mission's layout,
prod's call sets it `true` (creates the provider) and dev's call sets it
`false` (looks the same provider up by its well-known `url` via
`data.aws_iam_openid_connect_provider`)** — the same shape as the
hosted-zone asymmetry `infra/modules/site` documents (prod's environment
root creates the zone, dev's reads the same id).

**Apply-order consequence for WP12's runbook: prod's root module must
apply before dev's, the one time this resource does not already exist.**
Every other apply order between the two environments, and every
subsequent apply of either, is safe — this is the only resource in the
whole mission where order matters at all.

This is the second cross-environment asymmetry in this mission (the
first is the hosted zone). Two is accepted as reasonable; a third
asymmetry of this shape should prompt asking whether the single-account
decision (C-003) is still the right one, rather than adding it quietly.

## The migration parameter: one name, three places (research R7)

Pooled connections run in transaction-pooling mode, where session-scoped
state does not survive between statements — schema migrations are
exactly the workload that breaks on that. The deploy workflow therefore
reads a **direct, unpooled** parameter for the migration step only:
`/techlatam/<env>/database_url_direct`. This role is granted
`ssm:GetParameter` / `GetParameters` on that parameter alone — the pooled
string is deliberately NOT an input to this module and this role cannot
read it: the application reads the pooled string through its own
execution role (`infra/modules/api`'s, `infra/modules/ingest`'s), and a
deploy role that could also read it would have no genuine use for the
value today but would be one future change away from using it anyway,
and the failure that follows (exhausting the pooler's connection limit)
surfaces as an intermittent production fault, not a Terraform error.

That name is a three-place coupling, named explicitly in each place so a
reviewer can check all three agree:

1. **This module** — `var.database_url_direct_parameter_arn`'s
   description and `iam.tf`'s `ReadDeployParameters` statement.
2. **WP10's deploy workflow** — must read a parameter of this exact
   name for its migration step.
3. **WP12's runbook** — tells the maintainer to create a parameter under
   this exact name as a one-time manual step.

Changing the name in only one of the three breaks the migration step at
deploy time, not at `terraform plan` time — nothing in this module can
catch that kind of drift mechanically.

## What this module takes as input, and why

Every repository name, ARN and account id this module could otherwise
need is an input (C-005); `variables.tf` describes each one, and none of
them is looked up or guessed here. In particular this module does not
look up the three function ARNs, the site bucket or the distribution
itself — WP09 passes them in from WP03's, WP04's and WP06's own module
outputs, so this module never needs to know how those resources are
named.

## Testing: what `terraform test` proves, and what it does not

`deploy-identity.tftest.hcl` asserts, with `mock_provider "aws" {}` and
obviously fake inputs: the subject condition's literal, input-composed
value on two different repository inputs (non-vacuity control), its
`Action` (`sts:AssumeRoleWithWebIdentity`) and its `Principal`
(`Federated` = the OIDC provider's own ARN — the trust policy's
`Resource` field does not exist to assert: the protected resource is
the role itself, implicit in the policy's attachment, not a named
field in the statement); the absence of `*` in the subject value; the
module's own `validation` rejecting a wildcard repository input; the
permission boundary's positive half (the six capabilities a deploy
needs are present, including `s3:ListBucket`), negative half — `UpdateFunctionConfiguration` and
`sts:AssumeRole` specifically, every `iam:` action, and (the general
form that actually catches a service wildcard such as `lambda:*` or
`kms:*`) any Allow action containing a `*` anywhere in its string — and
a fifth check that no Allow statement's `Resource` is exactly `*`,
asserted on **both** fixtures (dev_fixture and prod_fixture_control),
not dev_fixture alone: `DecryptDeployParameters` only renders when
`kms_key_arn` is set, which happens only in prod_fixture_control, so
that statement's `Action` and `Resource` would otherwise carry none of
this coverage at all; and both shapes of every conditional in this
module (OIDC create vs. consume, KMS statement present vs. absent,
state-bucket Deny present vs. absent) across its two fixtures.

### The allowlist (WP13): closing additive, non-wildcard escalation

The five checks above have one gap that three WP08 review rounds left
open on purpose rather than instance-patch a fourth time: the
required-action loop only checks that each of six required actions is
**present**; it never checks that nothing *else* is there. An action
**appended** to a statement that already grants a required one — not a
replacement, not a wildcard, not one of the two forbidden literals, not
an `iam:` action — passes all five checks unchanged. Reproduced against
the merged module before this allowlist existed:
`Action = ["kms:Decrypt", "kms:ScheduleKeyDeletion"]` and
`Action = ["s3:PutObject", "s3:PutBucketPolicy"]` both left the suite at
4 passed / 0 failed.

A sixth check closes this: every action in every `Allow` statement must
be a **member** of a ten-entry allowlist (one entry per capability
`iam.tf` grants — verified against `iam.tf` itself, not assumed),
asserted on both fixtures so `DecryptDeployParameters` — rendered only
in `prod_fixture_control` — is inside the check.

**The allowlist is declared exactly once** — not once per fixture. It
lives in the test file's file-level `variables` block
(`var.deploy_action_allowlist`, above the first `run` block), a value
that is never one of `variables.tf`'s declared module inputs and is
never forwarded into either run's own `variables` block: it exists only
to be read by name, as `var.deploy_action_allowlist`, inside both
`run` blocks' membership `assert` conditions. (Round 1 of this review
found the allowlist written out as two separate, independently-typed
ten-item literals — one per fixture — with a comment claiming they were
"declared once"; the two happened to be byte-identical, so coverage was
correct, but the claim was not, and nothing would have caught the two
drifting apart, which specifically mattered because
`prod_fixture_control`'s copy was the *only* coverage for
`DecryptDeployParameters`. Collapsing to one file-level value, read by
both fixtures, removes the second copy rather than adding a check that
tolerates it.) `DenyStateBucket` is outside the allowlist on purpose:
it is a `Deny`, and the check only ever looks at `Effect == "Allow"`
statements (the same `flatten([s.Action])` shape the other loops use,
load-bearing for the same reason: `DenyStateBucket`'s own `Action` is the
bare string `"s3:*"`, not a list, and the ternary's two branches must
return the same type). Its exclusion stays self-defending: an existing,
separate assertion already pins its `Effect` to exactly `"Deny"`, so
flipping it to `"Allow"` reddens that assertion directly, and — because
the action loops then start reading its `s3:*` as an Allow action — the
pre-existing wildcard loop and this allowlist loop as well.

This allowlist covers only `aws_iam_role_policy.deploy`'s own inline
policy (`iam.tf`). It does **not** cover `main.tf`'s trust-policy
statement (`GitHubOIDC`, on `aws_iam_role.deploy.assume_role_policy`):
that is a different JSON document, in a different action namespace
(`sts`, not `lambda`/`ssm`/`s3`/`cloudfront`/`kms`), and folding it into
a ten-action deploy-permissions list would not express anything
meaningful about it. `GitHubOIDC`'s own `Action` is already pinned
exactly — `sts:AssumeRoleWithWebIdentity`, nothing else — by the
pre-existing trust-policy checks above, on both fixtures; this
allowlist does not add anything to that coverage and is not claimed to.

### The trust policy's statement count (WP13 round 2): the adjacent hole, one document over

Every trust-policy assertion above indexes straight into
`Statement[0]` and never once asks how many elements that list has. A
second `Statement` appended to `assume_role_policy` — for example a new
`Allow` with `Principal = "*"` — is the same additive-escalation class
the allowlist above closes for the inline policy, one JSON document
over, and would leave `Statement[0]` exactly as it was: every
`Statement[0]`-indexed assertion stays green, because none of them ever
looks at `Statement[1]`. A seventh check closes this, on both fixtures:
`length(jsondecode(aws_iam_role.deploy.assume_role_policy).Statement) == 1`.
Reproduced: a second statement injected into `main.tf`'s trust policy
left the suite green before this assertion existed, and reddened on
both fixtures once it was added.

It does **not** prove, and does not claim to: that no IAM user resource
or IAM access key resource exists anywhere in this module (see "What
this role cannot do" above); that the real IAM policy document is valid
JSON and syntactically acceptable to AWS (`jsonencode`'s output is
exercised by `terraform validate`, not by a mocked `terraform test` run);
or that GitHub actually produces the claim shapes this module assumes
(that is a documentation-verified assumption, recorded above under
"Verified", not something a mocked run can exercise — research R1).

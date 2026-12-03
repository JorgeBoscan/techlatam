# infra/RUNBOOK.md — day 6: turning this definition into running infrastructure

Written against the **merged** code (all seven modules, both environment
roots, both deploy workflows), not against the planning draft
(`kitty-specs/v0-07-aws-deployment-01M8P657/quickstart.md`) — see the
handover note for every place the two disagreed and which one won
(the code, always). FR-020, SC-001: no step below asks you to decide or
figure out a value; every value is either produced by an earlier step or
named here as already existing.

**Rules for the whole sitting**

- Do every step in order. Several steps fail in confusing ways if an
  earlier one is skipped — each names its own failure symptom.
- Finish `dev` completely before starting `prod`, with one exception:
  **prod's hosted zone and GitHub OIDC provider must exist before dev's
  first apply** (step 6 below) — both are owned by prod's environment
  root, and dev's own root reads them (data-model.md's Environment
  table: "Hosted zone | reads prod's | owns it").
- Nothing here runs from an agent session (spec C-002). Every command
  below is yours to run, by hand, with your own credentials.

---

## Prerequisites

### 1. Register the domain

Register the production domain at the registrar `docs/DECISIONS.md`
names (Porkbun). This runbook writes it as `example.invalid` throughout
— substitute your real domain wherever that appears. Leave the
nameservers alone for now — prod's hosted zone does not exist until
step 6, so there is nothing to point at yet. Turn WHOIS privacy on.

**Verify**: the registrar's dashboard shows the domain as registered,
nameservers still at the registrar's default.

### 2. Bootstrap the Terraform state bucket

Create one private, encrypted, versioned S3 bucket in `us-east-2` for
Terraform state (research R8). Block all public access. Record the
bucket name in the private data repository — never in this folder
(infra/AGENTS.md, C-005).

Both environment roots' `versions.tf` declare a partial `backend "s3"`
configuration (bucket and key supplied at `init` time, never
hardcoded). There is no committed `backend.hcl.example` in either root
— `.gitignore` excludes a real `backend.hcl` (so one is safe to keep
locally, never committed), but the simplest path is passing
`-backend-config` flags directly at `init` time, which step 6 and
step 7 below do. The key for each root is already named in its own
`versions.tf`: `envs/dev/terraform.tfstate` and
`envs/prod/terraform.tfstate` — the two never share a key.

**Verify**: the bucket's Properties tab shows versioning "Enabled" and
default encryption "Enabled"; the Permissions tab shows all four
public-access-block settings on.

### 3. Store the parameters

Every parameter below is per environment — so twelve stored values in
total, six per environment. Three already exist from earlier missions;
three are new to this mission.

| Parameter | Kind | Exists today? | How to get it |
|---|---|---|---|
| `/techlatam/<env>/neon_api_key` | SecureString | yes | Neon dashboard → API keys |
| `/techlatam/<env>/database_url` (pooled) | SecureString | yes | Neon dashboard, that branch's pooled connection string |
| `/techlatam/<env>/openrouter_api_key` | SecureString | yes | OpenRouter dashboard |
| `/techlatam/<env>/database_url_direct` | SecureString | **no — new** | Neon dashboard, that branch's **direct (non-pooled)** connection string. Read by the deploy workflow's migration step (`.github/workflows/deploy-dev.yml`, `deploy-prod.yml`) and granted to the deploy role by `infra/modules/deploy-identity`. This exact name — `/techlatam/<env>/database_url_direct` — is a three-place coupling: this stored parameter, `infra/modules/deploy-identity`'s `database_url_direct_parameter_arn` input (wired from `infra/modules/data`'s output of the same name), and the deploy workflows' own read. Get the name wrong in Parameter Store and the first migration step fails naming the parameter, not silently. |
| `/techlatam/<env>/google/client-id` | String | **no — new** | Google Auth Platform, see step 4 below |
| `/techlatam/<env>/google/client-secret` | SecureString | **no — new** | same client |

**Verify**: `aws ssm get-parameters-by-path --path /techlatam/dev --recursive`
(and the same for `/techlatam/prod`) lists all six names for that
environment.

### 4. Create the Google OAuth clients (placeholder redirect)

One client per environment (Google Auth Platform → Clients → new "Web
application" client). Follow `infra/modules/auth/README.md`'s "ordering
loop" exactly — it is reproduced here because it spans an apply this
runbook also controls:

1. Create the client with a **placeholder** redirect URI — any
   syntactically valid `https://` URL; nothing reaches it yet.
2. Store the client's id and secret as the two `google/*` parameters
   from step 3, for that environment.
3. (Deferred to step 7/9 below) Apply that environment's root.
4. Read that environment's `hosted_domain` output from the apply
   result. **Its shape differs by environment**: in dev it is
   `<prefix>.auth.<region>.amazoncognito.com`; in prod, now that prod
   has a real Cognito custom domain, it is `auth.example.invalid` itself.
5. Go back to the Google client and correct its redirect URI to
   `https://<hosted_domain output>/oauth2/idpresponse`.

If step 3 (the apply) runs before this client exists and its
parameters are stored, `infra/modules/auth`'s `idp.tf` fails the apply
outright, naming the missing parameter — deliberately: a fallback that
let the apply succeed would create a user pool whose Google sign-in is
silently absent.

### 5. Configure the `production` GitHub Environment

In the repository's Settings → Environments, create an environment
named exactly `production` with **required reviewers** configured.
Without this, `.github/workflows/deploy-prod.yml`'s `environment:
production` key runs the deploy job unattended on every matching tag
push — FR-014's approval gate would not exist, only look like it does
from reading the workflow file. This is a step, not a note: do it now,
before step 12 (the first production deploy) is possible.

Also add, as GitHub Actions **Variables** (never **Secrets** — none of
these values are secret, and `vars.*` is what both deploy workflows
read, C-005): `DEV_DEPLOY_ROLE_ARN`, `DEV_API_FUNCTION_NAME`,
`DEV_MCP_FUNCTION_NAME`, `DEV_INGEST_FUNCTION_NAME`,
`DEV_SITE_BUCKET_NAME`, `DEV_DISTRIBUTION_ID`, `DEV_API_HOSTNAME`, and
the same seven names with a `PROD_` prefix. Every value comes from the
apply output in steps 7 and 9 below (`terraform output`) — nothing here
is invented ahead of the apply that produces it.

**Verify**: the `production` environment's page lists at least one
required reviewer; the repository's Variables tab lists all fourteen
names (empty values are fine until steps 6/8 fill them in).

---

## Apply

### 6. Prod's hosted zone and GitHub OIDC provider first

Prod's environment root owns the shared Route 53 hosted zone
(`infra/envs/prod/zone.tf`) and creates the account-wide GitHub OIDC
provider (`create_oidc_provider = true` in prod's
`deploy-identity` module call); dev's root only reads both. Applying
dev first fails on the hosted zone with "no matching Route 53 zone
found" — this mission's asymmetry, not a definition bug
(data-model.md's Environment table).

```
cd infra/envs/prod
terraform init \
  -backend-config="bucket=<the state bucket from step 2>" \
  -backend-config="key=envs/prod/terraform.tfstate" \
  -backend-config="region=us-east-2"
export NEON_API_KEY="<value of /techlatam/prod/neon_api_key>"
terraform plan \
  -target=aws_route53_zone.shared \
  -target=module.deploy_identity.aws_iam_role.deploy   # read it before applying
terraform apply \
  -target=aws_route53_zone.shared \
  -target=module.deploy_identity.aws_iam_role.deploy
```

`provider "neon"` (`infra/envs/prod/main.tf`) reads its API key from
the `NEON_API_KEY` environment variable, not from a Terraform input —
Terraform cannot read a `SecureString` into its own provider
configuration without a chicken-and-egg problem, so this is an export,
every session, not a one-time step. The same applies to step 7 below
(dev) and step 9 (the Google-client correction needs no key, but a
second `terraform apply` in either root does).

**This apply is targeted, not bare.** `infra/envs/prod/modules.tf` and
`modules_site.tf` call all seven modules unconditionally — correctly,
`docs/DECISIONS.md` forbids enable flags — so a bare `terraform apply`
here would also create every ACM certificate this root declares
(`infra/modules/site`, `infra/modules/api`, `infra/modules/auth`) and
start their validation waits *before* the nameserver delegation below
has happened, and those waits time out at 30 minutes
(`infra/modules/api/variables_domain.tf`'s `acm_validation_timeout_minutes`)
rather than fail cleanly — read as an ACM fault when it is really this
ordering problem. The two `-target` flags above avoid that:

- `-target=aws_route53_zone.shared` creates only the zone — nothing
  else in this root feeds it an input, so nothing else is pulled in.
- `-target=module.deploy_identity.aws_iam_role.deploy` creates the
  deploy role together with its one real dependency, the GitHub OIDC
  provider (`local.oidc_provider_arn`, referenced in the role's trust
  policy in `infra/modules/deploy-identity/main.tf`, defined in that
  module's `oidc.tf`). This deliberately targets
  the **role**, not the whole `module.deploy_identity` — that module's
  *permissions* policy (`aws_iam_role_policy.deploy`,
  `infra/modules/deploy-identity/iam.tf`) reads
  `module.api`, `module.ingest`, `module.site` and `module.data`'s
  outputs, so targeting the module as a unit would pull in the same
  certificate-creating modules this targeted apply exists to avoid. The
  role's permissions policy attaches later, in step 9's full apply —
  the role's ARN is already final now and safe to record.

Terraform prints `Warning: Resource targeting is in effect` for this
one apply; that is expected here and is the only step in this runbook
where it should appear. Step 9 below re-runs this same root with a
bare, untargeted `terraform apply`: Terraform finds these two resources
already satisfied (no changes) and creates everything else
(`auth`, `api`, `ingest`, `site`, `cost`, `data`, and this module's
permissions policy).

Take the zone's four nameservers (`terraform output
hosted_zone_name_servers`) to the registrar and point your domain's
nameservers at them. Wait for delegation:

```
dig NS example.invalid
```

**Until this returns the Route 53 nameservers, every certificate
validation below (dev's and prod's) waits — it does not fail.** A
10-minute ACM validation timeout that fires here reads like an ACM
fault; it is a DNS-propagation race against delegation that had not
finished, and the fix is patience, not a definition change.

Record `DEV_DEPLOY_ROLE_ARN` and `PROD_DEPLOY_ROLE_ARN` (from
`terraform output deploy_role_arn` in each root) as GitHub Variables —
prod's role exists after this step's targeted apply; dev's after
step 7's full apply.

### 7. Apply `dev` in full

```
cd infra/envs/dev
terraform init \
  -backend-config="bucket=<the state bucket from step 2>" \
  -backend-config="key=envs/dev/terraform.tfstate" \
  -backend-config="region=us-east-2"
export NEON_API_KEY="<value of /techlatam/dev/neon_api_key>"
terraform plan -var-file=<your dev tfvars>   # read it before applying
terraform apply -var-file=<your dev tfvars>
```

**Read the plan before applying. Three checks, in this order:**

1. **Every `neon_*` line says `import`, not `create`.** A `create`
   means `neon_project_id`, `neon_branch_id` or `neon_endpoint_id` is
   wrong, and applying it creates a second, empty Neon project rather
   than adopting the existing one. Stop and fix the identifier before
   applying.
2. **Every resource name carries the `tl-dev-` prefix.** A resource
   without it is a bug (data-model.md's Environment invariant), not a
   style issue.
3. **Nothing appears that is not in `infra/COSTS.md`'s inventory.**
   An extra resource type here is either a plan error or an unapproved
   cost (C-007) — stop and report it, do not apply through it.

**Dev reserves no Lambda concurrency for now.** The plan shows
`reserved_concurrent_executions = -1` on the api, mcp and ingest
functions. The AWS account's limit is 10, and AWS requires 100 slots to
stay unreserved, so any reservation would be refused. As soon as the
limit is at least 104 (dev alone) or 120 (dev plus prod), set dev's
three defaults in `infra/envs/dev/variables_limits.tf` back to api 2,
mcp 1, ingest 1 and apply again. Check the current limit with
`aws lambda get-account-settings --query AccountLimit.ConcurrentExecutions`.
**Do not apply prod (step 9) before the limit is at least 120 and dev's
reservations are back.** (`docs/DECISIONS.md`, 2026-12-03.)

**Named failure modes at this step, each with its symptom:**

- The ACM certificate-validation wait (`aws_acm_certificate_validation`
  in `infra/modules/site` and `infra/modules/api`) times out after ~10
  minutes if delegation (step 6) has not actually propagated yet — read
  as a DNS-propagation race, not an ACM fault.
- A missing stored parameter (step 3 or step 4 incomplete) fails the
  apply **by name**, not by producing a pool without sign-in
  (`infra/modules/auth/README.md`'s "no `try`, no coalesce" guard).
- Cognito's custom domain is prod-only (dev uses the free prefix
  domain), so this failure mode does not apply to dev's apply.

**Run the apply a second time with nothing changed, and confirm it
reports no resource replacements** (SC-007). This is the only place
this guarantee can be checked — no offline check in this mission has
state to compare against. If the second apply reports a replacement on
an unchanged definition, something here is not idempotent (most likely
a function whose `lifecycle.ignore_changes` scope is wrong, per
`infra/modules/api/README.md`'s "drift boundary" section) — **report
it, do not apply through it.**

**Verify**: the apply output's hostname serves the placeholder
response over a valid certificate — `curl https://api.<public_hostname
output>/healthz` responds without a certificate or DNS error; both
budgets appear in the AWS Budgets console; `terraform output
hosted_domain` is ready for step 4's "go back and correct the redirect
URI" (dev's client).

Record `DEV_API_FUNCTION_NAME`, `DEV_MCP_FUNCTION_NAME`,
`DEV_INGEST_FUNCTION_NAME` (from `api_function_name`,
`mcp_function_name`, `ingest_function_name`), `DEV_SITE_BUCKET_NAME`
(`bucket_name`), `DEV_DISTRIBUTION_ID` (`distribution_id`),
`DEV_API_HOSTNAME` (`api.<public_hostname>`) and
`DEV_DEPLOY_ROLE_ARN` (`deploy_role_arn`) as GitHub Variables now.

### 8. Correct the dev Google client's redirect URI

Take `terraform output hosted_domain` from step 7 and set it as the
dev Google client's real redirect URI
(`https://<hosted_domain>/oauth2/idpresponse`), replacing the
placeholder from step 4.

**Verify**: starting a sign-in reaches Google's consent screen and
returns to the pool without an error.

### 9. Apply `prod` in full

**First check that the Lambda concurrency limit is at least 120 and that
dev's reservations are back (step 7).**

Same command shape as step 7, against `infra/envs/prod`, with prod's
own tfvars. Same three plan checks, with `tl-prod-` prefixes. Run the
repeat-apply check again (SC-007) — prod's idempotency is its own
proof, not inherited from dev's.

One prod-only ordering trap, from `infra/modules/auth/README.md`'s "Day
6: the custom-domain ordering trap": **prod's apex `A`/`AAAA` record
(from `infra/modules/site`) must already exist and resolve before
`infra/modules/auth`'s Cognito custom domain
(`aws_cognito_user_pool_domain`) is applied.** WP09's environment root
wires an explicit `depends_on` for this, so a single `terraform apply`
of the whole root handles the order correctly — this note exists so
that if the apply fails or hangs on the Cognito custom domain, you
check the apex record first before investigating anything else.

**Verify**: same four checks as step 7 (placeholder over a valid
certificate, gateway endpoint responds, both budgets listed,
`hosted_domain` ready), plus: prod's `hosted_domain` output is now
`auth.example.invalid` itself (a real custom domain), not a Cognito
prefix domain.

Record `PROD_API_FUNCTION_NAME`, `PROD_MCP_FUNCTION_NAME`,
`PROD_INGEST_FUNCTION_NAME`, `PROD_SITE_BUCKET_NAME`,
`PROD_DISTRIBUTION_ID`, `PROD_API_HOSTNAME` and
`PROD_DEPLOY_ROLE_ARN` as GitHub Variables now, the same way step 7
did for dev.

### 10. Correct the prod Google client's redirect URI

Same as step 8, using prod's `hosted_domain` output and prod's Google
client.

---

## First deploy

### 11. Ship real code into `dev`

Merge to the main line. `deploy-dev.yml` deliberately has no
`workflow_dispatch` trigger (T042 step 1), so there is no Run-workflow
button — if `main` already has everything and no new merge will
trigger it, re-run the existing run's jobs from the Actions tab
instead. It applies migrations first, then replaces each function's
code, then the site, then checks `/healthz`.

**Verify**: the dev hostname's `/healthz` response changes from the
placeholder's behaviour to the real application's. This check matters
on its own — a deploy that silently left the placeholder in place
(a skipped `update-function-code`, say) otherwise looks like a
successful deploy from the outside.

### 12. Ship production

Tag a release (e.g. `v0.0.1`) and push the tag. Approve the
`production` environment's pending deployment when GitHub asks (step 5
is what makes this approval exist at all). Same verification as
step 11, against prod's hostname.

---

## After the sitting

- **Create the non-owner application database role by hand**, per
  environment (research R6). `infra/modules/data` deliberately never
  manages this role — nothing reports drift if it is missing or
  dropped later, which is the accepted trade-off, not an oversight.
  Verify the role exists and can only `INSERT` into `admin_audit`, per
  `docs/DECISIONS.md`'s entry on this.
- **Confirm the budget email subscription**, per environment: the SNS
  console (or `aws sns list-subscriptions-by-topic --topic-arn
  <topic_arn output>`) must show `Confirmed`, not
  `PendingConfirmation` — an unconfirmed subscription delivers nothing,
  silently (`infra/modules/cost/README.md`'s "unconfirmed-subscription
  trap").
- **Set the account-level spend limit** (minimum US$20) in Billing
  preferences, as the backstop behind the US$5/US$10 budget alarms
  (ARCHITECTURE §20.4). This account's Free Tier credits expire around
  2027-05-27; do this before then or the account risks suspension on
  the Free plan. Note, since this is the first document in this
  mission to describe what happens at the spend ceiling: **the
  application's own response at the ceiling is to alarm, nothing
  more.** The hard stop lives entirely outside this codebase —
  OpenRouter's own prepaid credit cap (US$5/month on prod, US$1/month
  on dev) and this account spend limit — and nothing in this
  definition or in the application pauses itself.
- Record every real value you used (bucket name, account id, domain
  registrar login, Google client secrets) in the private data
  repository. Never in this folder.

---

## Undo

| Step | How to undo |
|---|---|
| 6, 7, 9 (apply) | `terraform destroy` in that environment. Safe for `dev`. For `prod`, destroying the hosted zone means re-delegating at the registrar from scratch — destroy the zone last, and only deliberately. |
| 8, 10 (redirect URI) | Edit the Google client in Google Auth Platform; nothing in AWS changes. |
| 11, 12 (deploy) | There is no Lambda alias to flip in this definition — only `update-function-code` + `publish-version`. Going back means shipping forward with the old source: re-run `deploy-dev.yml` against the prior commit, or push a new tag built from the prior release for `deploy-prod.yml`. Migrations are expand-only (§20.6), so the previous code keeps running against the newer schema — **never** roll a migration back to "match" older code; that is the dangerous direction. |
| 4 (Google clients) | Delete the client in Google Auth Platform; delete its two stored parameters. |
| 3 (parameters) | Deleting a parameter breaks the next apply (naming it), not the running service. |
| 2 (state bucket) | Do not delete while any environment exists — the state is the only record of what Terraform believes exists. |

---

## What this runbook assumes, and what to do if it is wrong

Every step above was written against a definition that has never been
applied (research R1: this mission's whole verification bar is
offline — `terraform fmt`, `validate -backend=false`, `tflint`,
`checkov`, `terraform test` with mocked providers). **The first real
apply is the first proof** of this account's IAM permissions, its SCP
behaviour, the beta `neondatabase/neon` provider's actual behaviour,
and real certificate validation timing. Where a step above says
"verify", the check exists because failing it silently is plausible,
not because it is guaranteed to pass. If a step fails in a way not
described here, that is a finding about the definition this mission
produced, not about your account — report it rather than working
around it; a workaround here is exactly what the next environment
would then inherit.

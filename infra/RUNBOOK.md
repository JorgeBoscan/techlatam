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

**Verify** (names only; this command returns no value and decrypts
nothing). It lists the parameter names under `/techlatam/<env>/`,
including the nested `google/...` ones, and prints every one of the six
that is missing. It works in bash and in zsh. Run it for `dev`, then change
the first line to `env=prod` and run it again:

```
env=dev
have="$(aws ssm describe-parameters \
  --parameter-filters "Key=Name,Option=BeginsWith,Values=/techlatam/$env/" \
  --query 'Parameters[].Name' --output text)" || { echo "the aws call failed"; have=""; }
missing=0
for n in neon_api_key database_url openrouter_api_key database_url_direct google/client-id google/client-secret; do
  printf '%s\n' "$have" | tr '\t' '\n' | grep -qx "/techlatam/$env/$n" || { echo "MISSING /techlatam/$env/$n"; missing=1; }
done
[ "$missing" = 0 ] && echo "all six names are present"
```

It must end with `all six names are present`. If `the aws call failed`
appears, the list is not trustworthy and all six names print as missing: fix
the credentials first.

Replacing the values of the four secrets (`neon_api_key`,
`database_url`, `openrouter_api_key`, `database_url_direct`) is optional.
`infra/modules/data` never reads them, so nothing it applies puts a value
into Terraform state. If an earlier apply used an older version of that
module, which did read them, the old state still holds copies, and
replacing the values makes those copies useless.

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

The deploy workflows also read GitHub Actions **Variables** (never
**Secrets** — none of these values are secret, and `vars.*` is what both
deploy workflows read, C-005): `DEV_DEPLOY_ROLE_ARN`,
`DEV_API_FUNCTION_NAME`, `DEV_MCP_FUNCTION_NAME`,
`DEV_INGEST_FUNCTION_NAME`, `DEV_SITE_BUCKET_NAME`, `DEV_DISTRIBUTION_ID`,
`DEV_API_HOSTNAME`, `DEV_COGNITO_DOMAIN`, `DEV_COGNITO_CLIENT_ID`, and the
same nine names with a `PROD_` prefix. The two `COGNITO` ones are the
sign-in settings the website is built with: `*_COGNITO_DOMAIN` is that
environment's `hosted_domain` output (a bare hostname, no scheme) and
`*_COGNITO_CLIENT_ID` is its `app_client_id` output. Both are public values
(they ship inside the website), not secrets. **Do not add them yet.** Add the `DEV_` ones only after the dev apply (step 7)
and the `PROD_` ones only after the prod apply (step 9), each environment's
`*_DEPLOY_ROLE_ARN` last (step 9 records `PROD_DEPLOY_ROLE_ARN`): every value comes
from that apply's output (`terraform output`), and a `DEV_DEPLOY_ROLE_ARN`
that exists before the apply opens the deploy gate on a role that is not
there.

**Verify**: the `production` environment's page lists at least one
required reviewer.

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
  -target=module.deploy_identity.aws_iam_role.deploy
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

Read the plan before you apply. **This apply is targeted, not bare.** `infra/envs/prod/modules.tf` and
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

Do not record `PROD_DEPLOY_ROLE_ARN` yet: step 9 records it, after the
full prod apply, last of the `PROD_` variables. Dev's role does not exist
until step 7's full apply, so `DEV_DEPLOY_ROLE_ARN` is recorded there, last
of the `DEV_` variables.

### 7. Apply `dev` in full

First the name check from step 3, for dev (names only, nothing is
decrypted). It must end with `all six names are present`:

```
env=dev
have="$(aws ssm describe-parameters \
  --parameter-filters "Key=Name,Option=BeginsWith,Values=/techlatam/$env/" \
  --query 'Parameters[].Name' --output text)" || { echo "the aws call failed"; have=""; }
missing=0
for n in neon_api_key database_url openrouter_api_key database_url_direct google/client-id google/client-secret; do
  printf '%s\n' "$have" | tr '\t' '\n' | grep -qx "/techlatam/$env/$n" || { echo "MISSING /techlatam/$env/$n"; missing=1; }
done
[ "$missing" = 0 ] && echo "all six names are present"
```

```
cd infra/envs/dev
terraform init \
  -backend-config="bucket=<the state bucket from step 2>" \
  -backend-config="key=envs/dev/terraform.tfstate" \
  -backend-config="region=us-east-2"
export NEON_API_KEY="<value of /techlatam/dev/neon_api_key>"
terraform plan -var-file=<your dev tfvars>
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

**Dev reserves Lambda concurrency: api 2, mcp 1, ingest 1.** The AWS
account's limit is 1,000, and AWS keeps 100 unreserved, so these fit.
Check the limit with
`aws lambda get-account-settings --query AccountLimit.ConcurrentExecutions`.
**Do not apply prod (step 9) before the limit is at least 120**; prod's
ingest also reserves 1. (`docs/DECISIONS.md`, 2026-12-04 and 2026-12-05.)

**Named failure modes at this step, each with its symptom:**

- The ACM certificate-validation wait (`aws_acm_certificate_validation`
  in `infra/modules/site` and `infra/modules/api`) times out after ~10
  minutes if delegation (step 6) has not actually propagated yet — read
  as a DNS-propagation race, not an ACM fault.
- Only the two Google parameters (`google/client-id` and
  `google/client-secret`; step 3 or step 4 incomplete) fail the apply,
  **by name**, not by producing a pool without sign-in
  (`infra/modules/auth/README.md`'s "no `try`, no coalesce" guard). The
  other four parameters are never read by an apply, so a missing one
  does not stop it: `database_url` missing stops the API's next start,
  `database_url_direct` missing stops the deploy's migration step. That
  is why the name check comes first.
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

Record the `DEV_` variables now, **`DEV_DEPLOY_ROLE_ARN` last**: once it
is set, a merge to `main` runs the deploy. `DEV_API_FUNCTION_NAME`,
`DEV_MCP_FUNCTION_NAME`, `DEV_INGEST_FUNCTION_NAME` (from
`api_function_name`, `mcp_function_name`, `ingest_function_name`),
`DEV_SITE_BUCKET_NAME` (`bucket_name`), `DEV_DISTRIBUTION_ID`
(`distribution_id`), `DEV_API_HOSTNAME` (exactly `api.<public_hostname>`,
no `https://`, no path) and then `DEV_DEPLOY_ROLE_ARN`
(`deploy_role_arn`). The deploy builds the site and checks the MCP and
site addresses from `DEV_API_HOSTNAME`: it removes the leading `api.`
for the site and uses `mcp.` plus that for MCP.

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

First the name check, for prod (the same command as step 3, names only,
nothing is decrypted). It must end with `all six names are present`:

```
env=prod
have="$(aws ssm describe-parameters \
  --parameter-filters "Key=Name,Option=BeginsWith,Values=/techlatam/$env/" \
  --query 'Parameters[].Name' --output text)" || { echo "the aws call failed"; have=""; }
missing=0
for n in neon_api_key database_url openrouter_api_key database_url_direct google/client-id google/client-secret; do
  printf '%s\n' "$have" | tr '\t' '\n' | grep -qx "/techlatam/$env/$n" || { echo "MISSING /techlatam/$env/$n"; missing=1; }
done
[ "$missing" = 0 ] && echo "all six names are present"
```

Then the same command shape as step 7, against `infra/envs/prod`, with
prod's own tfvars. Same three plan checks, with `tl-prod-` prefixes. Run the
repeat-apply check again (SC-007) — prod's idempotency is its own
proof, not inherited from dev's.

One prod-only ordering rule, from `infra/modules/auth/README.md`'s
"Day 6: the custom-domain ordering": Cognito creates a custom domain
(`aws_cognito_user_pool_domain`) only once an `A` record exists for the
parent domain, which is prod's apex record from `infra/modules/site`. The
environment root passes that record's fqdn to the auth module
(`parent_domain_ready`), so Terraform creates the apex record first and
the Cognito domain after it: **one normal apply of the whole root works**,
with no second pass. The distribution's CSP reads only the auth module's
`hosted_domain`, which is built from the custom domain name and so does
not wait for the Cognito domain. If the apply fails on the Cognito
domain, check the apex record first.

**Verify**: same four checks as step 7 (placeholder over a valid
certificate, gateway endpoint responds, both budgets listed,
`hosted_domain` ready), plus: prod's `hosted_domain` output is now
`auth.example.invalid` itself (a real custom domain), not a Cognito
prefix domain.

Record `PROD_API_FUNCTION_NAME`, `PROD_MCP_FUNCTION_NAME`,
`PROD_INGEST_FUNCTION_NAME`, `PROD_SITE_BUCKET_NAME`,
`PROD_DISTRIBUTION_ID`, `PROD_API_HOSTNAME` (exactly
`api.<public_hostname>`), `PROD_COGNITO_DOMAIN` (the `hosted_domain` output)
and `PROD_COGNITO_CLIENT_ID` (the `app_client_id` output) as GitHub Variables now, the same way step 7
did for dev, and then `PROD_DEPLOY_ROLE_ARN` (`deploy_role_arn`), last. The
prod deploy runs on a tag, so no merge starts it, but the variable is what
lets it run.

### 10. Correct the prod Google client's redirect URI

Same as step 8, using prod's `hosted_domain` output and prod's Google
client.

---

## First deploy

### 11. Ship real code into `dev`

`deploy-dev.yml` deliberately has no `workflow_dispatch` trigger
(T042 step 1), so there is no Run-workflow button. A merge to `main`
starts it. What it does, in order: builds the three programs and the
site (the site build stops if its three addresses are wrong), applies
migrations, replaces each function's code, uploads the site, and
**ends with a check** of the three services: the API's `/healthz`
answers `{"status":"ok"}` (it says only that the app is running, it does
not use the database), MCP answers `401` (closed until sign-in exists,
but running), and the home page and `/en/faq` are the pages that were just
built. It retries for up to 120 seconds and then fails, naming every
service that did not answer.

Dev needs an apply whenever its settings change: the deploy role cannot
change a Lambda's settings, and must not. Pick the order that matches
the state of the variables.

**First rollout, use this order only if `DEV_DEPLOY_ROLE_ARN` is not set:**

1. **Check.** List the variable names only, never their values:
   `gh variable list --json name`. If `DEV_DEPLOY_ROLE_ARN` is not in
   the list, continue here; if it is, use the other order below.
2. **Merge.** Merge to `main`. The deploy is skipped, because
   `preflight` finds no role.
3. **Name check.** The step 3 command, for dev. It must end with
   `all six names are present`.
4. **Apply.** From the newest `main` commit: `terraform plan`, read it
   (step 7's three checks), then `terraform apply`, as in step 7.
5. **Set variables.** From step 7's outputs: `DEV_API_FUNCTION_NAME`,
   `DEV_MCP_FUNCTION_NAME`, `DEV_INGEST_FUNCTION_NAME`,
   `DEV_SITE_BUCKET_NAME`, `DEV_DISTRIBUTION_ID`, `DEV_API_HOSTNAME`
   (exactly `api.<public_hostname>`, no scheme), `DEV_COGNITO_DOMAIN`
   (`hosted_domain`), `DEV_COGNITO_CLIENT_ID` (`app_client_id`) and, last,
   `DEV_DEPLOY_ROLE_ARN`.
6. **Re-run all jobs.** In the Actions run of the newest `main` commit
   (never an older one), choose "Re-run all jobs", not only `deploy`:
   re-running only `deploy` keeps the old answer of `preflight`, which
   said "skip".
7. **Page check.** After the run passes, open `/en/faq` on the dev
   site, click a button, and check in the browser's network tab that the
   page's content type is `text/html`.

**Later changes that need new settings, use this order if
`DEV_DEPLOY_ROLE_ARN` is already set:**

1. **Name check.** The step 3 command, for dev.
2. **Apply.** From the commit to be merged, before merging:
   `terraform plan`, read it, then `terraform apply`. A merge to `main`
   starts a deploy, and new code can need settings the apply provides.
3. **Confirm variables.** All nine `DEV_` variables are set:
   `DEV_DEPLOY_ROLE_ARN`, `DEV_API_FUNCTION_NAME`,
   `DEV_MCP_FUNCTION_NAME`, `DEV_INGEST_FUNCTION_NAME`,
   `DEV_SITE_BUCKET_NAME`, `DEV_DISTRIBUTION_ID`, `DEV_API_HOSTNAME`,
   `DEV_COGNITO_DOMAIN`, `DEV_COGNITO_CLIENT_ID`
   (`gh variable list --json name` shows the names).
4. **Merge.** Merge to `main`.
5. **Page check.** The same as step 7 of the first rollout.

If you merge first in this second order, the deploy's check can fail,
because the new code may need a setting that only the apply provides. The
fix is to apply, then re-run the failed job of the newest `main` run.

**Sign-in settings: the order that must not be reversed.** The website is
built with `DEV_COGNITO_DOMAIN` and `DEV_COGNITO_CLIENT_ID`, and the page's
Content Security Policy (set by Terraform) allows the sign-in host only after
the dev apply. So: (1) `terraform apply` in `infra/envs/dev`, **before**
merging to `main`; (2) set the two `DEV_COGNITO_*` repository variables from
that apply's `hosted_domain` and `app_client_id` outputs, **before** the
merge; (3) merge to `main`, which deploys dev; (4) run
`scripts/deploy/check-sign-in.sh <api-url>` by hand, once, with an ID token
from a real sign-in (the smoke check). Get the token by signing in on the
deployed site, opening the browser's network tab and copying the bearer
value from the `Authorization` header of the site's own `GET /v1/me`
request. It must be the ID token, not an access token and not the stored
refresh token (either gives a misleading 401 or a shape error). Put it in
`SIGN_IN_ID_TOKEN` or type it at the script's hidden prompt, never as an
argument or on any command line that shell history records. If you
merge first, the site build stops with a message naming the missing
sign-in setting and nothing is deployed. If the variables are set but
the apply has not run, the deploy succeeds, but the browser blocks the
sign-in code exchange because the policy does not yet list the sign-in
host, so no ID token can be obtained for the check in (4). The fix in both cases is to finish the missing step, then
re-run all jobs of the newest `main` run. In the first-rollout order above,
the two variables are set in its step 5, before "Re-run all jobs".

**Verify**: the deploy run is green, which includes its last step, the
service check. The check's `FAIL` lines say which service failed and
why. A deploy that silently left the placeholder in place (a skipped
`update-function-code`, say) would fail here instead of looking like a
successful deploy from the outside.

**After the first deploy, once: check the real tool's excludes.** The
upload keeps each page's short-address copy (`/en/faq`) by excluding its
name from the one sync that deletes. Tests use a pretend `aws`; this
checks the real one. In the deploy run's log, the `+ aws s3 sync` line
with the long list of `--exclude` flags is that sync. The log line starts
with `+ `, which is the log's own marker and not part of the command: copy
from `aws` on. The log quotes each argument, so what you copy pastes into
bash or zsh with the same arguments. From a build of the deployed commit,
run that command yourself with your own `web/out` as the source and
`--dryrun` added:

```
aws s3 sync web/out s3://<bucket> --delete --dryrun <the --cache-control and every --exclude from the log line>
```

Never run it without `--dryrun`. It must list no short address (`en`,
`en/faq`, ...) for deletion.

### 12. Ship production

Tag a release (e.g. `v0.0.1`) and push the tag. Approve the
`production` environment's pending deployment when GitHub asks (step 5
is what makes this approval exist at all). Same verification as
step 11 (the deploy's last step checks prod's three services), against
prod's hostname.

---

## First ingest run in dev

Dev's schedule stays `rate(3 days)`, so start the first run by hand (the
settings set must already be active in the database):

```
aws lambda invoke --function-name <ingest_function_name output> \
  --invocation-type Event /dev/null
```

Check it:
- Logs: CloudWatch log group `/aws/lambda/tl-dev-ingest` (one line per source,
  then the run summary). An error there ends the invocation as a failure.
- The Lambda `Errors` metric for the function, and the `tl-dev-ingest-errors`
  alarm: it goes to ALARM and emails the alerts topic after a failed run. The
  invocation is never retried.
- The database: `select count(*) from jobs;` is above zero.

Confirm the alert email arrives (once per environment, after apply; the
alerts topic's email subscription must already be confirmed):

```
aws cloudwatch set-alarm-state --alarm-name tl-dev-ingest-errors \
  --state-value ALARM --state-reason "runbook: test alert email"
```

An email for the alarm arrives within a few minutes (in prod use `tl-prod-ingest-errors`). The alarm
returns to OK at its next evaluation. No email means the topic cannot be
published to: stop and check the topic policy and that the topic has no KMS key.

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

## Later changes

### v0-38: register the sign-out return pages (dev, then prod)

Every path that ends a session on the website (a ban, an account deletion, a refused session) now also goes through
Cognito's `/logout`, which only returns to an address registered on the app client, matched exactly. The change adds
each locale's `/<locale>/account-suspended`, `/<locale>/account-deleted` and `/<locale>/sign-in` to `logout_urls`.

1. **Apply Terraform first, then deploy the web.** The web passes the exact `logout_uri`; until it is registered,
   Cognito shows an error page instead of returning.
2. Apply with `tf-apply.sh`, `dev` first, then `prod`. The plan must show **one** in-place update of
   `aws_cognito_user_pool_client.web` (`~`), with the 9 added logout URLs (`logout_urls` goes from 1 to 10) and
   nothing else. A replacement (`-/+`) or any other resource means stop. The client id does not change.
3. Deploy the web.
4. Check on dev, then prod:
   1. Ban a test user while signed in as them: the suspended page shows. "Continue with Google" goes to Google, not
      straight back in.
   2. Delete a test account: the account-deleted page shows, and the next sign-in goes to Google.
   3. An expired session lands on sign-in, and after sign-in returns to the page.

### v0-39: dev gate (browser password, no-index) and the dev ingest switch

Dev's website now asks for a password; prod is unchanged. Only the website's CloudFront distribution is gated: the API
and MCP hosts are not, and keep using their own bearer tokens. `/robots.txt` answers `Disallow: /` without the password,
and every website response carries `X-Robots-Tag: noindex, nofollow`.

1. Apply `dev` only, with `tf-apply.sh`. The plan must show the generated password created (`random_password.site_basic_auth`,
   new), one in-place update of `aws_cloudfront_function.trailing_slash` and one in-place update of the response-headers
   policy, and nothing replaced. Prod's plan must show no change from this work.
2. Read the credential. Username: `terraform -chdir=infra/envs/dev output -raw site_basic_auth_username` (it is `techlatam`).
   Password: `terraform -chdir=infra/envs/dev output -raw site_basic_auth_password`. The browser asks once; it re-sends the
   credential on every page of the same origin, so Google sign-in, the MCP consent page and sign-out work after that.
3. **Give the dev deploy the credential**, or its final check fails with "site answered 401": set the repository **secret**
   `DEV_SITE_BASIC_AUTH` to `techlatam:<password>` (the two outputs above, joined by a colon; no quote or backslash).
   `scripts/deploy/check-services.sh` sends it to the website only and never prints it. Prod's website has no gate: leave `PROD_SITE_BASIC_AUTH` unset.
4. Rotate (maintainer only): `terraform apply -replace=random_password.site_basic_auth` in `infra/envs/dev`; the function is
   updated in place with the new hash. Update `DEV_SITE_BASIC_AUTH` too.
5. Pause dev's daily ingest once prod's runs: set `ingest_schedule_enabled = false` in the private `dev.tfvars` and apply `dev`.
   Remove the line (the default is `true`) to resume. This is a manual lever, not the spend kill switch.

---

### v0-42: the monthly AI run (airank function, AI secrets by parameter)

Adds the `airank` Lambda function (the api artifact in ranking mode, 150 s timeout, reserved concurrency 2) and lets the
API start it. Both functions read two secrets **by parameter**, as they read the database address: the environment holds
only the parameter's ARN (`AI_SUBJECT_KEY_SECRET_PARAMETER`, `AI_PROVIDER_API_KEY_PARAMETER`), never a value, and Terraform
never creates or reads either parameter. Dev may read the OpenRouter key; prod may not until v1-01 is merged (spec C-007:
`ai_provider_key_enabled` is `true` in dev and `false` in prod, and prod's `AI_PROVIDER_API_KEY_PARAMETER` is empty).

1. **Store the subject-key secret, dev and prod, before applying.** It is a new SecureString per environment, made on the
   spot so no one sees it:

   ```
   aws ssm put-parameter --name /techlatam/<env>/ai_subject_key_secret --type SecureString \
     --value "$(openssl rand -hex 32)"
   ```

   `/techlatam/dev/openrouter_api_key` already exists (step 3). Prod's stays unread.
2. Apply `dev`, then `prod`, with `tf-apply.sh`. The plan in each root must show only: `aws_lambda_function.airank`, its
   log group, its IAM role and policy, the api role's new `aws_iam_role_policy.api_invoke_airank` (one action,
   `lambda:InvokeFunction`, on the airank ARN, no wildcard), an in-place update of the api role's policy (the parameters
   it may read) and of `aws_lambda_function.api` (new `AIRANK_FUNCTION_NAME`, `AI_SUBJECT_KEY_SECRET_PARAMETER`,
   `AI_PROVIDER_API_KEY_PARAMETER`), and the deploy role's policy (`ShipFunctionCode` gains the airank ARN). Anything
   replaced (`-/+`) or any other resource means stop. **Prod's plan must show no read of `openrouter_api_key` anywhere and
   an empty `AI_PROVIDER_API_KEY_PARAMETER`.**
3. The new function starts from the inert placeholder, like `api` and `mcp`. The deploy workflows ship the real code to it
   with the api's zip (step "Deploy airank function code"; the name is the api function's name with `-airank` in place of
   `-api`), so no new repository variable is needed. Until a deploy has run, a started run never finishes and the poll
   reports it failed after 120 s, which does not count against the user.
4. **Rotating the subject-key secret resets this month's per-person AI counts**: the monthly allowance is counted by an
   HMAC of the Google account id under that secret, so a new value makes every person look new. To rotate, put the new
   value with `--overwrite`, then redeploy or wait for the functions to restart, and expect everyone to be able to run
   once more that month. Rotate only on suspicion of a leak. It does not touch the global budget, which is counted from
   the ledger's cost column.

   **Keep the previous value.** When the AI subject-key secret is rotated, keep the previous value read-only (for example
   a `/techlatam/<env>/ai_subject_key_secret_previous_<fingerprint>` SecureString that no function's role can read) for
   3 years: consent receipts hashed with it are matched by their `key_fingerprint` (the first 16 hex characters of
   HMAC-SHA256 of the text `techlatam-subject-key-id` under the secret; `internal/subjectkey.Fingerprint`). Receipts
   are purged 3 years after they are kept, so after that the old value can go.
5. **Maintainer steps before prod gets an AI key** (not part of this change, and not done by any code):
   1. In the OpenRouter account, turn on the **zero-data-retention guardrail** (account level), so a request can never
      be routed to an endpoint that keeps data even if a request forgot `provider.zdr`.
   2. Check that **provider-side logging is off** for the account (no prompt or completion logging in OpenRouter's
      settings).
   3. Check the account's hard credit cap is US$5/month (it is the second stop behind the app's US$3).
   4. Only then, after v1-01's abuse controls are merged, set `ai_provider_key_enabled = true` for prod and apply.
6. Check on dev after the deploy: start one AI run with a test account and see the run end `done`; in CloudWatch
   the `<prefix>-airank` log group shows the invocation and no CV text or contact details.
7. **Changing the AI model or its hosts is a settings change plus a policy edit.** The consent card reads the processor
   and hosts from settings, but the privacy policy (`web/content/legal/privacy.{en,es,pt}.md`) names them in prose.
   When `ai.model`, its maker or its allowed hosts change, edit the policy in the same release and raise the model's
   consent text version, so every user consents again (spec FR-002).

### admin-totp (1.4.0): the admin second factor (sealing key by parameter)

Every `/v1/admin/*` call now needs an enrolled TOTP factor and a session that presented a current code. Each admin's TOTP
secret is stored only encrypted (AES-256-GCM); the key is one SecureString per environment that the API reads **by
parameter**, like the AI secrets: the environment holds only its ARN (`ADMIN_TOTP_KEY_PARAMETER`), never a value, and
Terraform never creates or reads the parameter. **The API refuses to start without it**, so store it before applying.

1. **Store the key, dev first, then prod, before applying.** The base64 of 32 random bytes, made on the spot so no one sees it:

   ```
   aws ssm put-parameter --name /techlatam/<env>/admin_totp_key --type SecureString \
     --value "$(openssl rand -base64 32)"
   ```

2. Apply `dev`, then `prod`, with `tf-apply.sh`. The plan in each root must show only an in-place update of the api role's
   policy (and of the airank role's, which reads the same parameter list) with the new parameter, and of
   `aws_lambda_function.api` (and airank: new `ADMIN_TOTP_KEY_PARAMETER`). Anything replaced (`-/+`) or any other
   resource means stop.
3. After the deploy, each admin signs in, sees the enrolment card, scans the QR code and confirms with a code. Before that
   every admin page answers "set up your authenticator app". Test it on dev first (enrol, verify, sign in again and be
   asked for a code, reset) with the HTTP status of each request, before prod.
4. **A lost phone: the maintainer resets the factor** with `admin reset-totp <email>` (the admin CLI, against that
   environment's database). It deletes the factor and every verified session of that admin and writes `admin_audit` with
   the operator as actor; the admin enrols again at their next visit. Nothing else resets a factor: no email, recovery
   code or web route. Until the admin enrols again, **whoever holds their Google session can enrol first**, so the Google
   account's 2-Step Verification stays required.
5. **Rotating the key makes every enrolled admin enrol again** (their sealed secrets no longer open): put the new value
   with `--overwrite`, restart the functions, then run `admin reset-totp <email>` for each admin. Rotate only on suspicion
   of a leak.

### v1-65: switch on tracing and prod SLO alarms (US$0, capped)

Tracing is capped in code at 40,000 trace roots a month per environment (`trace_monthly_cap`, counted in each
environment's database by the migration `trace_budget`), Lambda stays in `PassThrough`, there are no dashboards, and dev
has no alarms (`infra/COSTS.md`). Migrations run first, as in any release.

1. **Check Transaction Search is off:** `aws xray get-trace-segment-destination` must answer `Destination: XRay`. If it
   says `CloudWatchLogs`, stop: that path is billed.
2. **Apply dev with `tracing_enabled = true`** (leave `trace_monthly_cap` at its default 40000), with `tf-apply.sh`. The
   plan may change only the api, mcp and ingest functions' environment (`TRACING_ENABLED`, `TRACE_MONTHLY_CAP`) and
   the three roles' policies (X-Ray write statement). Any replacement (`-/+`) or other resource means stop.
3. **Dev test, with the HTTP status of each request and screenshots of the X-Ray console:** make one MCP call and run
   one ingest. Both appear in X-Ray as one trace each. Every annotation key is one of method, route, status, tool,
   source, outcome, query. There are no `AWS::Lambda` segments (Lambda records nothing itself). A request carrying a
   forged `X-Amzn-Trace-Id: Root=...;Sampled=1` header does **not** create a trace with that Root.
4. **If no trace arrives at all,** check two things before suspecting the code, because neither is verified yet:
   whether a function in `PassThrough` mode still gets `AWS_XRAY_DAEMON_ADDRESS` and can send its own segments to the
   daemon, and whether the account's Free plan includes X-Ray.
5. **Prod:** apply with `tracing_enabled = true`, then, with the maintainer's OK, `slo_alarms_enabled = true` (prod only:
   the dev root refuses it). Prove each of the three prod alarms once with
   `aws cloudwatch set-alarm-state --alarm-name <name> --state-value ALARM --state-reason "proof"` (run by the
   maintainer); the state returns on the alarm's next evaluation.
6. **Evidence** is the HTTP status of each request and screenshots, per the dev-before-prod rule. A trace count near the
   cap shows in `SELECT roots FROM trace_budget` for the current month.

### v1-77: dev's own Neon project (US$0)

Dev moves to a free Neon project of its own, so dev testing can never use prod's monthly network transfer or compute
allowance again (the free allowance is per project). Prod's project, its branch `production`, its parameters and its
Terraform are not touched. Nothing is copied: dev starts from an empty database. Run these in this order.

1. **Create the project** in the Neon console, on the Free plan: name `techlatam-dev`, **Postgres 18** (the version prod
   runs, `infra/README.md`), region **AWS us-east-2** (prod's). The console gives it a root branch `production` and a
   child branch `development`. In Branches, **delete `development`** (it would hold storage and compute of the same
   allowance and nothing uses it), then **rename `production` to `dev`**: dev's Terraform refuses the name
   `production`, which is prod's alone. (A project made with Neon's API or CLI names its root branch `main`; that name
   is accepted too, with `neon_branch_name = "main"` in the dev tfvars.) Note three values from the console for the
   dev tfvars: the project id, the `dev` branch id and the id of that branch's read-write compute endpoint.
   Optional, recommended: create a Neon API key scoped to this project only, so a dev apply can never reach prod's
   project.
2. **Parameters.** Do steps 2 to 5 back to back: from here until the deploy, a cold start of a dev function reaches the new, empty database before its migrations and answers errors. Only these change, all in dev and all SecureString; every other parameter (`admin_totp_key`,
   `ai_subject_key_secret`, `openrouter_api_key`, the Google client, the settings token, the site password) keeps its
   value:
   - `/techlatam/dev/database_url`: the new `dev` branch's **pooled** connection string (its host has `-pooler`).
   - `/techlatam/dev/database_url_direct`: the same string with `-pooler` removed from the host (migrations only).
   - `/techlatam/dev/neon_api_key`: only if you made the project-scoped key in step 1; the current key reaches every
     project of the account, so it keeps working if you do not.

   Each one with a leading space, so the value stays out of the shell history (`setopt HIST_IGNORE_SPACE` in zsh,
   `export HISTCONTROL=ignorespace` in bash):

```
 aws ssm put-parameter --overwrite --type SecureString --name /techlatam/dev/database_url --value '<pooled connection string>'
 aws ssm put-parameter --overwrite --type SecureString --name /techlatam/dev/database_url_direct --value '<direct connection string>'
```

3. **Dev tfvars:** set `neon_project_id`, `neon_branch_id` and `neon_endpoint_id` to the three values of step 1
   (add `neon_branch_name = "main"` only for a project made by API or CLI).
4. **Forget the old Neon resources in dev's state, then apply dev.** Dev's state still holds the old project, the old
   `dev` branch and its endpoint, all in prod's project. With a new project id, Terraform would **replace that branch
   and its endpoint inside prod's project**. Forgetting them changes nothing in Neon; the import blocks then adopt the
   new ones. In `infra/envs/dev`, initialised with dev's backend exactly as `tf-apply.sh` does it:

```
terraform state rm module.data.neon_endpoint.this module.data.neon_branch.this module.data.neon_project.this
```

   Then `tf-apply.sh dev`. **The plan must read `3 to import, 0 to add, 0 to change, 0 to destroy`**: the three
   `module.data.neon_*` resources imported, nothing else. An in-place update (`~`) of an imported Neon resource
   (a project setting the console chose differently, or a branch rename when `neon_branch_name` does not match the branch's name in the console) may appear: read it and apply only if it changes nothing you
   rely on. Any add, replacement (`-/+`) or destroy, or any resource outside `module.data`, means stop: the state step
   was missed or an id is wrong. No Lambda setting changes: the functions name the parameters, not their values.
   Then `tf-apply.sh prod` up to the plan only: it must read **No changes**. Do not apply it.
5. **Deploy dev.** The deploy runs the migrations first, from zero, on the new database, then ships the code; every
   function starts again and reads the new address. The country and coverage figures it builds are empty until the
   ingest of step 7 (the next deploy rebuilds them).
6. **Refresh the settings with the CLI** (the "Refresh configuration" button needs an admin, and the new database has
   none until the settings name them): the fallback CLI in "Restore the database" → Prerequisites, item 4, with `ENV=dev`. Success is
   exit 0 and `activated: ...`. This brings the admins, the sources and the limits.
7. **Ingest:** start one run by hand ("First ingest run in dev" above). `select count(*) from jobs;` is above zero.
8. **Dev test**, with the HTTP status of each request and screenshots (test in dev before prod): sign up with a new
   account (empty profile) and upload a CV; sign in as an admin, **enrol the second factor again** (the sealed secrets
   lived in the old database; the key parameter is unchanged) and open the admin pages; list jobs; make one MCP call
   (connectors and personal access tokens must be authorised again); and a cold start (the first call after the
   deploy). Then check in the Neon console that the network transfer of dev's project moves and prod's does not.

**What does not come over, and how it comes back:** users, profiles, saved jobs, consents and consent receipts, tokens
and OAuth grants, AI usage and the trace budget, admin audit, settings sets, and jobs all start empty. The settings
refresh (step 6) brings back the admins and every setting; the ingest (step 7) brings jobs; each tester and admin signs
in again (sign-in creates the account row), each admin enrols the second factor again, and connectors are authorised
again. Nothing else is needed: dev holds only test data.

9. **Later, only after step 8 passed: delete the old `dev` branch from prod's project.** It is a schema-only child of
   `production` that nothing reads any more. With prod's Neon key (not dev's), in the Neon console of prod's project
   (Branches → `dev` → Delete) or:

```
neon branches delete dev --project-id <prod neon_project_id>
```

   Prod's Terraform never held that branch, so prod's plan stays **No changes** afterwards. Never delete
   `production`.

## Restore the database (dev and prod)

Use this when data on `dev` or `prod` is lost or corrupted and a good point in time `T` is still inside Neon's history.
The procedure uses the `neon` CLI and the three `admin` commands `restore-check`, `restore-replay` and `record-restore`. Every step costs
US$0. **Prod restores are untested:** only a dev restore is planned (maintainer, 2026-12-25), so treat every prod step
as unverified and have the dev run's notes beside you.

### When to use it, and the limits

- **The window is 6 hours on the Free plan,** and it is capped at 1 GB of changes for the whole project, so it can be
  shorter. A `T` outside it cannot be restored. Neon's documentation pages are "Plans", "Branch restore", "Branches" (CLI) and
  "Branch expiration"; their addresses are in the `docs/DECISIONS.md` entry of 2026-12-25.
- **The project allows 10 branches** and **100 CU-hours a month**. The procedure creates at most two extra branches
  (the throwaway and Neon's backup) and deletes both within 6 hours.
- **Never upgrade the Neon plan for a restore.** The Free plan never bills; the other plans do, and a longer history
  is not worth a bill. If a limit is reached, Neon suspends instead of charging.
- **A restore loses every write after `T`:** sign-ups, profile and saved-job changes, account deletions, consent
  withdrawals, bans and admin resets, token revocations and OAuth refresh rotations, AI usage, admin audit and consent
  receipt rows, source runs and jobs collected, and any settings set activated after `T`. The check counts them (step 5)
  and step 9 re-applies what can be re-applied. Nobody is notified (maintainer, 2026-12-25); the privacy policy is
  unchanged.
- **The restore is in place:** the env branch keeps its id, name, compute and connection address, so no stored
  parameter and no Terraform value changes. Neon keeps the state before the restore as the backup branch
  `<env-branch>_old_<ts>`, which is the way back (step 14).
- **The environments' projects and branches (v1-77):** each environment has a Neon project of its own, so `PROJECT`
  below is that environment's `neon_project_id` and the limits above are each project's own. `dev` is the branch
  `dev`, the root of dev's project; `prod` is the branch `production`, the root of prod's. Until the old `dev` branch
  is deleted from prod's project ("v1-77", step 9), `production` still has it as a child. A branch with children
  cannot get an expiry or be deleted while the children exist, so a prod restore before then may leave a backup
  branch that step 13 cannot delete. That case is untested.

### Prerequisites

1. **The `neon` CLI** and `jq`, plus the AWS CLI with the maintainer's profile (the check reads the database address by
   parameter name, so it needs the same access as the deploy's migration step).
2. **A project-scoped Neon API key,** created in the Neon console for this one project and used only for a restore.
   Set it in the shell only, never in a file, and keep it out of the shell history (the leading space matters):

```
# bash
export HISTCONTROL=ignorespace
# zsh
setopt HIST_IGNORE_SPACE
 export NEON_API_KEY=<the project-scoped key>
```

   Terraform's own key (`/techlatam/<env>/neon_api_key`) is a different one: run `terraform` in another shell.
3. **The values of this environment, as placeholders you fill from your own notes** (the project id and the branch name
   are the `neon_project_id` and `neon_branch_name` you pass to Terraform for this environment; the role and database
   names are in the Neon console):

```
ENV=<dev or prod>
BRANCH=<dev or production>
PROJECT=<neon_project_id>
NEON_ROLE=<role name>
NEON_DATABASE=<database name>
```

   Every command below needs `--project-id "$PROJECT"`. No command prints an address or a key: do not add `echo`, `cat`
   or `printf` on a variable that holds one.
4. **How you will refresh the settings** (steps 2, 8 and 12 set the pause and lift it by activating a settings set, so
   this must work before you start). Two ways; a refresh is audited either way.
   - **Primary: the admin Overview's "Refresh configuration" button** (`POST /v1/admin/settings/refresh`). Sign in to
     the environment's website as an admin with the second factor verified, press the button and confirm. It needs no
     shell secrets: the repository, ref and token come from the function's own configuration. Success reads "Settings
     activated: <sha7>, N files" or "Already active: ...". A refresh within 60 seconds of the previous one (by anyone,
     the CLI included) is refused with "A refresh ran less than a minute ago. Try again in a minute". If there is no
     answer, the copy says the refresh may have gone through: check the Overview pause state, or press again ("Already
     active" confirms it). Facts to rely on:
     - The route stays open while the service is paused: `"POST /v1/admin/settings/refresh"` is in `pauseAllowlist`
       (`internal/httpapi/killswitch.go`), because refreshing is how the manual pause is cleared.
     - **Success** is HTTP 200 with `outcome` `activated` or `unchanged` (`SettingsRefreshResult`, `api/openapi.yaml`).
       Anything else (401, 403, 422, 429, 500) means the pause is **not** applied: do not go on. After the 200, the
       admin Overview must show the service as paused ("Paused by configuration") within 60 seconds when you are setting the
       pause, and not paused when you are lifting it.
     - After a restore the admin signs in against the **restored data**, so their second factor is the one from `T`.
       If it was reset after `T` (the check's "admin audit rows" count and a `second_factor.reset` row in the backup
       branch show it), that admin cannot pass the second factor: use the CLI.
   - **Fallback: the CLI,** `go run ./cmd/admin refresh-config`, from a shell with these set (placeholders: the three
     `SETTINGS_` values are the ones the api function gets, `var.settings_repo`, `var.settings_ref` and
     `var.settings_token_parameter_name` in `infra/modules/api/functions.tf`, taken from your tfvars; the token itself
     is read from the parameter, never set here). `DATABASE_URL` must be unset, because the command refuses to run with
     both a database address and a parameter name:

```
unset DATABASE_URL
export DATABASE_URL_PARAMETER=/techlatam/$ENV/database_url_direct
export SETTINGS_REPO=<settings_repo from your tfvars>
export SETTINGS_REF=<settings_ref from your tfvars>
export SETTINGS_TOKEN_PARAM=<settings_token_parameter_name from your tfvars>
```

     **Success** is exit 0 and a first output word of `activated` or `unchanged` (`activated: github:<commit>, N files
     ...`). Exit 2 (the set is invalid) or 3 (the repository could not be read) or 1 means the pause is **not**
     applied: do not go on. The CLI is not held back by the 60 second cooldown, but its run counts toward it: the
     button is refused for a minute after a CLI run.

### The procedure

1. **Pick `T` and write down the times.** `T` is in UTC, inside the window, and before the damage. Record it with the
   time the freeze starts, because the changes made between `T` and the freeze are lost too:

```
T=<restore point, for example 2026-01-01T12:00:00Z>
TS=$(date -u +%Y%m%dT%H%M%SZ)
```

   The two branches must go within 6 hours, so compute an expiry 5 hours ahead. On macOS:

```
EXP=$(date -u -v+5H +%Y-%m-%dT%H:%M:%SZ)
```

   With GNU `date` use `date -u -d '+5 hours' +%Y-%m-%dT%H:%M:%SZ` instead.
2. **Freeze writes and deploys.**
   - **Pause the service.** The manual pause is the `paused` flag of the global settings (ARCHITECTURE §16, "Service
     pause"). Set it to `true` in the private data repository's global settings and activate that set with the settings
     refresh of Prerequisites 4, and wait for its success state before going on. The pause is part of the database, so the restore undoes it: step 8 applies
     it again as its first action, and it takes effect within 60 seconds (the functions re-read the active set that
     often: `internal/settings/authsource.go`). A cost-ceiling pause is a row in `cost_ceiling_trips`, which a restore also undoes.
   - **Disable the two schedules by hand** (the airank function has no schedule: the API starts it, and the pause
     refuses new runs). Terraform sets both rules to `ENABLED`, so this is drift that step 12 reverses:

```
for p in ingest sitestats; do
  aws events list-rules --name-prefix "tl-$ENV-$p-" --query 'Rules[].Name' --output text | tr '\t' '\n' | xargs -n1 aws events disable-rule --name
done
```

   - **Hold merges to `main`** and push no release tag: every merge deploys `dev` and runs `goose up` on
     `database_url_direct`, and a release tag deploys `prod`. Wait for any run of the ingest or airank function to end.
3. **Check there is room for two more branches.** The count must be 8 or fewer (a rollback in step 14 needs one more,
   so delete anything old first):

```
neon branches list --project-id "$PROJECT" --output json | jq length
```

4. **Create the throwaway branch at `T`** with an expiry, and take its direct address into a variable without printing
   it. The address must be the **direct** one, never the pooler (`-pooler` in the host): the check refuses a pooled
   address, because the pooler drops the setting that makes a connection read-only.

```
CREATED=$(neon branches create --project-id "$PROJECT" --name "restore-check-$TS" --parent "$BRANCH@$T" --expires-at "$EXP" --output json)
TMP_ID=$(jq -r '.branch.id' <<<"$CREATED")
unset CREATED
export RESTORE_RESTORED_DATABASE_URL=$(neon connection-string "$TMP_ID" --project-id "$PROJECT" --role-name "$NEON_ROLE" --database-name "$NEON_DATABASE")
```

   Two things the Neon pages do not settle, so they are confirmed by the dev run: whether branching from a timestamp
   is available on the Free plan, and the exact `--parent` form for a branch that is not the default. If
   `--expires-at` is refused (the setting is Early Access and its Free availability is not stated), create the branch
   without it: the timed deletion in step 13 is the guarantee, not the expiry.
5. **Check the throwaway against the live database.** The live address is read by its parameter name, never printed:

```
export RESTORE_CURRENT_DATABASE_URL_PARAMETER=/techlatam/$ENV/database_url_direct
go run ./cmd/admin restore-check --since "$T"
```

   The output has the schema version of each side, one line per table with both row counts, the newest value of each
   timestamp or date column in UTC, and the block "changes after T (re-apply before resuming)". It never prints an
   address, an id or a row value. **The counts in that block are read from the live branch here** (before the
   promotion); step 9 reads them again from the backup branch (after it). The exit code is the verdict:

   | Exit | Meaning | Next step |
   |---|---|---|
   | 0 | Same schema version and tables. Fewer rows and older timestamps on the restored side are expected. | Go on if the restored side looks right. |
   | 3 | Schema versions differ (both are named). | If the restored one is older than the code, promote anyway and migrate it in step 8, then run the check again. If it is newer, stop: pick another `T`. |
   | 4 | A table exists on one side only (it is named). | The restored side lacks a migration's table: same as 3. Anything else: stop and look at the migration history. |
   | 1 | A database could not be read. The message names the variable and, when the server gave one, an SQLSTATE code. | Check the variable, the parameter name and the key. |
   | 64 | Usage: both or neither address source, an invalid `--since`, or a pooled address. | Fix the variables. |

   **To discard:** delete the throwaway (`neon branches delete "$TMP_ID" --project-id "$PROJECT"`), then do steps 12 and
   13 and stop. Nothing changed on the live database.
6. **Take the address of the env branch** (it does not change when the branch is restored) for the re-apply steps,
   again without printing it. The address of the backup branch is taken in step 8, after the promotion:

```
NEW_URL=$(neon connection-string "$BRANCH" --project-id "$PROJECT" --role-name "$NEON_ROLE" --database-name "$NEON_DATABASE")
```

7. **Decide.** Read the counts. If the changes after `T` are more than step 9 can re-apply, discard (step 5).
8. **Promote: restore the env branch in place to `T`.** Neon keeps the old state as `<env-branch>_old_<ts>` and the
   branch keeps its address:

```
neon branches restore "$BRANCH" "^self@$T" --project-id "$PROJECT" --preserve-under-name "${BRANCH}_old_$TS" --output json
neon branches set-expiration "${BRANCH}_old_$TS" --project-id "$PROJECT" --expires-at "$EXP"
OLD_URL=$(neon connection-string "${BRANCH}_old_$TS" --project-id "$PROJECT" --role-name "$NEON_ROLE" --database-name "$NEON_DATABASE")
```

   If the backup branch has no compute endpoint, `neon connection-string` fails: add one with
   `neon branches add-compute "${BRANCH}_old_$TS" --project-id "$PROJECT"` (unverified here; the dev run confirms it).
   If the expiry is refused, step 13 is the guarantee.

   **Then give the api and mcp functions a cold start** (a deploy, or any configuration update of the two functions): each keeps the job list in memory and compares only a change mark with the database, so after a restore a warm function could keep a list the restored data no longer matches (v1-76).

   **Now, before anything else, put the pause back.** The restore brought back the settings set that was active at `T`,
   which is unpaused, so until the next command runs the service answers on restored data: withdrawn consents count
   again, revoked tokens work again and bans are undone.
   - **If the restored schema is older than the code** (exit 3 or 4 in step 5), migrate the restored branch first, the
     way the deploy does, with the direct address, because the next command writes to it:

```
go tool goose -dir internal/store/migrations postgres "$NEW_URL" up
```

   - **Re-activate the settings with the pause on:** do the settings refresh of Prerequisites 4 (the Overview's
     "Refresh configuration" button, or the CLI if the admin's second factor was reset after `T`). It re-reads the data repository, where
     `paused: true` is still set from step 2, and activates it (`internal/settings/refresh.go`). **Do not go on until
     it reports success** (HTTP 200 with `activated` or `unchanged`, or exit 0 with that word) **and the admin Overview
     shows the service paused.** The pause takes effect within 60 seconds, as the functions re-read the active set
     that often (`internal/settings/authsource.go`).

   Then run the check again with the backup branch as the current side, **always, not only after a migration**, so the
   counts you act on come from the backup branch and the schema versions are compared once more:

```
export RESTORE_CURRENT_DATABASE_URL=$OLD_URL
export RESTORE_RESTORED_DATABASE_URL=$NEW_URL
unset RESTORE_CURRENT_DATABASE_URL_PARAMETER
go run ./cmd/admin restore-check --since "$T"
```

   It must exit 0 now. (`T` in `$T`-based commands below is the same value.)
9. **Re-apply what the restore undid** (before the service resumes; maintainer, 2026-12-25: counts, never ids). The
   command `restore-replay` reads the backup branch (`OLD_URL`) and the promoted branch (`NEW_URL`), refuses unless its
   guards prove they are the right pair at the right `T`, prints one count per kind, and with `--apply` re-applies the
   changes in one transaction on the promoted branch. It never prints an address, an id, an email, a hash or a row
   value, and it makes no call to the identity provider (that is not restored). It costs US$0.
   - **Check the two addresses are not swapped, without printing them.** The command refuses swapped addresses (exit 8),
     but it cannot see a swap when the backup's last write and the promoted branch's first write are under 2 minutes
     apart, as happens when steps 2 to 8 took under 2 minutes. Compare each variable with a fresh address of the right
     branch; both must print `0`:

```
[ "$OLD_URL" = "$(neon connection-string "${BRANCH}_old_$TS" --project-id "$PROJECT" --role-name "$NEON_ROLE" --database-name "$NEON_DATABASE")" ]
OLD_CHECK=$?
[ "$NEW_URL" = "$(neon connection-string "$BRANCH" --project-id "$PROJECT" --role-name "$NEON_ROLE" --database-name "$NEON_DATABASE")" ]
NEW_CHECK=$?
echo "backup address: $OLD_CHECK, promoted address: $NEW_CHECK"
```

   - **Dry run.** The same two variables as step 8's check, and the same `T`. It writes nothing to either database:

```
export RESTORE_CURRENT_DATABASE_URL=$OLD_URL
export RESTORE_RESTORED_DATABASE_URL=$NEW_URL
unset RESTORE_CURRENT_DATABASE_URL_PARAMETER
go run ./cmd/admin restore-replay --since "$T"
```

     The output is one line per kind with its count (deletions, resets, account rows, consents, AI usage, admin audit,
     consent receipts, tombstones, withdrawal effects, bans, pauses, token revocations, OAuth rotations, overrides,
     second factors, AI grant revocations) and a last line `to apply: ... --expect <kind=count,...>`. Read the counts as
     you did in step 7; a count you cannot explain is a reason to stop.
   - **Apply.** The promoted branch's active settings must still be paused (step 8). Pass the string printed after
     `--expect`, exactly; the command recomputes the counts inside its transaction and refuses when they differ.
     While it runs it holds the account-creation lock, so a sign-up waits for it:

```
go run ./cmd/admin restore-replay --since "$T" --apply --expect "<the kind=count,... string the dry run printed>"
```

     Exit 0 and the word `applied` mean every change was written, or none was. Run the dry run once more and confirm
     it says `already applied` and **every count is 0**; if one is not, stop and do not apply again.
   - **Exit codes.** Every refusal writes nothing. Only the rows that say "restore again" need a new restore: the
     others are fixed where they stand and the dry run is run again.

     | Exit | Meaning | Next step |
     |---|---|---|
     | 0 | A dry run, an apply that finished, or `already applied` for this `T`. | Go on to the check below, then step 10. |
     | 1 | A database could not be read (the message names the variable and an SQLSTATE), or the apply failed and was rolled back (it names the step and the SQLSTATE only). | A read: check the variable and the key, and run again. A failed apply wrote nothing. **SQLSTATE 23505:** a minimal account row of the replay collides on email or sign-in subject with an account that signed up after the promotion, so the whole apply rolled back; the way out is to restore again as in "Restoring again" (a different preserve name, `${BRANCH}_redo_$TS`; `OLD_URL` stays on the first backup `${BRANCH}_old_$TS`, never take it again from the new branch, never delete the first backup), and redo step 9 sooner after the promotion. Any other SQLSTATE: report it; use the fallback below only if it is not understood. |
     | 3 | A schema version is not the newest this command knows (the message names the side). | Restored side behind: migrate it as step 8 says, then run the dry run again. Current side: the checkout is older or newer than the deployed code: check out the deployed version. |
     | 5 | The audit or AI usage records written before `T` differ between the two databases or there are none (wrong pair or wrong `T`), or `T` is later than the restore point (accounts or consent records dated before `T` are on the backup branch only). | Use the `T` of step 8 exactly, and check the two addresses (above). |
     | 6 | The current database holds no audit record after `T`: it is not the backup branch. | `OLD_URL` must be the `_old_` branch of step 8: take it again. |
     | 7 | Records after `T` exist on both databases: `T` is earlier than the restore point. | Use the `T` of step 8 exactly. |
     | 8 | The restored database holds audit rows older than the backup's newest: the two addresses are swapped. | Swap `OLD_URL` and `NEW_URL`. |
     | 9 | A replay for another `T` was already applied to the promoted database. | Nothing more can be replayed onto it: restore again as in "Restoring again" (a different preserve name, `${BRANCH}_redo_$TS`; `OLD_URL` stays on the first backup `${BRANCH}_old_$TS`, never take it again from the new branch, never delete the first backup) with the right `T`. |
     | 10 | Apply only: the promoted database's active settings are not paused. | Do the pause refresh of step 8, wait for its success state, run the dry run again. |
     | 11 | Apply only: the `--expect` counts are not the plan's. | Run the dry run again and use its new string. |
     | 64 | Usage: a flag, `--since` not RFC 3339, `--apply` without `--expect` or the reverse, both or neither address source, or a pooled address. | Fix the command or the variables (direct addresses only). |

   - **Restoring again** (only the rows above that say so need it). Restore the env branch to `T` once more with a
     **different** preserve name, so the first backup, which alone holds the writes after `T`, is kept. First delete the
     throwaway branch, which is not needed after step 5: a second backup beside it can reach the project's limit of 10
     branches. Step 13's delete of it then fails, which is fine:

```
neon branches delete "$TMP_ID" --project-id "$PROJECT"
neon branches restore "$BRANCH" "^self@$T" --project-id "$PROJECT" --preserve-under-name "${BRANCH}_redo_$TS" --output json
neon branches set-expiration "${BRANCH}_redo_$TS" --project-id "$PROJECT" --expires-at "$EXP"
```

     **Keep `OLD_URL` on the first backup `${BRANCH}_old_$TS`.** Never take it again from the new branch or from
     `${BRANCH}_redo_$TS`: the env branch has no writes after `T` any more, so such a backup would pass every guard and
     replay almost nothing, and nothing would report it. Never delete the first backup until step 13. Then do step 8's
     pause refresh and its check again (the migration first if the restored schema is older), and redo step 9. The
     extra branch is deleted in step 13, within 6 hours of its own creation. **Unverified, the dev run confirms it:**
     that `^self@$T` on a branch that was already restored once gives the state at `T`.
   - **Two things the command does that you must know.**
     - **OAuth clients.** The backup's hashes win, so an OAuth client that rotated its tokens on the promoted branch
       after the promotion has to connect again. Rotations cannot be redone without the raw token.
     - **Minimal account rows.** For accounts created after `T` that were banned and for admins named by audit rows, the
       command inserts a minimal row (no profile). If that row collides on email or sign-in subject with an account
       that signed up after the promotion, the apply fails as a whole (exit 1, SQLSTATE 23505, above).
   - **Not redone, and why it is safe.** The identity provider sign-out of a ban (the ban holds without it). Unbans
     and admin let-ins after `T` (the person stays banned or waitlisted, which fails safe). An owner's resume after
     `T` of their own paused account (the account stays paused; the person resumes again). Accounts created after `T`
     and everything they did, other than the minimal rows above.
   - **After the apply,** run `restore-check --since "$T"` once more with the same two addresses and compare the row
     counts of `users` and the copied tables, as before.

   **Fallback (only if the command cannot run).** These are the manual statements the command replaces. They do not
   cover what the command adds: minimal rows for banned accounts and admins created after `T`, own pauses, source and
   company overrides, second factors and AI grant revocations; if the counts of the dry run show any of those, the
   fallback leaves them undone. Use the counts of the last `restore-check`, taken from the backup branch. Ids move
   from one `psql` session to the other through a pipe and are never shown. A kind with a count of 0 needs no step. Do
   the steps in this order, because later ones rely on earlier ones. Every `psql` below stops at its first
   error (`ON_ERROR_STOP`), and the shell stops a pipeline when either side fails (`pipefail`), so a failed copy is
   seen, not silently dropped. If one fails, do not repeat it on top (the copies would collide with the rows already
   there): restore again as in "Restoring again" above (`--preserve-under-name "${BRANCH}_redo_$TS"`; `OLD_URL` stays on the first backup `${BRANCH}_old_$TS`, never take it again from the new branch, never delete the first backup), then redo step 9 from the start.

```
set -o pipefail
```

   - **Settings and the pause** were already re-applied at the start of step 8. Only one thing is left: if the month's
     cost-ceiling trip (`cost_ceiling_trips`) was written after `T`, it is gone. Look at the admin Overview, and if the
     spend is at the ceiling, keep the manual pause on.
   - **A copy function** that takes the rows of one table written after `T` from the backup branch into the promoted
     one (same schema version on both, so the column order matches). The `WHERE` keeps only rows of accounts that
     already existed at `T`, so no row names a user the promoted branch does not have:

```
copy_since() { psql "$OLD_URL" -v ON_ERROR_STOP=1 -q -c "\copy (SELECT * FROM $1 WHERE $2) TO STDOUT" | psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -c "\copy $1 FROM STDIN"; }
```

   - **AI usage, admin audit, consent receipts** (`ai_usage`, `admin_audit`, `consent_receipts`): copy the rows
     written after `T`. These are append-only records (`internal/usage/usage.go`, the audit writers, and
     `internal/account/receipts.go`, whose receipts carry a keyed hash that SQL cannot recompute, so they are copied,
     never rebuilt):

```
psql "$OLD_URL" -v ON_ERROR_STOP=1 -q -c "\copy (SELECT id, CASE WHEN user_id IN (SELECT id FROM users WHERE created_at <= '$T') THEN user_id END, purpose, model, input_tokens, output_tokens, cost_usd, created_at, subject_key, CASE WHEN ai_ranking_id IN (SELECT id FROM ai_rankings WHERE created_at <= '$T') THEN ai_ranking_id END, succeeded FROM ai_usage WHERE created_at > '$T') TO STDOUT" | psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -c "\copy ai_usage (id, user_id, purpose, model, input_tokens, output_tokens, cost_usd, created_at, subject_key, ai_ranking_id, succeeded) FROM STDIN"
copy_since admin_audit "created_at > '$T' AND (admin_user_id IS NULL OR admin_user_id IN (SELECT id FROM users WHERE created_at <= '$T'))"
copy_since consent_receipts "kept_at > '$T'"
copy_since deleted_subjects "deleted_at > '$T'"
```

     `ai_usage` is the spend ledger, so **every** row after `T` is copied, with an explicit column list. A row whose
     user is not on the promoted branch (an account created after `T`) gets `user_id` NULL, and one whose AI ranking is
     not on it (a ranking made after `T`) gets `ai_ranking_id` NULL: that is the schema's own `ON DELETE SET NULL` rule
     (`00025_ai_run.sql`), and without it the copy would fail on the foreign key at the first AI run after `T`. Rows of
     accounts deleted after `T` already have a NULL `user_id` in the backup branch. The last line of the block copies the tombstones of the accounts deleted after `T` (`internal/account/delete.go`
     `InsertDeletedSubject`), so an old sign-in token cannot re-create them. The count of the check is a lower bound:
     tombstones are purged once older than the ID-token lifetime.
   - **Accounts deleted after `T`** (`internal/account/delete.go`: `deleteRows` deletes the user and every row that
     cascades from it, then `DeleteIdentity` removes the Cognito user). The restore brings the user rows back, but their
     Cognito users are gone, so the person's next sign-in would hit `ErrAccountConflict`
     (`internal/auth/accounts.go`, `emailClash`). Delete the restored rows again, the same delete the service ran
     (`DeleteUser`, `14_account_rights.sql`): the users that existed at `T` (`created_at <= '$T'`) that the promoted branch has and the backup branch does not:

```
LC_ALL=C comm -23 <(psql "$NEW_URL" -v ON_ERROR_STOP=1 -Atc "SELECT id FROM users WHERE created_at <= '$T' ORDER BY id") <(psql "$OLD_URL" -v ON_ERROR_STOP=1 -Atc 'SELECT id FROM users ORDER BY id') | sed "s/.*/DELETE FROM users WHERE id = '&';/" | psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -o /dev/null
```

     An admin's row cannot be deleted while `admin_audit` rows name it (`ON DELETE RESTRICT`); admins are never
     deleted by the service either.
   - **Consent withdrawals** (`internal/airun/rank/consent.go` `withdraw`: inserts the `granted = false` row and runs
     `DeleteCVContents`; `internal/airun/tailor/state.go` `withdraw`: inserts it and runs `DeleteTailorings`;
     `internal/cvstats/consent.go` `Withdraw`: inserts the row only). Copy the consent rows written after `T`, then
     redo the deletes for every person with a withdrawal of that purpose after `T`, not only when it is their latest consent row:

```
copy_since consents "created_at > '$T' AND user_id IN (SELECT id FROM users WHERE created_at <= '$T')"
psql "$OLD_URL" -v ON_ERROR_STOP=1 -Atc "SELECT format('DELETE FROM cv_contents WHERE user_id = %L;', user_id) FROM consents c WHERE NOT granted AND purpose = 'ai_run' AND created_at > '$T'" | psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -o /dev/null
psql "$OLD_URL" -v ON_ERROR_STOP=1 -Atc "SELECT format('DELETE FROM tailorings WHERE user_id = %L;', user_id) FROM consents c WHERE NOT granted AND purpose = 'tailoring' AND created_at > '$T'" | psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -o /dev/null
```

   - **Admin resets.** This step runs after the consent copy above, so it also deletes consents the account gave after
     its reset (the copy brought them back, the reset removes every consent of the account). That fails safe: the
     person is asked for consent again. (`internal/account/reset.go` `Reset`: `DeleteAddedJobsForUser`, then `ResetUserData`, which also
     deletes the account's consents and tokens, then an audit row, which step "AI usage, admin audit" already
     copied). Run the same two statements for each reset account (the ids are in the backup branch's audit rows). The
     statements are read from the repository so they cannot drift from the code:

```
RDIR=$(mktemp -d)
sed -n '/name: DeleteAddedJobsForUser/,/;$/p' internal/store/queries/21_added_jobs.sql | sed '1d; s/\$1/:'"'"'uid'"'"'/' > "$RDIR/added.sql"
sed -n '/name: ResetUserData/,/;$/p' internal/store/queries/24_account_reset.sql | sed '1d; s/@id/:'"'"'uid'"'"'/g' > "$RDIR/data.sql"
psql "$OLD_URL" -v ON_ERROR_STOP=1 -Atc "SELECT target_id FROM admin_audit WHERE action = 'user.reset' AND created_at > '$T'" | while read -r uid; do psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -o /dev/null -v uid="$uid" -f "$RDIR/added.sql" -f "$RDIR/data.sql"; done
rm -r "$RDIR"
```

   - **Bans** (`internal/account/ban.go` `banInTx`: `BanUser` sets `status_before_ban`, `status = 'banned'` and
     `banned_at`; `RevokeAllTokensForUser` revokes every token; an audit row, already copied). The identity provider
     sign-out (`signOut`) is application logic that SQL cannot reach: it is not redone. The ban holds without it,
     because the status check refuses every request of a banned account, and the person's session ends when their
     sign-in token expires. Redo the two statements:

```
psql "$OLD_URL" -v ON_ERROR_STOP=1 -Atc "SELECT id FROM users WHERE banned_at > '$T' AND created_at <= '$T'" | sed "s/.*/UPDATE users SET status_before_ban = status, status = 'banned', banned_at = now() WHERE id = '&' AND status NOT IN ('banned', 'deleted'); UPDATE api_tokens SET revoked_at = now() WHERE user_id = '&' AND revoked_at IS NULL;/" | psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -o /dev/null
```

   - **Unbans after `T`** are neither counted by the check nor re-applied: the restore leaves the account banned if it was
     banned at `T`, and `BanUser`'s reverse (`UnbanUser`, `23_user_ban.sql`) is not redone. That fails safe (the person
     stays banned until an admin lifts it again on the Users page).
   - **OAuth refresh rotations** (`15_oauth.sql` `RotateOAuthRefresh` replaces `hash`, `expires_at`,
     `previous_refresh_hash`, `refresh_hash` and `refresh_expires_at`). A rotation keeps no timestamp and does not touch
     `last_used_at`, so no column counts rotations exactly: the check counts the OAuth connections used after `T` as a
     rough guide, which can be higher or lower than the real number (a connection that rotated without being used
     since is missed). Copy those five columns from the backup branch for the connections used after `T`; the values
     are hashes, never the tokens, and are not displayed. A client that is not
     copied back presents a refresh token the promoted branch does not know and has to connect again:

```
psql "$OLD_URL" -v ON_ERROR_STOP=1 -Atc "SELECT format('UPDATE api_tokens SET hash = %L, expires_at = %L, previous_refresh_hash = %L, refresh_hash = %L, refresh_expires_at = %L WHERE id = %L;', hash, expires_at, previous_refresh_hash, refresh_hash, refresh_expires_at, id) FROM api_tokens WHERE client_id IS NOT NULL AND last_used_at > '$T' AND created_at <= '$T'" | psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -o /dev/null
```

   - **Token revocations** (`RevokeToken` in `13_tokens_and_status.sql`, `RevokeTokenByID` in `15_oauth.sql`: set
     `revoked_at`). Revoke again the tokens revoked after `T` that still exist:

```
psql "$OLD_URL" -v ON_ERROR_STOP=1 -Atc "SELECT id FROM api_tokens WHERE revoked_at > '$T' AND created_at <= '$T'" | sed "s/.*/UPDATE api_tokens SET revoked_at = now() WHERE id = '&' AND revoked_at IS NULL;/" | psql "$NEW_URL" -v ON_ERROR_STOP=1 -q -o /dev/null
```

   - **Accounts created after `T`** cannot be re-applied: the profile, saved jobs and settings are lost. Their sign-in
     identity survives, so at the next sign-in the service finds no account for that subject and creates a fresh,
     empty one (`internal/auth/accounts.go`). No notice is sent. Say so if the person writes in.
   - **What SQL cannot redo** is only the identity provider sign-out of a ban (above); nothing else is skipped. Run
     `restore-check --since "$T"` once more, with the same two addresses: the "changes after T" counts now describe the
     backup branch and do not change; compare the row counts of `users` and the tables you copied.
10. **Record the restore** in `admin_audit` (actor `cli:<your OS user>`, action `database.restore`, no personal data), on
    the promoted database, through its direct parameter:

```
unset RESTORE_CURRENT_DATABASE_URL RESTORE_RESTORED_DATABASE_URL DATABASE_URL
export DATABASE_URL_PARAMETER=/techlatam/$ENV/database_url_direct
go run ./cmd/admin record-restore --env "$ENV" --at "$T"
```

    Exit 0 and the word `recorded` mean the row is written; 64 means a flag is wrong (`--env` is `dev` or `prod`, `--at` is
    RFC 3339 and not in the future) and nothing was written.
11. **Reconnect every function** that reads the database, so no stale connection survives: api, mcp, ingest, sitestats
    and airank. The address did not change, so this is a cold start, not a settings change. The loop adds a marker
    variable, waits, removes it and waits again, which leaves each function's configuration as Terraform has it:

```
for fn in api mcp ingest sitestats airank; do
  name="tl-$ENV-$fn"
  vars=$(aws lambda get-function-configuration --function-name "$name" --query 'Environment.Variables' --output json)
  aws lambda update-function-configuration --function-name "$name" --environment "$(jq -c --arg ts "$TS" '{Variables: (. + {RESTORE_RECONNECT: $ts})}' <<<"$vars")" --query LastUpdateStatus --output text
  aws lambda wait function-updated-v2 --function-name "$name"
  aws lambda update-function-configuration --function-name "$name" --environment "$(jq -c '{Variables: .}' <<<"$vars")" --query LastUpdateStatus --output text
  aws lambda wait function-updated-v2 --function-name "$name"
done
```

    Then make one request to each of `/healthz` and a signed-in page of the website, and check both answer 200.
12. **Unfreeze, in this order.**
    - `terraform plan` for the environment (in another shell, with Terraform's own `NEON_API_KEY`). It must show **no
      changes**, apart from the two schedule rules that step 2 disabled (each one in-place update to `ENABLED`) and
      nothing else. Any other line means stop.
    - Re-enable the schedules (the names are in the loop of step 2):

```
for p in ingest sitestats; do
  aws events list-rules --name-prefix "tl-$ENV-$p-" --query 'Rules[].Name' --output text | tr '\t' '\n' | xargs -n1 aws events enable-rule --name
done
```

    - Run `terraform plan` again: **no changes.**
    - Lift the pause: set `paused: false` in the data repository, do the settings refresh of Prerequisites 4 and wait
      for its success state (the Overview shows the service not paused), then allow merges and release tags again. Ingest the jobs collected after `T` by waiting for the next scheduled run or
      starting one from the admin Sources page.
13. **Cleanup, timed and required.** Delete the throwaway branch at once, and the backup branch as soon as you decide not
    to roll back. **Every one goes within 6 hours of its creation in every case:** the privacy policy promises that
    backups expire within 6 hours. The procedure is not finished while any exists. The `_redo_` branch exists only if
    you restored again in step 9, and the `_rollback_` branch only if you rolled back in step 14; a delete of a branch
    that does not exist fails, which is fine.

```
neon branches delete "$TMP_ID" --project-id "$PROJECT"
neon branches delete "${BRANCH}_old_$TS" --project-id "$PROJECT"
neon branches delete "${BRANCH}_redo_$TS" --project-id "$PROJECT"
neon branches delete "${BRANCH}_rollback_$TS" --project-id "$PROJECT"
neon branches list --project-id "$PROJECT" --output json | jq -r '(.branches // .)[].name' | grep -e "restore-check-$TS" -e "_old_$TS" -e "_redo_$TS" -e "_rollback_$TS" || echo "the branches are gone"
```

    The last line must print `the branches are gone`. Then `unset NEON_API_KEY NEW_URL OLD_URL RESTORE_RESTORED_DATABASE_URL`
    and delete the project-scoped key in the Neon console if you will not restore again soon.
14. **Rollback** (only while the backup branch exists, so within about 5 hours). Restore the env branch from the backup,
    keeping the state you are leaving as one more backup branch, then repeat steps 10 to 13 (record with `--at` set to
    the same `T`, and delete the extra branch in step 13 as well):

```
neon branches restore "$BRANCH" "${BRANCH}_old_$TS" --project-id "$PROJECT" --preserve-under-name "${BRANCH}_rollback_$TS" --output json
```

15. **What is lost, in short:** every write after `T`. After step 9 what remains lost is the accounts created after `T`
    and everything they did (they start empty, except a banned account or an admin, which the command brings back as a
    minimal row), the profile and saved-job changes of everyone else, jobs collected after `T` (until the next
    ingest), the identity provider sign-out of the bans, unbans and admin let-ins after `T`, an owner's resume of their
    own paused account after `T`, and OAuth rotations after the promotion (those clients connect again). The `admin_audit`
    rows written after `T` are copied, including those of an admin created after `T`. Write it in the incident note for
    the maintainer's records (a private place, never this repository).

## Undo

| Step | How to undo |
|---|---|
| 6, 7, 9 (apply) | `terraform destroy` in that environment. Safe for `dev`. For `prod`, destroying the hosted zone means re-delegating at the registrar from scratch — destroy the zone last, and only deliberately. |
| 8, 10 (redirect URI) | Edit the Google client in Google Auth Platform; nothing in AWS changes. |
| 11, 12 (deploy) | There is no Lambda alias to flip in this definition — only `update-function-code` + `publish-version`. Going back means shipping forward with the old source: re-run `deploy-dev.yml` against the prior commit, or push a new tag built from the prior release for `deploy-prod.yml`. Migrations are expand-only (§20.6), so the previous code keeps running against the newer schema — **never** roll a migration back to "match" older code; that is the dangerous direction. **Re-running a deploy from before this mission uses the old upload**, which ran `s3 sync --delete` on `_next/static` and on the whole site: it deletes the old scripts that cached pages still load, and the short addresses (`/en/faq`). Ship forward from a commit that has `scripts/deploy/upload-site.sh`, never back past it. |
| 4 (Google clients) | Delete the client in Google Auth Platform; delete its two stored parameters. |
| 3 (parameters) | Deleting `database_url` stops the API's next start (it reads the value at startup). Deleting a `google/*` parameter breaks the next apply, naming it. Deleting `database_url_direct` stops the next deploy's migration step. The other parameters are not read by an apply. |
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

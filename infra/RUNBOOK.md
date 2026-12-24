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

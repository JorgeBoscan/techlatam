# infra/modules/auth

A Cognito user pool with Google as its sole identity provider, the `admin`
group §16 depends on, a hosted sign-in domain (a free prefix domain in
dev, a custom `auth.<domain>` domain in prod) and a public (no-secret) web
app client (FR-006, ARCHITECTURE §16, §20, §20.3).

The client's `logout_urls` are the site root plus, per locale (`logout_locales`), each of `session_end_paths`
(`account-suspended`, `account-deleted`, `sign-in`): Cognito's `/logout` returns only to a registered address, matched
exactly, and every path that ends a session on the website returns to one of them (v0-38).

## The ordering loop: the Google client's redirect URI (T023 step 1)

Read this before applying anywhere. The loop:

1. The Google OAuth client's redirect URI must be
   `https://<pool hosted domain>/oauth2/idpresponse` (ARCHITECTURE §20.3).
2. The hosted domain does not exist until this module is applied.
3. This module cannot be applied until the Google client's id and secret
   are stored in Parameter Store (see "Stored parameters" below) —
   applying without them fails by design (see the next section).

**Resolution, in order:**

1. Create the Google OAuth client (Google Auth Platform → Clients, type
   Web application) with a **placeholder** redirect URI — any syntactically
   valid `https://` URL works, since nothing reaches it yet.
2. Store the client's id and secret as `/techlatam/<env>/google/client-id`
   (String) and `/techlatam/<env>/google/client-secret` (SecureString).
3. Apply this module (through its environment root — WP09 wires the
   `source` block and supplies `env`, `public_hostname`, `region` and,
   in prod only, `custom_domain_name`).
4. Read this module's **`hosted_domain`** output from the apply result.
   **Its shape differs per environment** (`outputs.tf`): in dev it is
   `<prefix>.auth.<region>.amazoncognito.com`; in prod, now that this
   module builds a real Cognito custom domain, it is the custom
   hostname itself, e.g. `auth.techlatam.dev` — read the output fresh in
   each environment rather than assuming one shape.
5. Go back to the Google client and correct its redirect URI to
   `https://<hosted_domain output>/oauth2/idpresponse`.

WP12's runbook lifts this exact five-step sequence into `infra/RUNBOOK.md`
as its own numbered step; nothing here needs to change for that to work.
In prod, step 3 has its own prerequisite, which the module orders itself —
see "Day 6: the custom-domain ordering" below.

## A missing parameter fails the apply, naming the parameter — by design

`idp.tf` reads `/techlatam/<env>/google/client-id` and
`/techlatam/<env>/google/client-secret` with no `try`, no coalesce
function, and no default anywhere near those reads. If either parameter
does not exist yet (true before step 2 above runs), `terraform apply`
fails outright and the error names the missing parameter. **This is
deliberate, not a defect to be smoothed over**: the alternative — a
fallback that lets the apply succeed — would create a user pool whose
Google sign-in is silently absent, which is exactly the defect this
module exists to prevent (data-model.md's Stored parameter table marks
both parameters as not existing before the runbook step runs).

If the parameter exists but is **empty**, `idp.tf`'s `precondition`
blocks fail the apply the same way, naming the parameter — an empty
client secret would otherwise create a provider nobody could ever
authenticate against.

This behaviour cannot be exercised by `auth.tftest.hcl`: a mocked
provider returns a mocked value by definition (research.md R1), so no
offline test can make a parameter "not exist". The no-`try`/no-coalesce
rule in `idp.tf` and this runbook step are the only guards.

## MFA: where it actually lives (FR-006, ARCHITECTURE §16 — read before relying on this)

The charter and ARCHITECTURE §16 say "MFA is required for the `admin`
group". **This module configures no MFA setting at all** — no
`mfa_configuration`, no `software_token_mfa_configuration` block — and
that is the maintainer's deliberate ruling, not an oversight:

- Cognito's `mfa_configuration` is **pool-wide** (`OFF` / `OPTIONAL` /
  `ON`). There is no per-group MFA setting on `aws_cognito_user_pool` or
  on `aws_cognito_user_group` — group-scoped MFA does not exist in this
  service at all.
- `mfa_configuration` only gates the pool's own native sign-in
  challenges (SRP / `USER_PASSWORD_AUTH`). PRD §12.1 and this module's
  `supported_identity_providers` (`client.tf`) mean every sign-in — admin
  or not — is through Google: a federated user never presents a
  password or a second factor to the Cognito pool itself, because
  Cognito trusts Google's own authentication assertion and issues
  tokens directly. Setting `mfa_configuration = "ON"` (tried, then
  reverted) would therefore be inert for every sign-in this pool will
  ever see — it would document a guardrail that does not exist rather
  than disclose its absence, which is worse than leaving the setting
  unset.
- An emailed verification code was considered and rejected too: it
  would arrive in the inbox of the same Google account that just
  authenticated — the same factor presented twice, not a second one.

**Where the requirement actually sits: on the account, not the pool.**
Each admin's Google account must have 2-Step Verification enabled — a
policy this service cannot verify from Terraform or from the
application. This is accepted as the right trade-off while the only
admin is the maintainer. The service gains its own second factor later —
TOTP enrolled per admin, required on every admin session — with the
admin area (PRD §12.2). That is application code landing in a later
mission, and explicitly not this one (C-001); this module's own
`main.tf` records the same reasoning at the exact place the setting
would otherwise have gone.

## Prod's custom sign-in domain: `auth.<domain>` (ARCHITECTURE §20, line 298; research R5, superseded 2026-11-30)

One input, `var.custom_domain_name`, drives both shapes from the same
resource graph (`domain.tf`) — dev leaves it `null` and gets the free
Cognito prefix domain; prod sets it to `auth.<domain>` and gets a real
custom domain with its own ACM certificate. There are no
per-environment duplicate resources.

**Why this certificate's region differs from WP03's regional one.**
WP03's `api.`/`mcp.` certificate (`infra/modules/api/domain.tf`) is
issued in `us-east-2`, the API's own region, because a *regional* API
Gateway custom domain needs a certificate in its own region. A Cognito
custom domain is different: Cognito puts it behind a CloudFront
distribution it manages itself (this module's `custom_domain_cloudfront_distribution`
output is the proof), and every ACM certificate behind CloudFront must
be issued in `us-east-1` regardless of which region the rest of the
stack runs in (`infra/modules/README.md`'s Region section). This
module's `terraform` block therefore declares a `configuration_aliases`
entry for `aws.us_east_1` (`main.tf`) and uses it on exactly one
resource, `aws_acm_certificate.custom_domain` (`domain.tf`) — never on
anything else in this module, and never as a substitute for WP03's
regional certificate. Do not "simplify" the two certificates to match
each other; they sit in front of two different AWS services with two
different certificate-region rules.

**Day 6: the custom-domain ordering.** Cognito refuses to create a
custom domain unless an **A record already exists for the parent
domain** (the apex, e.g. `techlatam.dev`), which is the site module's
`site_a` record, a different module's resource. This module has no zone
id and creates no record (same ownership split as WP03's regional
certificate), and a `depends_on` between the two module calls would be a
cycle, because the site module consumes this module's outputs. So:

- `parent_domain_ready` (optional string, null in dev) takes a value that
  exists only after the apex record does: the environment roots pass the
  site module's `apex_record_fqdn`.
- `aws_cognito_user_pool_domain.this` reads it in a `precondition`
  (`domain.tf`). A reference in a precondition is an ordering edge, so the
  apply creates `site_a` first and the Cognito domain after it. The same
  precondition fails the plan if a custom domain is set without the input.
  It adds no resource and changes no attribute.
- `hosted_domain` (`outputs.tf`) is composed from `custom_domain_name`
  (prod) or `<name_prefix>-auth` and the region (dev), never read from the
  pool domain resource. The site distribution's CSP takes this output, and
  `site_a` aliases the distribution; reading the resource would make the
  graph `site_a -> distribution -> CSP -> hosted_domain -> Cognito domain
  -> site_a`, a cycle. This is what blocked prod's first apply before: the
  Cognito domain always ran first and Cognito could not resolve the parent
  domain's A record.

The resulting order is `site_a` -> Cognito domain, and the CSP waits only
for inputs. One normal `terraform apply` of the root works.

**A limitation this mission's offline bar cannot get around:** plain
`terraform validate` run directly on this module directory (as its own
root, with no caller) cannot pass once `configuration_aliases` exists in
`main.tf`'s `terraform` block — a genuine Terraform behaviour, confirmed
by hand, not a defect in this module (`domain.tf`'s comment explains the
mechanism in full, including why adding a local `provider` block here to
work around it would break this module's actual composability instead).
`terraform test` is unaffected — `auth.tftest.hcl`'s own
`mock_provider "aws" { alias = "us_east_1" }` block resolves it per run
— and so is `terraform validate` run against a real environment root
once WP09 wires this module with `providers = { aws = aws, aws.us_east_1
= aws.us_east_1 }` (confirmed by hand against a throwaway copy of
`infra/envs/prod`). Whoever next touches
`infra/scripts/offline-checks.sh`'s per-module `validate` loop (stage 3)
needs to know this before this module is wired into the real
environment roots, or that stage will report a failure that is not
actually this module's fault.

## What the maintainer owns

- Creating one Google OAuth client per environment and storing its id
  and secret (see the ordering loop above) — nothing else in Cognito is
  set up by hand (ARCHITECTURE §20.3).
- Choosing who is an admin: the verified emails in the data repo's
  global settings (`admin_emails`), not Cognito group members
  (ARCHITECTURE §16). **Terraform holds no admin list**: this module
  declares the `admin` group (`main.tf`) with no membership, on purpose;
  the group is the fallback source if anyone besides the maintainer ever
  gets write access to the data repo.

## What this module deliberately does not do

- **No custom auth domain in dev.** Dev keeps the free hosted prefix
  domain; only prod pays for the custom domain's certificate overhead
  (ARCHITECTURE §20, line 298; see "Prod's custom sign-in domain" above
  for where the custom domain itself is handled).
- **No client secret for the web app client** (`client.tf`): the website
  is a public client using the authorization-code flow with PKCE. A
  secret stored in a browser app is a secret that cannot be kept.
- **No attribute beyond the three mapped** (`email`, `email_verified`,
  `sub` → Cognito's `username`) — a closed list per ARCHITECTURE §20.3.
  No protected or sensitive attribute (age, gender, nationality, marital
  status, photos, health, religion...) may ever be added here; that is a
  charter guardrail, not a style preference.
- **No paid security feature.** Advanced security features (adaptive
  authentication, compromised-credential checks) cost above a small free
  allowance at this pool's expected size; `user_pool_add_ons.advanced_security_mode`
  is explicitly `"OFF"` (C-007 — no paid resource without the
  maintainer's approval).
- **No Cognito username/password sign-in path.** `supported_identity_providers`
  names Google alone; PRD §12.1 does not ask for a separate native
  sign-in flow, and the maintainer's MFA ruling above does not depend on
  one existing.

## Deletion protection

`aws_cognito_user_pool.this` sets `deletion_protection = "ACTIVE"` in
both dev and prod. A destroyed user pool is an unrecoverable loss of
every account in it — there is no backup to restore from, and Cognito
does not version pools. Dev is the environment most likely to be
destroyed deliberately (a `terraform destroy` meant for some other
resource); "it's only dev" is exactly the moment this protection earns
its keep.

## Inputs

See `variables.tf`; every input has a `description` and, where a wrong
value would otherwise fail confusingly at apply time, a `validation`
block. `public_hostname`, `env`, `region` and `custom_domain_name` are
supplied per environment by WP09's `source` block, matching
data-model.md's module I/O table — `custom_domain_name` is set to
`auth.<domain>` in prod and left `null` in dev (see "Prod's custom
sign-in domain" above).

## Outputs

See `outputs.tf`: `user_pool_id`, `user_pool_arn`, `app_client_id`,
`hosted_domain` (shape differs per environment — see the ordering loop
above) and, consumed only by WP06's site/DNS module in prod,
`custom_domain_cloudfront_distribution`,
`custom_domain_cloudfront_distribution_zone_id` (both empty strings in
dev) and `custom_domain_certificate_validation_records` (empty map in
dev). No output carries a secret, a parameter value, or an
`insecure_value` (C-006) — see outputs.tf's comment for the sharper edge
(`nonsensitive(...)`, `insecure_value`, an endpoint's `.host`) that
Terraform's own sensitivity guard does not catch, which this module does
not rely on anywhere. A DNS validation record is a public record, meant
to be published, so none of the new outputs carry anything private
either (C-006).

## Suppressed checkov findings

`auth.tftest.hcl` carries two `checkov:skip=CKV_SECRET_6` comments, each
with an inline reason and a review date: the secret-scanning check flags
this file's obviously fake mocked fixture values (`mock-google-secret-
for-dev-fixture`, `mock-google-secret-for-prod-fixture`) as a possible
high-entropy credential. They are mock fixture strings asserted against
mocked SSM data, never a real value (C-005) — `checkov -d
infra/modules/auth --compact` reports zero `FAILED` checks, and both
skips are listed in its `SKIPPED` output with the same reason.

Checkov's bundled Terraform policies have no check for most resource
types this module declares (`aws_cognito_user_pool`,
`aws_cognito_user_pool_client`, `aws_cognito_user_pool_domain`,
`aws_cognito_identity_provider`, `aws_cognito_user_group`) — its only
Cognito check targets `aws_cognito_identity_pool`, a different resource
type this module never creates. The prod-only `aws_acm_certificate.custom_domain` is the exception:
checkov's static analysis sees the resource block itself (it does not
evaluate `count`, so it checks the block regardless of
`var.custom_domain_name`'s value), and its two ACM checks
(`CKV_AWS_234` logging preference, `CKV_AWS_233` `create_before_destroy`)
both **pass** against it (confirmed by hand against this checkov
install, 3.4.11). `checkov -d infra/modules/auth --compact` reports 2
passed, 0 failed Terraform checks and 0 failed secrets checks: there is
nothing else here that the tool currently knows how to check, not a
suppressed or silently passing set of resources.

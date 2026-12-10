# infra/modules/site

The static site: a private S3 bucket readable only through CloudFront's
origin access control, that distribution itself, the response-headers
policy carrying the strict CSP, and every Route 53 record this mission
needs — this module owns the shared zone's records even though it does
not own the zone itself (FR-002, FR-007).

## Research R5 was superseded on 2026-11-30 — read this before anything else

The original design routed `/v1/*` and `/mcp` through this distribution
to the gateway, with the gateway's own `execute-api` endpoint disabled.
That shape cannot work: `disable_execute_api_endpoint = true` makes API
Gateway reject any request whose `Host` is the execute-api hostname,
and that is exactly the `Host` CloudFront sends to a custom origin with
no way to override it — the distribution would have received `403` on
every API request. The maintainer's fix removed the cause rather than
working around it:

- **This distribution has exactly one origin: the bucket.** CloudFront
  is not in front of the API or MCP surfaces at all — nothing in the
  architecture asks for it, and an authenticated JSON API gains nothing
  from edge caching.
- **`api.<domain>` and `mcp.<domain>` are plain Route 53 aliases**
  straight to WP03's regional API Gateway custom domain targets
  (`dns.tf`). No CORS-free same-origin assumption survives this: the
  website calling `api.<domain>` from `<domain>` is cross-origin, and
  WP03's `api` module carries the CORS configuration that needs
  (`infra/modules/api/README.md`).
- **MCP's streaming responses never pass through this distribution
  either.** The old "does CloudFront buffer a streaming response"
  question this module's brief once raised does not arise: `mcp.<domain>`
  is a DNS alias directly to the gateway, the same regional target
  `api.<domain>` uses.

See `kitty-specs/v0-07-aws-deployment-01M8P657/research.md`'s R5 for the
full account, and `infra/modules/api/README.md`'s "Regional custom
domains and CORS" section for the API side of the same story.

## The region split (C-009) — this module's main trap

Main.tf's `terraform` block declares `configuration_aliases = [aws.us_east_1]`.
**Every resource in `cloudfront.tf`, `headers.tf` and `dns.tf` names
`provider = aws.us_east_1` explicitly — every resource in `main.tf`
(the bucket and its security configuration) uses the default provider
instead.** This is not a style choice: an AWS-managed SCP
(`UsEast1Partitional`) denies regional services in `us-east-1` on this
account type (spec C-009). Getting it backwards surfaces at the
maintainer's apply as an opaque permissions denial that looks unrelated
to the real cause — no offline check catches it (`terraform validate`,
`tflint` and `checkov` all pass regardless of which provider a resource
names; only a real apply against the SCP would fail). infra/modules/README.md's
Region section names the same three resource classes this module
relies on: ACM certificates for CloudFront, CloudFront itself, and
Route 53.

Route 53 using this same alias is easy to miss: a hosted zone record is
not itself region-bound the way a certificate or a distribution is, but
this mission's convention puts it on the alias anyway, for every record
this module creates, with no exception.

**Why `terraform validate` cannot pass on this module standing alone**:
declaring a `configuration_aliases` entry requires a provider
configuration for that alias to exist in the SAME module being
evaluated, regardless of whether any resource using it is actually
created. This is a genuine Terraform limitation (confirmed by hand,
and already documented the same way in `infra/modules/auth/domain.tf`
and routed to WP11 for the suite-wide handling and WP09 for the
provider wiring) — not a defect in this module, and not something a
local `provider` block here could fix without breaking the real
caller's ability to pass its own `aws.us_east_1` in (`"Cannot override
provider configuration"`). `terraform test` is unaffected: every run in
`site.tftest.hcl` declares its own `mock_provider "aws" { alias =
"us_east_1" }`.

## The site bucket: no read path except CloudFront (T024, FR-002)

All four public-access-block settings explicit and on; object
ownership `BucketOwnerEnforced` (ACLs disabled entirely — there is no
ACL-based second way in); a bucket policy with exactly one statement,
granting `s3:GetObject` to the `cloudfront.amazonaws.com` service
principal, conditioned on this environment's own distribution ARN; no
`aws_s3_bucket_website_configuration` resource anywhere (that endpoint
would be exactly the bypass FR-002 forbids). SSE-S3 encryption and
versioning are both on, each for a one-line reason recorded in `main.tf`.

## The zone-ownership asymmetry

This module takes `var.hosted_zone_id` as an **input id**. It never
creates an `aws_route53_zone` resource and never looks one up by name —
prod's environment root owns the zone (one shared zone at
US$0.50/month, research.md's Route 53 decision); dev's environment
root reads the same zone id. This module does not and must not care
who owns it: `dev` writing records into a zone `prod` owns is the
accepted shape, not a defect.

## Certificate validation: two different orderings

**This module's own site certificate** (`cloudfront.tf`'s
`aws_acm_certificate.site`): the validation records are created in
`dns.tf` (`aws_route53_record.site_certificate_validation`), and
`aws_acm_certificate_validation.site` waits on their own `fqdn`
attributes. Both live in this module, so Terraform's graph orders them
correctly on its own.

**WP03's regional `api.`/`mcp.` certificate, and WP05's prod-only
`auth.` certificate, are different.** Both of those modules build their
own `aws_acm_certificate_validation` resource, and both build it from
their OWN certificate's `domain_validation_options` — not from this
module's records. Nothing in either module's graph makes that wait
depend on THIS module having actually created the matching records
first. In one combined root (WP09's environment root, calling `api`,
`auth` and `site`), all three resources — WP03's/WP05's certificate,
this module's validation records, and WP03's/WP05's validation wait —
can end up as siblings with no ordering edge between the last two,
because both only depend on "the certificate exists", not on "the
records exist". The practical risk: the wait starts racing DNS
propagation against its own 10-minute timeout, and can time out even
though the records would have resolved a minute later.

**This module cannot fix that from here** — it would need a reference
into another module's resource, which Terraform does not allow across
module boundaries. What it does instead: `outputs.tf` exposes
`api_certificate_validation_record_fqdns` and
`auth_certificate_validation_record_fqdns`. **WP09 must add an explicit
`depends_on` from the `api` (and, in prod, `auth`) module call onto
these two outputs**, so the validation wait only starts once this
module's records are actually in the state. WP09 already carries this
instruction from its own brief; this section is the site-module side of
it.

## Day 6: Cognito's custom domain needs the apex record to exist first

Prod's Cognito custom domain (`auth.<domain>`, WP05's `auth` module)
refuses to create at all unless an A record already exists for the
**parent** domain — the apex, e.g. `techlatam.dev` — which is this
module's `aws_route53_record.site_a`, not anything in the `auth`
module. **`site_a` must apply before WP05's `aws_cognito_user_pool_domain`
resource does.** The `apex_record_fqdn` output (`site_a`'s fqdn) carries that
ordering across the module boundary: the environment roots pass it to the
`auth` module's `parent_domain_ready`, whose Cognito domain reads it in a
precondition, so one normal apply creates `site_a` first. A `depends_on`
between the module calls would be a cycle (this module consumes `auth`'s
outputs). See `infra/modules/auth/README.md`'s "Day 6" section. If a prod
apply still fails on the Cognito custom domain, check that the apex A record
exists in the shared zone before investigating anything else.

## Nameservers not yet delegated: the apply waits, it does not fail

Before the domain's registrar points its nameservers at
`var.hosted_zone_id`'s Route 53 zone (true for a brand-new environment,
and generally true in dev until that one-time step runs), none of this
module's DNS validation records can resolve from the public internet.
`aws_acm_certificate_validation.site`'s 10-minute timeout exists so
that case fails with a clear, named timeout instead of hanging the
apply forever — but until that timeout fires, the apply **waits**,
which looks like a stall, not a failure. This is not a bug to work
around with a shorter timeout; WP12's runbook should name this symptom
explicitly next to the delegation step.

## Price class: PriceClass_200, not the provider's default

`PriceClass_100` covers only the US, Canada and Europe edge locations —
no South America at all. `PriceClass_200` adds South America (plus
Asia, the Middle East and Africa) for less than `PriceClass_All`, which
only adds Australia and New Zealand on top — not this product's
audience. Cost is a first-class constraint here (ARCHITECTURE §20.7's
~US$2-6/month budget), so this module names `PriceClass_200`
deliberately rather than leaving the provider's default
(`PriceClass_All`) in place.

## The CSP (T027, the charter guardrail)

`var.content_security_policy` defaults to `null`, which builds a
strict policy from this environment's own hostnames (`'self'`
everywhere, plus `connect-src` allowing `api.<domain>`,
`mcp.<domain>` — the one consequence of research R5's cross-origin
shape — and the one Cognito hosted sign-in host the browser's code
exchange posts to). That last host is `var.cognito_domain_name`, which
each environment root fills from `module.auth.hosted_domain`: exactly
that hostname, never a wildcard such as `*.amazoncognito.com` (the
hostname regex has no `*` in it, and `site.tftest.hcl` compares the
whole `connect-src` directive). An explicit, non-null value lets the
website mission tighten the policy later without changing this module;
an explicit empty string is rejected outright (`variables.tf`'s
validation block), because `null` already means "use the strict
default" and nothing else should mean "no CSP at all". **Widening this policy, or adding a host
"to make something work", is a product-guardrail change** (ARCHITECTURE
§16, §14.4: nothing else should be able to read the contact details the
browser holds) — raise it with the maintainer, do not fold it into a
routine PR.

## Trailing slashes and missing pages (WP14, FR-007)

Pages are stored in S3 under short keys (`en/faq`, see
`scripts/deploy/upload-site.sh`), and behind origin access control S3 answers
**403**, not 404, for a missing object. Two pieces fix the URLs a browser or a
link can produce:

- `functions/trailing-slash.js`, a CloudFront Function (`cloudfront-js-2.0`,
  viewer request, on the default behaviour) drops one trailing `/` from any URI
  other than `/`, so `/en/` and `/en/faq/` find `en` and `en/faq`. The query
  string is not touched. Free at this volume: no paid resource.
- a second `custom_error_response` maps the origin's 403 to `/404.html` with
  status 404 (the 404 mapping was already there). Only the bucket sits behind
  this distribution, so no API error can become an HTML page.

`functions/trailing-slash.test.js` runs the function's own source with Node's
test runner; `functions/trailing_slash_test.go` runs it under `make test`.
`site.tftest.hcl` checks the wiring. `scripts/deploy/check-services.sh` checks the
deployed result (`/en/faq/` equals `/en/faq`; `/en/nope` is 404 with the 404 page).

After applying on dev, check by hand (replace the host):

```
curl -sI https://<site>/en/        # 200
curl -sI https://<site>/en/faq/    # 200
curl -s  https://<site>/en/faq/ | cmp - <(curl -s https://<site>/en/faq) && echo same
curl -sI https://<site>/en/nope    # 404
curl -sI https://<site>/en/nope/   # 404
```

## Dev gate (v0-39)

`var.basic_auth` (`{ username, password }`, sensitive, default `null`) turns on a browser password for the website. Only
dev sets it; prod passes `null` and nothing in prod's plan changes: with it off, `function.tf` keeps the function code
and comment exactly as before (`functions/trailing-slash.js`) and `headers.tf` adds no custom headers.

With it on, the one viewer-request function (CloudFront allows one per behaviour) is rendered from
`functions/dev-gate.js.tftpl`, which includes `trailing-slash.js` with its handler renamed so the slash rule is not copied:

- `/robots.txt` answers 200 `User-agent: *` / `Disallow: /` first, without the password.
- Any other request without the right `Authorization: Basic ...` header gets 401 with
  `WWW-Authenticate: Basic realm="techlatam dev", charset="UTF-8"`.
- The right credential reaches the slash rule unchanged.
- The response-headers policy adds `X-Robots-Tag: noindex, nofollow` (a `dynamic` block, empty when off).

Only the SHA-256 of the full header value reaches the function code, never the password (`site.tftest.hcl` checks this).
`functions/dev-gate.test.js` runs the rendered function in a bare VM; `functions/dev_gate_test.go` runs it under
`make test`. The API and MCP hosts are plain Route 53 aliases to the regional gateway and are not behind this
distribution, so they are not gated.

## What this module deliberately excludes, and why (C-007, §16)

- **No standard CloudFront or S3 access logging.** Both need their own
  S3 destination — a second bucket this mission's ~US$2-6/month budget
  has no room for, and neither log stream is named by any requirement
  this module covers.
- **No WAF.** Shield Standard applies to every CloudFront distribution
  automatically and at no cost; paid WAF managed rules need the
  maintainer's approval, not spent here.
- **No DNSSEC.** Needs a KMS key (~US$1/month) ARCHITECTURE §16 already
  marks optional; excluded by the same C-007 decision.
- **No wildcard record, anywhere.** Stronger than an incidental
  property of this module's own records: every hostname variable
  (`public_hostname`, `api_domain_name`, `mcp_domain_name`, `cognito_domain_name`,
  `auth_domain_name`) is validated against a hostname regex that
  contains no `*` in its character class at all, so a wildcard cannot
  even be accepted as an input. `site.tftest.hcl`'s
  `wildcard_hostname_rejected` run exercises that rejection directly.
- **No `aws_route53_zone` resource.** This is a structural absence, not
  something `terraform test` can hold: the native test framework plans
  this module's own known, fixed set of resources, and cannot search
  "is there a resource of this type anywhere in the configuration" —
  that is a different question from "does this known resource have
  property X", which the test file does assert elsewhere. The actual
  backstop is a `grep` (below) and code review, not a test run.
- **No "www" (or any other) certificate alternative name.** PRD §12.1
  names no www-prefixed route anywhere in this product.

## Verification (offline only, C-002)

```bash
cd infra/modules/site && terraform init -backend=false && terraform test
tflint --chdir infra/modules/site --config "$(git rev-parse --show-toplevel)/infra/.tflint.hcl"
checkov -d infra/modules/site --compact
terraform fmt -check -recursive infra
grep -rn 'aws_route53_zone"\|aws_wafv2\|dnssec' infra/modules/site    # must find nothing but this grep's own name in a comment
grep -rn 'Principal' infra/modules/site                               # the CloudFront service principal only, never "*"
```

`terraform validate` is **expected to fail** standing alone on this
module, for the `configuration_aliases` reason above — that is not a
defect to fix here; it passes once an environment root supplies the
alias (WP09).

## Outputs other modules need

`bucket_name` / `bucket_arn` (WP10's upload step, WP08's deploy role),
`distribution_id` / `distribution_arn` / `distribution_domain_name`
(WP10's invalidation step, WP08's deploy role), and
`api_certificate_validation_record_fqdns` /
`auth_certificate_validation_record_fqdns` (WP09's `depends_on` wiring,
the certificate-validation ordering section above). See `outputs.tf`
for full descriptions.

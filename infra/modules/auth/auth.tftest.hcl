# auth.tftest.hcl — behavioural assertions with no credential and no
# state (research.md R2), covering the properties T022 names:
#
#   1. no literal credential: the identity provider's provider_details
#      resolve from the mocked SSM data sources, not a constant. Paired
#      control: "prod" uses different mocked client id/secret values, so
#      a hardcoded literal in idp.tf would make exactly one run's
#      assertion fail (acceptance-criteria non-vacuity).
#   2. the attribute mapping is a closed, exactly-four-entry list,
#      asserted with equality (==), never containment.
#   3. the hosted domain: dev gets the free prefix domain (no
#      certificate, no custom_domain_name), prod gets the custom
#      auth.<domain> domain with a us-east-1 certificate — one resource
#      graph (domain.tf), asserted on both fixtures with opposite
#      expectations (acceptance-criteria non-vacuity for this property:
#      a module that always built the prefix shape, or always the
#      custom shape, would fail exactly one of the two runs below).
#      There is no MFA assertion in this file: main.tf no longer sets
#      mfa_configuration at all (the maintainer's ruling, README.md's
#      "MFA: where it actually lives" section) — nothing to assert.
#   4. the parameter paths this module reads are composed from the `env`
#      input: "dev" and "prod" runs read different paths, so hardcoding
#      "dev" into idp.tf would turn the "prod" run's assertion red.
#   5. the app client never generates a secret. No "different fixture"
#      control exists for this one — generate_secret is a literal in
#      client.tf, not sourced from any variable — and `override_resource`
#      cannot simulate a different value for a config-set (non-computed)
#      attribute (confirmed by hand; see the comment before this file's
#      last run). That limitation is stated here rather than faked.
#
# Mocked values are obviously fake ("fake-client-id-dev", a reserved
# example AWS account id, "auth.example-fixture.test") so this file
# carries nothing private (C-005). This cannot exercise the
# missing-parameter failure itself — a mocked provider returns a mocked
# value by definition (research R1) — so that property is NOT asserted
# here; idp.tf's no-try/no-coalesce rule and WP12's runbook step are its
# only guards (see README.md). It also cannot exercise the day-6
# ordering (the apex A record existing before Cognito accepts a custom
# domain) at apply time — domain.tf's comment and README.md name the
# mechanism; a run below checks the precondition that carries the edge,
# and the environment roots' validate and tests prove there is no cycle.
#
# Both the default and the us_east_1-aliased mock providers must be
# declared, in every run, even dev_fixture where no resource actually
# uses the alias: main.tf's required_providers declares a
# configuration_aliases entry for aws.us_east_1 (domain.tf's custom-
# domain certificate), and `terraform test` requires that alias to
# resolve against a mock provider for the whole file to initialise —
# confirmed by hand by removing the second block, which fails even
# dev_fixture's plan with "Provider configuration not present" before
# any assertion runs. No explicit `providers = {...}` is needed on each
# run: `terraform test` matches the alias automatically (confirmed by
# hand, with and without it, both pass identically) — unlike bare
# `terraform validate` on this module standing alone, which cannot pass
# at all once this configuration_aliases entry exists (domain.tf's
# comment explains why, and why that is not fixable inside this module
# without breaking its composability).

mock_provider "aws" {}
mock_provider "aws" {
  alias = "us_east_1"
}

# --- dev: representative inputs ---------------------------------------
run "dev_fixture" {
  command = plan

  variables {
    name_prefix     = "tl-dev"
    tags            = { environment = "dev", mission = "v0-07-aws-deployment" }
    env             = "dev"
    region          = "us-east-2"
    public_hostname = "dev.techlatam.dev"
  }

  override_data {
    target = data.aws_ssm_parameter.google_client_id
    values = { value = "fake-client-id-dev" }
  }
  override_data {
    target = data.aws_ssm_parameter.google_client_secret
    values = { value = "mock-google-secret-for-dev-fixture" }
  }
  # read_attributes is unset in client.tf (a computed value, unknown in a
  # plan); this makes it known as empty for the v1-70 assertion below. If
  # client.tf ever sets it, the configured value wins over this override.
  override_resource {
    target          = aws_cognito_user_pool_client.web
    override_during = plan
    values          = { read_attributes = [] }
  }

  # Group 3 — dev gets the free prefix domain: no certificate, no
  # var.custom_domain_name, and hosted_domain composes the
  # <prefix>.auth.<region>.amazoncognito.com shape. Paired control is
  # prod_fixture_control below, which must get the opposite shape.
  assert {
    condition     = length(aws_acm_certificate.custom_domain) == 0
    error_message = "dev must not create a certificate — it uses the free prefix domain, not a custom domain"
  }
  assert {
    condition     = aws_cognito_user_pool_domain.this.domain == "tl-dev-auth"
    error_message = "dev's pool domain must be the name_prefix-based prefix, not a custom hostname"
  }
  assert {
    condition     = aws_cognito_user_pool_domain.this.certificate_arn == null
    error_message = "dev's pool domain must carry no certificate_arn — only a custom domain needs one"
  }
  assert {
    condition     = output.hosted_domain == "tl-dev-auth.auth.us-east-2.amazoncognito.com"
    error_message = "dev's hosted_domain output must compose <prefix>.auth.<region>.amazoncognito.com"
  }

  # Group 4 — parameter paths compose /techlatam/<env>/google/... from
  # var.env, never a literal "dev" baked into idp.tf.
  assert {
    condition     = data.aws_ssm_parameter.google_client_id.name == "/techlatam/dev/google/client-id"
    error_message = "the client-id parameter path must compose /techlatam/<env>/... from var.env"
  }
  assert {
    condition     = data.aws_ssm_parameter.google_client_secret.name == "/techlatam/dev/google/client-secret"
    error_message = "the client-secret parameter path must compose /techlatam/<env>/... from var.env"
  }

  # Group 1 — no literal credential: the provider's details resolve from
  # this run's mocked data, not a constant.
  assert {
    condition     = aws_cognito_identity_provider.google.provider_details["client_id"] == "fake-client-id-dev"
    error_message = "provider_details.client_id must come from the SSM data source, never a literal"
  }
  assert { # checkov:skip=CKV_SECRET_6: obviously fake mocked fixture value ("mock-google-secret-for-dev-fixture"), not a credential (C-005) — review by 2027-05-30
    condition     = aws_cognito_identity_provider.google.provider_details["client_secret"] == "mock-google-secret-for-dev-fixture"
    error_message = "provider_details.client_secret must come from the SSM data source, never a literal"
  }
  assert {
    condition     = aws_cognito_identity_provider.google.provider_details["authorize_scopes"] == "openid email profile"
    error_message = "authorize_scopes must default to \"openid email profile\" (ARCHITECTURE §20.3)"
  }

  # The keys Cognito fills in itself, with the values the first dev apply
  # read back. Compared as a whole map: a missing key, a changed value or an
  # extra key would each show up as a change on every later plan.
  assert {
    condition = tomap({
      for k, v in aws_cognito_identity_provider.google.provider_details : k => v
      if !contains(["client_id", "client_secret", "authorize_scopes"], k)
      }) == tomap({
      attributes_url                = "https://people.googleapis.com/v1/people/me?personFields="
      attributes_url_add_attributes = "true"
      authorize_url                 = "https://accounts.google.com/o/oauth2/v2/auth"
      oidc_issuer                   = "https://accounts.google.com"
      token_request_method          = "POST"
      token_url                     = "https://www.googleapis.com/oauth2/v4/token"
    })
    error_message = "provider_details must declare exactly the six values Cognito sets itself, or every plan shows a change"
  }

  # Group 2 — the attribute mapping is a closed, exactly-four-entry map.
  assert {
    condition = aws_cognito_identity_provider.google.attribute_mapping == tomap({
      email          = "email"
      email_verified = "email_verified"
      username       = "sub"
      name           = "name"
    })
    error_message = "attribute_mapping must contain exactly email, email_verified, sub and name — no protected or sensitive attribute, no extra entry"
  }
  # The ID token carries `name` only if the app client may read it: either
  # read_attributes is unset (the default, all attributes) or it lists name.
  assert {
    condition     = length(aws_cognito_user_pool_client.web.read_attributes) == 0 || contains(aws_cognito_user_pool_client.web.read_attributes, "name")
    error_message = "the web app client's read_attributes, if set, must include name (v1-70)"
  }

  # Group 5 — no client secret for the web app client.
  assert {
    condition     = aws_cognito_user_pool_client.web.generate_secret == false
    error_message = "the web app client must never generate a secret (public client, PKCE)"
  }
  assert {
    condition     = aws_cognito_user_pool_client.web.allowed_oauth_flows_user_pool_client == true
    error_message = "the web app client must use the hosted-UI OAuth flows"
  }
  assert {
    condition     = tolist(aws_cognito_user_pool_client.web.callback_urls) == tolist(["https://dev.techlatam.dev/auth/callback"])
    error_message = "callback_urls must be built from public_hostname, never a literal domain"
  }
  assert {
    condition = toset(aws_cognito_user_pool_client.web.logout_urls) == toset([
      "https://dev.techlatam.dev/",
      "https://dev.techlatam.dev/en/account-suspended",
      "https://dev.techlatam.dev/en/account-deleted",
      "https://dev.techlatam.dev/en/sign-in",
      "https://dev.techlatam.dev/es/account-suspended",
      "https://dev.techlatam.dev/es/account-deleted",
      "https://dev.techlatam.dev/es/sign-in",
      "https://dev.techlatam.dev/pt/account-suspended",
      "https://dev.techlatam.dev/pt/account-deleted",
      "https://dev.techlatam.dev/pt/sign-in",
    ])
    error_message = "logout_urls must be the site root plus each locale's account-suspended, account-deleted and sign-in pages (v0-38), exactly"
  }
  assert {
    condition     = alltrue([for u in aws_cognito_user_pool_client.web.logout_urls : startswith(u, "https://dev.techlatam.dev/")])
    error_message = "every logout URL must be built from public_hostname, never a literal domain"
  }
  assert {
    condition     = tolist(aws_cognito_user_pool_client.web.supported_identity_providers) == tolist(["Google"])
    error_message = "the web app client must advertise exactly Google sign-in (PRD §12.1), referencing the identity provider resource"
  }

  # No membership on the admin group.
  assert {
    condition     = aws_cognito_user_group.admin.name == "admin"
    error_message = "the admin group must exist"
  }

  # Deletion protection and the free security posture (C-007).
  assert {
    condition     = aws_cognito_user_pool.this.deletion_protection == "ACTIVE"
    error_message = "deletion_protection must be ACTIVE — a destroyed pool loses every account"
  }
  assert {
    condition     = aws_cognito_user_pool.this.user_pool_add_ons[0].advanced_security_mode == "OFF"
    error_message = "advanced security features cost above a small free allowance; not enabled without the maintainer's approval (C-007)"
  }
}

# --- prod: different mocked secrets and a different env, the inverse
# control for groups 1 and 4 --------------------------------------------
run "prod_fixture_control" {
  command = plan

  variables {
    name_prefix        = "tl-prod"
    tags               = { environment = "prod", mission = "v0-07-aws-deployment" }
    env                = "prod"
    region             = "us-east-2"
    public_hostname    = "techlatam.dev"
    custom_domain_name = "auth.example-fixture.test"

    # The site module's apex A record (the root passes its fqdn); any string
    # stands in for it here.
    parent_domain_ready = "techlatam.dev"
  }

  override_data {
    target = data.aws_ssm_parameter.google_client_id
    values = { value = "fake-client-id-prod" }
  }
  override_data {
    target = data.aws_ssm_parameter.google_client_secret
    values = { value = "mock-google-secret-for-prod-fixture" }
  }

  # Overridden only so the two assertions below compare against known
  # values during `plan` — the same reason WP03's api.tftest.hcl
  # overrides aws_acm_certificate.gateway's arn with override_during =
  # plan: a newly-created resource's own computed attributes are not yet
  # known during a plan-only run even under mock_provider, and
  # certificate_arn / domain_validation_options are both exactly that.
  # Not an attempt to fake ARN-shaped realism — any string and any
  # one-element set works identically for what these assertions check.
  override_resource {
    target          = aws_acm_certificate.custom_domain[0]
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/11111111-1111-1111-1111-111111111111"
      domain_validation_options = [{
        domain_name           = "auth.example-fixture.test"
        resource_record_name  = "_fixture.auth.example-fixture.test."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  # Group 3, inverse of dev_fixture's — prod gets the custom domain and
  # its own us-east-1 certificate (research R5: ARCHITECTURE §20 line
  # 298). This is the fixture that only plans at all because this file's
  # second mock_provider block (aws.us_east_1) exists — removing it fails
  # this run's plan before any assert runs (see this file's header).
  assert {
    condition     = length(aws_acm_certificate.custom_domain) == 1
    error_message = "prod must create exactly one certificate for its custom domain"
  }
  assert {
    condition     = aws_acm_certificate.custom_domain[0].domain_name == "auth.example-fixture.test"
    error_message = "the custom domain's certificate must cover var.custom_domain_name, never a literal"
  }
  assert {
    condition     = aws_cognito_user_pool_domain.this.domain == "auth.example-fixture.test"
    error_message = "prod's pool domain must be the custom hostname, not the name_prefix-based prefix"
  }
  assert {
    condition     = aws_cognito_user_pool_domain.this.certificate_arn == aws_acm_certificate_validation.custom_domain[0].certificate_arn
    error_message = "prod's pool domain must reference the VALIDATED certificate, not the certificate resource's own (possibly unissued) arn"
  }
  assert {
    condition     = output.hosted_domain == "auth.example-fixture.test"
    error_message = "prod's hosted_domain output must be the custom hostname itself, not the <prefix>.auth.<region>.amazoncognito.com shape"
  }
  assert {
    condition     = length(output.custom_domain_certificate_validation_records) == 1
    error_message = "prod must output exactly one DNS validation record, keyed by domain name, for WP06 to create"
  }

  assert {
    condition     = data.aws_ssm_parameter.google_client_id.name == "/techlatam/prod/google/client-id"
    error_message = "the client-id parameter path must compose /techlatam/<env>/... from var.env — a hardcoded \"dev\" would fail here"
  }
  assert {
    condition     = data.aws_ssm_parameter.google_client_secret.name == "/techlatam/prod/google/client-secret"
    error_message = "the client-secret parameter path must compose /techlatam/<env>/... from var.env — a hardcoded \"dev\" would fail here"
  }
  assert {
    condition     = aws_cognito_identity_provider.google.provider_details["client_id"] == "fake-client-id-prod"
    error_message = "provider_details.client_id must come from the SSM data source, never a literal — a hardcoded dev value would fail here"
  }
  assert { # checkov:skip=CKV_SECRET_6: obviously fake mocked fixture value ("mock-google-secret-for-prod-fixture"), not a credential (C-005) — review by 2027-05-30
    condition     = aws_cognito_identity_provider.google.provider_details["client_secret"] == "mock-google-secret-for-prod-fixture"
    error_message = "provider_details.client_secret must come from the SSM data source, never a literal — a hardcoded dev value would fail here"
  }
  assert {
    condition     = tolist(aws_cognito_user_pool_client.web.callback_urls) == tolist(["https://techlatam.dev/auth/callback"])
    error_message = "callback_urls must track public_hostname, never a literal domain"
  }
}

# --- Why there is no "override and expect_failures" positive control for
# generate_secret ---------------------------------------------------------
#
# T022 step 6 asks for a control proving the "no client secret" assertion
# can observe the attribute. Tried here and reverted: `override_resource`
# replaces a mock provider's values for COMPUTED attributes only — an
# attribute the module's own config sets directly (generate_secret =
# false, a literal in client.tf, not sourced from any variable) still
# plans to that literal regardless of what an override supplies, so
# `override_resource { values = { generate_secret = true } }` here has no
# effect and `expect_failures` never fires (confirmed by hand: the run
# passes with or without the override). Faking a control that does not
# actually exercise anything would be exactly the fabricated-proof defect
# this work package's handover note is required to avoid.
#
# What the assertion above actually guards against instead: client.tf
# setting generate_secret to anything other than false by a future edit —
# dev_fixture's assertion reads the real resource attribute client.tf
# produces, so it is not vacuous in the sense that matters here, it is
# simply not input-driven and therefore has no meaningful "different
# fixture, different expected value" pairing the way the parameter-path
# and provider_details assertions above do.

# --- The custom domain waits for the parent domain's A record (v0-39) ------

run "custom_domain_requires_parent_domain_record" {
  command = plan

  variables {
    name_prefix        = "tl-prod"
    env                = "prod"
    region             = "us-east-2"
    public_hostname    = "techlatam.dev"
    custom_domain_name = "auth.example-fixture.test"
  }

  override_data {
    target = data.aws_ssm_parameter.google_client_id
    values = { value = "fake-client-id-prod" }
  }
  override_data {
    target = data.aws_ssm_parameter.google_client_secret
    values = { value = "mock-google-secret-for-prod-fixture" }
  }
  override_resource {
    target          = aws_acm_certificate.custom_domain[0]
    override_during = plan
    values = {
      arn = "arn:aws:acm:us-east-1:000000000000:certificate/33333333-3333-3333-3333-333333333333"
      domain_validation_options = [{
        domain_name           = "auth.example-fixture.test"
        resource_record_name  = "_fixture.auth.example-fixture.test."
        resource_record_type  = "CNAME"
        resource_record_value = "_fixture-target.acm-validations.aws."
      }]
    }
  }

  expect_failures = [
    aws_cognito_user_pool_domain.this,
  ]
}

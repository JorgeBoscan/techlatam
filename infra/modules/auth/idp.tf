# idp.tf — Google as the pool's identity provider, read entirely from
# parameters the maintainer stored (T020). This is the property WP05
# exists to get right: a missing parameter must fail the apply naming
# the parameter, never create a pool whose sign-in is silently absent
# (spec edge case one; data-model.md's Stored parameter table marks both
# parameters below as not existing until the runbook step in §20.3 runs).

locals {
  # Composed from var.env, with an optional override — a plain
  # conditional, not a coalesce-style helper: T020 forbids `try` / a
  # coalesce function / a default anywhere near the PARAMETER READ below
  # (that would mask a missing parameter); this only chooses which PATH
  # STRING to read, which is a different question. A hardcoded "dev" here
  # would make the "prod" terraform test run (auth.tftest.hcl) fail —
  # that is the mechanical check for this property.
  google_client_id_parameter_name = (
    var.google_client_id_parameter_name != null
    ? var.google_client_id_parameter_name
    : "${local.parameter_prefix}/google/client-id"
  )
  google_client_secret_parameter_name = (
    var.google_client_secret_parameter_name != null
    ? var.google_client_secret_parameter_name
    : "${local.parameter_prefix}/google/client-secret"
  )
}

# --- Parameter reads (T020 steps 1-2) ---------------------------------------
#
# No `try`, no coalesce function and no default anywhere near these two
# reads: a missing SSM parameter makes `terraform apply` fail outright,
# naming the parameter in its own error message. That failure is the deliberate
# behaviour this module exists to produce (spec edge case one) — do not
# "harden" this into a fallback; doing so would create a user pool with
# Google sign-in silently absent instead, which is exactly the defect
# this module is built to prevent. This cannot be exercised with a mocked
# provider (a mock returns a mocked value by definition, research R1) —
# auth.tftest.hcl says so rather than faking a test that appears to prove it.
data "aws_ssm_parameter" "google_client_id" {
  name = local.google_client_id_parameter_name
}

# SecureString: with_decryption = true reads the actual client secret,
# which lands in Terraform state as a result — state is private and
# encrypted (ARCHITECTURE §20.1). Nothing in outputs.tf re-exposes it
# (C-006): provider_details below is used only as a resource argument,
# never assigned to an output.
data "aws_ssm_parameter" "google_client_secret" {
  name            = local.google_client_secret_parameter_name
  with_decryption = true
}

# --- Identity provider (T020 step 3) ----------------------------------------
resource "aws_cognito_identity_provider" "google" {
  user_pool_id  = aws_cognito_user_pool.this.id
  provider_name = "Google"
  provider_type = "Google"

  provider_details = {
    client_id        = data.aws_ssm_parameter.google_client_id.value
    client_secret    = data.aws_ssm_parameter.google_client_secret.value
    authorize_scopes = var.google_authorize_scopes

    # Cognito fills these in itself. They are declared with the values it
    # returned after the first dev apply, because leaving them out makes
    # every plan try to remove them. Not ignore_changes: that would also hide
    # drift in the client id, the secret and the scopes.
    attributes_url                = "https://people.googleapis.com/v1/people/me?personFields="
    attributes_url_add_attributes = "true"
    authorize_url                 = "https://accounts.google.com/o/oauth2/v2/auth"
    oidc_issuer                   = "https://accounts.google.com"
    token_request_method          = "POST"
    token_url                     = "https://www.googleapis.com/oauth2/v4/token"
  }

  # Exactly the four documented claims (ARCHITECTURE §20.3) — a closed
  # list, not a starting point. `name` was added by maintainer decision
  # 2026-12-25 (v1-70) so the menu can show the person's Google name; the
  # service never stores it (Cognito is its only holder). No protected or
  # sensitive attribute (age, gender, nationality, marital status, photos,
  # health, religion...) may be mapped, by charter guardrail; adding
  # another entry here needs a product decision above this module's pay
  # grade, not a quick edit.
  # Cognito's own attribute key for the third entry is "username", not
  # "sub": Google's `sub` claim becomes each federated user's Cognito
  # username so it stays unique across sign-ins; `email`, `email_verified`
  # and `name` map straight through.
  attribute_mapping = {
    email          = "email"
    email_verified = "email_verified"
    username       = "sub"
    name           = "name"
  }

  # The app client (client.tf) depends on THIS resource, via referencing
  # provider_name rather than a literal "Google" string — so if either
  # parameter read above fails (or the precondition below does), the
  # client that would advertise Google sign-in is never created either.
  # Sign-in cannot end up half-configured.

  lifecycle {
    # Edge case: the parameter exists but is empty. An empty client
    # secret would create a provider that can never authenticate anyone —
    # better to fail here, naming the parameter, than at a user's first
    # sign-in attempt.
    precondition {
      condition     = length(data.aws_ssm_parameter.google_client_id.value) > 0
      error_message = "Parameter ${local.google_client_id_parameter_name} exists but is empty. Store a real Google OAuth client id (ARCHITECTURE §20.3) before applying."
    }
    precondition {
      condition     = length(data.aws_ssm_parameter.google_client_secret.value) > 0
      error_message = "Parameter ${local.google_client_secret_parameter_name} exists but is empty. Store a real Google OAuth client secret (ARCHITECTURE §20.3) before applying."
    }
  }
}
